package engine

import (
	"errors"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/archive"
	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

func (e *Engine) Pause(ids []string) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status != model.Active && d.Status != model.Queued {
			continue
		}
		e.stop(d, model.Paused)
		d.StartAt = nil
		changed = append(changed, d.ID)
	}
	e.schedule()
	e.mu.Unlock()
	return e.save(changed...)
}

// Resume continues paused downloads and tries failed ones again.
func (e *Engine) Resume(ids []string) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status != model.Paused && d.Status != model.Failed {
			continue
		}
		d.Status, d.Failure = model.Queued, nil
		e.outage.since = time.Time{}
		e.touch(d)
		changed = append(changed, d.ID)
	}
	e.schedule()
	e.mu.Unlock()
	return e.save(changed...)
}

// Remove takes downloads off the list. Unfinished files always go, finished
// ones only when asked.
func (e *Engine) Remove(ids []string, deleteFiles bool) error {
	e.mu.Lock()
	picked := e.pick(ids)
	finished := []model.Download{}
	for _, d := range picked {
		if d.Status == model.Finished {
			finished = append(finished, *d)
		}
	}
	e.mu.Unlock()

	kept := map[string]bool{}
	var problem error
	for _, d := range finished {
		if !deleteFiles {
			break
		}
		remove := func() error { return os.Remove(d.Path) }
		if d.Torrent != nil {
			e.holdShare(d.ID)
			remove = func() error { return e.removeFinished(d) }
		}
		if d.Inside != nil && d.Inside.Many {
			remove = func() error { return archive.Remove(d.Path, d.Inside.Plan) }
		}
		if err := remove(); err != nil && !errors.Is(err, os.ErrNotExist) {
			kept[d.ID] = true
			problem = errors.New("Could not delete " + d.Name + ". It may be open in another program.")
		}
	}

	e.mu.Lock()
	gone := map[string]bool{}
	ends, leftovers := []chan struct{}{}, []string{}
	copies := []model.Download{}
	for _, d := range picked {
		if kept[d.ID] || e.find(d.ID) == nil {
			continue
		}
		gone[d.ID] = true
		e.news.removed = append(e.news.removed, d.ID)
		copies = append(copies, *d)
		if s := e.shares[d.ID]; s != nil {
			s.cancel()
			ends = append(ends, s.done)
		}
		if j := e.jobs[d.ID]; j != nil {
			j.cancel(errStopped)
			ends = append(ends, j.done)
		} else if d.Status != model.Finished {
			leftovers = append(leftovers, d.Path)
		}
	}
	e.list = slices.DeleteFunc(e.list, func(d *model.Download) bool { return gone[d.ID] })
	loose := e.tidyGroups()
	e.nudge()
	e.schedule()
	e.mu.Unlock()

	removed := []string{}
	for id := range gone {
		removed = append(removed, id)
	}
	err := errors.Join(e.store.Remove(removed), e.saveLoose(loose))
	for _, done := range ends {
		<-done
	}
	e.forgetTorrents(copies)
	for _, path := range leftovers {
		removeUnfinished(path)
	}
	return errors.Join(problem, err)
}

// removeUnfinished checks the ending, so that a mix-up can never cost a finished file.
func removeUnfinished(path string) {
	if !strings.HasSuffix(path, disk.Suffix) {
		return
	}
	remove := os.Remove
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		remove = video.Clean
		if torrent.IsFolder(path) {
			remove = torrent.Clean
		}
		if archive.IsFolder(path) {
			remove = os.RemoveAll
		}
	}
	if err := remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Println("could not remove an unfinished file:", err)
	}
	if !archive.IsFolder(path) {
		_ = os.RemoveAll(archive.Folder(path))
	}
}

// Path is where a finished file is. Openable is the one for opening it.
func (e *Engine) Path(id string) (string, error) {
	e.mu.Lock()
	d := e.find(id)
	if d == nil || d.Status != model.Finished {
		e.mu.Unlock()
		return "", errors.New("This download is not finished.")
	}
	path, name := d.Path, d.Name
	e.mu.Unlock()
	if _, err := os.Stat(path); err != nil {
		return "", errors.New(name + " is no longer in its folder.")
	}
	return path, nil
}
