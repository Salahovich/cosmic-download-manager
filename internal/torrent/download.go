package torrent

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/anacrolix/generics"
	"github.com/anacrolix/torrent/metainfo"
)

var noPartFiles = generics.Some(false)

type Options struct {
	// Link is a magnet link.
	Link string
	// Skip are the numbers of the files that nobody wants.
	Skip    []int
	Limiter *fetch.Limiter
	// Named is called as soon as it is known what is in the torrent. It returns a
	// folder that exists and is only for this torrent. What an earlier run left in it is used.
	Named func(Details) (folder string, err error)
}

// Download gets one torrent. It has the methods of fetch.Transfer.
type Download struct {
	client  *Client
	options Options
	// saving keeps two notes from being written at the same time.
	saving sync.Mutex

	mu sync.Mutex
	// folder is empty until the torrent is known.
	folder   string
	limiter  *fetch.Limiter
	step     model.Step
	session  *session
	layout   *layout
	have     *pieces
	size     int64
	received int64
	// last is what was known about the others when the session ended.
	last Swarm
}

func (c *Client) Download(options Options) *Download {
	return &Download{client: c, options: options, limiter: options.Limiter, step: model.Looking, size: -1}
}

// Run downloads until all wanted files are complete. It returns the path of the
// file, or of the folder with the files.
func (d *Download) Run(ctx context.Context) (string, error) {
	hash, _, err := Parse(d.options.Link)
	if err != nil {
		return "", err
	}
	if err := d.client.claim(hash); err != nil {
		return "", err
	}
	defer func() {
		d.client.mu.Lock()
		delete(d.client.busy, hash)
		d.client.mu.Unlock()
	}()
	info, err := d.client.find(ctx, d.options.Link)
	if err != nil {
		return "", err
	}
	details, err := detailsOf(info)
	if err != nil {
		return "", err
	}
	content, err := info.UnmarshalInfo()
	if err != nil {
		return "", err
	}
	folder, err := d.options.Named(details)
	if err != nil {
		return "", err
	}

	l := layoutOf(&content, d.options.Skip)
	have, err := l.prepare(folder)
	if err != nil {
		return "", &fetch.WriteError{Err: err}
	}
	d.mu.Lock()
	d.folder, d.layout, d.have, d.size, d.step = folder, l, have, details.Size(d.options.Skip), ""
	d.mu.Unlock()
	d.count()

	needed := l.needed()
	if !have.has(needed) {
		err = d.download(ctx, info, needed)
	}
	if err != nil {
		return "", err
	}
	d.count()
	if err := d.Save(); err != nil {
		return "", &fetch.WriteError{Err: err}
	}
	if !content.IsDir() {
		return filepath.Join(folder, l.inside(0)), nil
	}
	return filepath.Join(folder, filesFolder), nil
}

func (d *Download) download(ctx context.Context, info *metainfo.MetaInfo, needed []bool) error {
	l := d.layout
	s, err := d.client.join(d.options.Link, info, l, d.folder, l.inside, d.have)
	if err != nil {
		return err
	}
	defer func() {
		swarm := s.swarm()
		d.mu.Lock()
		d.session, d.last = nil, Swarm{Uploaded: swarm.Uploaded}
		d.mu.Unlock()
		s.leave()
	}()
	broken := make(chan error, 1)
	s.t.SetOnWriteChunkError(func(err error) {
		select {
		case broken <- err:
		default:
		}
	})
	d.mu.Lock()
	d.session = s
	s.limit(d.limiter)
	d.mu.Unlock()
	select {
	case <-s.t.GotInfo():
	case <-ctx.Done():
		return ctx.Err()
	}
	for index, file := range s.t.Files() {
		if l.wanted(index) {
			file.Download()
		}
	}
	ticker, again := time.NewTicker(lookEvery), time.NewTicker(againEvery)
	defer ticker.Stop()
	defer again.Stop()
	for !d.have.has(needed) {
		select {
		case <-ctx.Done():
			d.count()
			return ctx.Err()
		case err := <-broken:
			return &fetch.WriteError{Err: err}
		case <-s.t.Closed():
			return errors.New("the torrent was closed")
		case <-ticker.C:
			s.look()
			d.count()
		case <-again.C:
			s.again()
		}
	}
	d.count()
	return nil
}

// count adds up what is there of the files that are wanted.
func (d *Download) count() {
	d.mu.Lock()
	s, l, have := d.session, d.layout, d.have
	d.mu.Unlock()
	var received int64
	if s != nil {
		for index, file := range s.t.Files() {
			if l.wanted(index) {
				// file.BytesCompleted can lag behind d.have right after the last piece verifies.
				received += max(file.BytesCompleted(), l.received(have, index))
			}
		}
	} else {
		for index := range l.files {
			if l.wanted(index) {
				received += l.received(have, index)
			}
		}
	}
	d.mu.Lock()
	d.received = received
	d.mu.Unlock()
}

func (d *Download) Progress() fetch.Progress {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := fetch.Progress{Info: fetch.Info{Size: d.size, Resumable: true}, Received: d.received, Parts: []model.Part{}}
	if d.session != nil {
		d.session.mu.Lock()
		p.Speed = d.session.down.speed
		d.session.mu.Unlock()
	}
	return p
}

// Step is Looking until somebody has told what is in the torrent.
func (d *Download) Step() model.Step {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.step
}

func (d *Download) SetLimiter(limiter *fetch.Limiter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.limiter = limiter
	if d.session != nil {
		d.session.limit(limiter)
	}
}

// SetConnections does nothing. The number of people is not up to one person.
func (d *Download) SetConnections(int) {}

// Save notes what is there, so that the next run can continue.
func (d *Download) Save() error {
	d.saving.Lock()
	defer d.saving.Unlock()
	d.mu.Lock()
	folder, l, have := d.folder, d.layout, d.have
	d.mu.Unlock()
	if have == nil {
		return nil
	}
	return have.save(folder, l)
}

func (d *Download) Swarm() Swarm {
	d.mu.Lock()
	s, last := d.session, d.last
	d.mu.Unlock()
	if s == nil {
		return last
	}
	return s.swarm()
}

func (d *Download) Peers() []model.Peer {
	d.mu.Lock()
	s := d.session
	d.mu.Unlock()
	if s == nil {
		return []model.Peer{}
	}
	return s.peers()
}

// Received tells how much of each file is there, by its number.
func (d *Download) Received() map[int]int64 {
	d.mu.Lock()
	l, have := d.layout, d.have
	d.mu.Unlock()
	if have == nil {
		return map[int]int64{}
	}
	return l.all(have)
}

func (l *layout) all(have *pieces) map[int]int64 {
	received := map[int]int64{}
	for index := range l.files {
		if l.names[index] != "" {
			received[index] = l.received(have, index)
		}
	}
	return received
}

// Received tells the same for an unfinished torrent that does not run now.
func (c *Client) Received(link, folder string) map[int]int64 {
	info := c.content(link)
	if info == nil {
		return map[int]int64{}
	}
	have := readPieces(folder, info.NumPieces())
	if have == nil {
		return map[int]int64{}
	}
	return layoutOf(info, nil).all(have)
}

// content returns what is in a torrent, or nil while nobody has told.
func (c *Client) content(link string) *metainfo.Info {
	_, hash, err := parse(link)
	if err != nil {
		return nil
	}
	info := c.load(hash)
	if info == nil {
		return nil
	}
	content, err := info.UnmarshalInfo()
	if err != nil {
		return nil
	}
	return &content
}
