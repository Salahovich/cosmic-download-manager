package engine

import (
	"context"
	"errors"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

// lookTime is how long somebody waits for the files behind a magnet link before
// choosing without them. Only tests change it.
var lookTime = 45 * time.Second

// share is a finished torrent that others can get from this computer.
type share struct {
	cancel context.CancelFunc
	done   chan struct{}
	run    *torrent.Share
	// before is what was uploaded until this share began.
	before int64
	// paused is true when it goes on in a moment.
	paused bool
}

// addTorrent makes a download out of a magnet link.
func (e *Engine) addTorrent(entry model.NewDownload) (*model.Download, error) {
	hash, name, err := torrent.Parse(entry.URL)
	if err != nil {
		return nil, errors.New("This magnet link is not complete. Copy it once more.")
	}
	e.mu.Lock()
	twice := slices.ContainsFunc(e.list, func(d *model.Download) bool {
		return d.Torrent != nil && d.Torrent.Hash == hash && d.Status != model.Finished
	})
	e.mu.Unlock()
	if twice {
		return nil, errors.New("This torrent is in the list already.")
	}
	d := &model.Download{Name: name, Torrent: &model.Torrent{Hash: hash, Skip: append([]int{}, entry.Skip...), Kind: model.Other}}
	if details, ok := e.torrents.Known(entry.URL); ok {
		if d.Torrent.Skip, err = choose(details, entry.Skip); err != nil {
			return nil, err
		}
		describeTorrent(d, details)
		d.Name = details.Name
	}
	return d, nil
}

// choose returns the numbers of the files that nobody wants, in order.
func choose(details torrent.Details, skip []int) ([]int, error) {
	left := []int{}
	for _, file := range details.Files {
		if slices.Contains(skip, file.Index) {
			left = append(left, file.Index)
		}
	}
	if len(left) == len(details.Files) {
		return nil, errors.New("Choose at least one file of the torrent.")
	}
	return left, nil
}

// describeTorrent notes what is in the torrent.
func describeTorrent(d *model.Download, details torrent.Details) {
	now := *d.Torrent
	now.Files, now.Many, now.Kind = len(details.Files), details.Many, details.Kind(now.Skip)
	d.Torrent, d.Size = &now, new(details.Size(now.Skip))
}

// downloadTorrent does the same as download for a torrent. When it fails, it
// returns the folder with what is there so far.
func (e *Engine) downloadTorrent(ctx context.Context, j *job, d model.Download) (string, error) {
	e.mu.Lock()
	now := e.find(d.ID)
	if now == nil {
		e.mu.Unlock()
		return d.Path, errStopped
	}
	// It may be there already, from an earlier download that is shared.
	waiting := []*share{}
	for id, s := range e.shares {
		if other := e.find(id); other != nil && other.Torrent.Hash == d.Torrent.Hash {
			s.cancel()
			waiting = append(waiting, s)
		}
	}
	folder := d.Path
	run := e.torrents.Download(torrent.Options{
		Link: d.URL, Skip: d.Torrent.Skip, Limiter: e.limiter(now),
		Named: func(details torrent.Details) (string, error) {
			var err error
			folder, err = e.nameTorrent(d.ID, details)
			return folder, err
		},
	})
	j.transfer, j.torrent, j.uploaded = run, run, now.Torrent.Uploaded
	e.mu.Unlock()
	for _, s := range waiting {
		<-s.done
	}

	var file string
	err := e.whileSaving(ctx, j, d.ID, func() (err error) {
		file, err = run.Run(ctx)
		return err
	})
	if err != nil {
		return folder, explainTorrent(err)
	}
	placed, err := e.place(d.ID, file)
	if err != nil {
		return folder, err
	}
	removeUnfinished(folder)
	return placed, nil
}

func explainTorrent(err error) error {
	var write *fetch.WriteError
	var failure *model.Failure
	switch {
	case errors.As(err, &failure), errors.Is(err, context.Canceled), errors.Is(err, errStopped), errors.As(err, &write):
		return err
	case errors.Is(err, torrent.ErrTwice):
		return &model.Failure{Message: "Another download in the list gets the same torrent.", Advice: "Remove one of them, then try again."}
	}
	return &model.Failure{Message: "The torrent stopped: " + reason(err) + ".", Advice: "Try again."}
}

// nameTorrent is called when it is known what is in the torrent. It returns the
// folder for the unfinished files.
func (e *Engine) nameTorrent(id string, details torrent.Details) (string, error) {
	e.mu.Lock()
	d := e.find(id)
	if d == nil {
		e.mu.Unlock()
		return "", errStopped
	}
	if _, err := choose(details, d.Torrent.Skip); err != nil {
		e.mu.Unlock()
		return "", &model.Failure{Message: "No file of this torrent is wanted.", Advice: "Choose one in the details, then try again."}
	}
	_, guess, _ := torrent.Parse(d.URL)
	describeTorrent(d, details)
	name := d.Name
	if name == guess {
		name = details.Name
	}
	e.rename(d, name)
	e.touch(d)
	path, folder := d.Path, d.Folder
	name = d.Name
	e.mu.Unlock()

	if path == "" || !torrent.IsFolder(path) {
		var err error
		if path, err = disk.CreateFolder(folder, name); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
		e.mu.Lock()
		if d := e.find(id); d != nil {
			d.Path, d.Resumable = path, true
		}
		e.mu.Unlock()
	}
	return path, e.save(id)
}

// countTorrent brings the numbers about others up to date. Call it with the lock.
func (e *Engine) countTorrent(d *model.Download, before int64, swarm torrent.Swarm) {
	now := *d.Torrent
	now.Uploaded, now.UploadSpeed, now.Peers, now.Seeds = before+swarm.Uploaded, swarm.UploadSpeed, swarm.Peers, swarm.Seeds
	if now.Uploaded == d.Torrent.Uploaded && now.UploadSpeed == d.Torrent.UploadSpeed && now.Peers == d.Torrent.Peers && now.Seeds == d.Torrent.Seeds {
		return
	}
	d.Torrent = &now
	e.changed[d.ID] = true
}

// alone clears what is only true while others are connected. Call it with the lock.
func alone(d *model.Download) {
	if d.Torrent != nil {
		now := *d.Torrent
		now.UploadSpeed, now.Peers, now.Seeds = 0, 0, 0
		d.Torrent = &now
	}
}

// shareFinished begins to share a torrent that just finished, if the person wants that. Call it with the lock.
func (e *Engine) shareFinished(d *model.Download) {
	now := *d.Torrent
	now.Goal = 0
	switch e.settings.Share {
	case model.ShareNever:
		return
	case model.ShareAlways:
	default:
		if now.Goal = d.Received; now.Uploaded >= now.Goal {
			return
		}
	}
	now.Sharing = true
	d.Torrent = &now
	e.share(d)
}

// share gives a finished torrent to others until its goal is reached. Call it with the lock.
func (e *Engine) share(d *model.Download) {
	if e.closing || e.shares[d.ID] != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &share{cancel: cancel, done: make(chan struct{}), run: e.torrents.Share(d.URL, d.Path, d.Torrent.Skip), before: d.Torrent.Uploaded}
	id := d.ID
	e.shares[id] = s
	e.touch(d)
	e.running.Go(func() {
		defer close(s.done)
		defer cancel()
		if err := s.run.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Println("could not share a torrent:", err)
		}
		e.mu.Lock()
		delete(e.shares, id)
		if d := e.find(id); d != nil {
			e.countTorrent(d, s.before, s.run.Swarm())
			alone(d)
			d.Torrent.Sharing = e.closing || s.paused
			e.touch(d)
		}
		e.mu.Unlock()
		if err := e.save(id); err != nil {
			log.Println("could not save a download:", err)
		}
	})
}

