package engine

import (
	"context"
	"errors"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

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

// Swarm returns the files of a torrent, the people it is exchanged with, and how
// far each of so many equal slices is.
func (e *Engine) Swarm(id string, blocks int) (model.Swarm, error) {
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

	swarm := model.Swarm{Files: []model.TorrentFile{}, Peers: []model.Peer{}, Blocks: []model.TorrentBlock{}}
	received := map[int]int64{}
	switch {
	case run != nil:
		received, swarm.Peers, swarm.Blocks = run.Received(), run.Peers(), run.Blocks(blocks)
	case s != nil:
		swarm.Peers = s.run.Peers()
	case d.Status != model.Finished:
		swarm.Blocks = e.torrents.Blocks(d.URL, d.Path, d.Torrent.Skip, blocks)
		if d.Path != "" {
			received = e.torrents.Received(d.URL, d.Path)
		}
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
