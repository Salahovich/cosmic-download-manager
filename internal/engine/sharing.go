package engine

import (
	"context"
	"errors"
	"log"
	"maps"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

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

// countTorrent brings the numbers about others up to date. Call it with the lock.
func (e *Engine) countTorrent(d *model.Download, before int64, swarm torrent.Swarm) {
	now := *d.Torrent
	now.Uploaded, now.UploadSpeed, now.Peers, now.Seeds = before+swarm.Uploaded, swarm.UploadSpeed, swarm.Peers, swarm.Seeds
	if now.Uploaded == d.Torrent.Uploaded && now.UploadSpeed == d.Torrent.UploadSpeed && now.Peers == d.Torrent.Peers && now.Seeds == d.Torrent.Seeds {
		return
	}
	d.Torrent = &now
	e.news.downloads[d.ID] = true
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