// countShares looks at everything that is shared, and ends what has given enough. Call it with the lock.
func (e *Engine) countShares() {
	for id, s := range e.shares {
		d := e.find(id)
		if d == nil {
			s.cancel()
			continue
		}
		e.countTorrent(d, s.before, s.run.Swarm())
		if d.Torrent.Goal > 0 && d.Torrent.Uploaded >= d.Torrent.Goal {
			s.cancel()
		}
	}
}

func (e *Engine) saveShares() {
	e.mu.Lock()
	ids := slices.Collect(maps.Keys(e.shares))
	e.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	if err := e.save(ids...); err != nil {
		log.Println("could not save how much was shared:", err)
	}
}

// holdShare stops sharing for a moment, because the files are about to move. It
// returns what lets it go on.
func (e *Engine) holdShare(id string) (goOn func()) {
	e.mu.Lock()
	s := e.shares[id]
	if s == nil {
		e.mu.Unlock()
		return func() {}
	}
	s.paused = true
	s.cancel()
	e.mu.Unlock()
	<-s.done
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if d := e.find(id); d != nil && d.Torrent.Sharing {
			e.share(d)
		}
	}
}

// Share begins or ends sharing finished torrents.
func (e *Engine) Share(ids []string, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, d := range e.pick(ids) {
		if d.Torrent == nil || d.Status != model.Finished {
			continue
		}
		s := e.shares[d.ID]
		if !on {
			if s != nil {
				s.cancel()
			}
			continue
		}
		if s != nil {
			continue
		}
		now := *d.Torrent
		now.Sharing, now.Goal = true, 0
		if e.settings.Share != model.ShareAlways && now.Uploaded < d.Received {
			now.Goal = d.Received
		}
		d.Torrent = &now
		e.share(d)
	}
	e.nudge()
	return nil
}

// reshare follows a new choice in the settings. Call it with the lock.
func (e *Engine) reshare() {
	for id, s := range e.shares {
		d := e.find(id)
		if d == nil || e.settings.Share == model.ShareNever {
			s.cancel()
			continue
		}
		now := *d.Torrent
		now.Goal = 0
		if e.settings.Share == model.ShareEven {
			now.Goal = d.Received
		}
		d.Torrent = &now
		e.touch(d)
	}
}

// removeFinished deletes the files of a finished download.
func (e *Engine) removeFinished(d model.Download) error {
	details := torrent.Details{}
	if d.Torrent.Many {
		var ok bool
		if details, ok = e.torrents.Known(d.URL); !ok {
			return torrent.ErrUnknown
		}
	}
	return torrent.Remove(d.Path, details)
}

// forgetTorrents drops the .torrent files of downloads that nothing in the list needs any more.
func (e *Engine) forgetTorrents(gone []model.Download) {
	for _, d := range gone {
		if d.Torrent == nil {
			continue
		}
		e.mu.Lock()
		used := slices.ContainsFunc(e.list, func(other *model.Download) bool {
			return other.Torrent != nil && other.Torrent.Hash == d.Torrent.Hash
		})
		e.mu.Unlock()
		if !used {
			e.torrents.Forget(d.Torrent.Hash)
		}
	}
}

// Swarm returns the files of a torrent and the people it is exchanged with.
func (e *Engine) Swarm(id string) (model.Swarm, error) {
	e.mu.Lock()
	found := e.find(id)
	if found == nil || found.Torrent == nil {
		e.mu.Unlock()
		return model.Swarm{}, errors.New("This download is no torrent.")
	}
	d, j, s := *found, e.jobs[id], e.shares[id]
	var run *torrent.Download
	if j != nil {
		run = j.torrent
	}
	e.mu.Unlock()

	swarm := model.Swarm{Files: []model.TorrentFile{}, Peers: []model.Peer{}}
	received := map[int]int64{}
	switch {
	case run != nil:
		received, swarm.Peers = run.Received(), run.Peers()
	case s != nil:
		swarm.Peers = s.run.Peers()
	case d.Status != model.Finished && d.Path != "":
		received = e.torrents.Received(d.URL, d.Path)
	}
	details, ok := e.torrents.Known(d.URL)
	if !ok {
		return swarm, nil
	}
	for _, file := range details.Files {
		file.Received = received[file.Index]
		if d.Status == model.Finished && !slices.Contains(d.Torrent.Skip, file.Index) {
			file.Received = file.Size
		}
		swarm.Files = append(swarm.Files, file)
	}
	return swarm, nil
}

// skip changes which files are wanted. Call it with the lock.
func (e *Engine) skip(d *model.Download, skip []int) error {
	details, ok := e.torrents.Known(d.URL)
	if !ok {
		return errors.New("Nobody has told yet which files are in this torrent.")
	}
	left, err := choose(details, skip)
	if err != nil {
		return err
	}
	if slices.Equal(left, d.Torrent.Skip) {
		return nil
	}
	now := *d.Torrent
	now.Skip = left
	d.Torrent = &now
	describeTorrent(d, details)
	d.Kind = d.FindKind()
	if d.Path != "" {
		d.Received = 0
		for index, received := range e.torrents.Received(d.URL, d.Path) {
			if !slices.Contains(left, index) {
				d.Received += received
			}
		}
	}
	e.again(d)
	return nil
}

// inspectTorrent waits a while for the files behind a magnet link.
func (e *Engine) inspectTorrent(ctx context.Context, link string) (model.LinkInfo, error) {
	hash, name, err := torrent.Parse(link)
	if err != nil {
		return model.LinkInfo{}, errors.New("This magnet link is not complete. Copy it once more.")
	}
	looking, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	details, err := e.torrents.Look(looking, link)
	switch {
	case err == nil:
		return infoOf(link, details), nil
	case ctx.Err() != nil:
		return model.LinkInfo{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return model.LinkInfo{URL: link, Name: name, Kind: model.Other, Resumable: true, Torrent: true}, nil
	}
	log.Println("could not look at the torrent", hash+":", err)
	return model.LinkInfo{}, &model.Failure{Message: "Cosmic cannot read this torrent: " + reason(err) + ".", Advice: "Look for another link."}
}

func infoOf(link string, details torrent.Details) model.LinkInfo {
	return model.LinkInfo{
		URL: link, Name: details.Name, Kind: details.Kind(nil), Size: new(details.Size(nil)), Resumable: true,
		Torrent: true, Files: details.Files,
	}
}

// ReadTorrent takes the content of a .torrent file.
func (e *Engine) ReadTorrent(content []byte) (model.LinkInfo, error) {
	link, details, err := e.torrents.Read(content)
	if err != nil {
		return model.LinkInfo{}, errors.New("Cosmic cannot read this file: " + reason(err) + ".")
	}
	return infoOf(link, details), nil
}

func isTorrentFile(info fetch.Info) bool {
	return info.ContentType == "application/x-bittorrent" || strings.EqualFold(filepath.Ext(info.Name), ".torrent")
}

// fetchTorrent reads a .torrent file from a website, of which the server has told the info. It returns false when
// the file is something else.
func (e *Engine) fetchTorrent(ctx context.Context, link string, info fetch.Info) (model.LinkInfo, bool) {
	content, _, err := e.client.As(e.accessTo(link)).Get(ctx, link, nil)
	if err != nil {
		return model.LinkInfo{}, false
	}
	found, err := e.ReadTorrent(content)
	if err != nil {
		return model.LinkInfo{}, false
	}
	source := describe(link, info)
	if !strings.EqualFold(filepath.Ext(source.Name), ".torrent") {
		source.Name += ".torrent"
	}
	if source.Size == nil {
		source.Size = new(int64(len(content)))
	}
	found.Source = &source
	return found, true
}
