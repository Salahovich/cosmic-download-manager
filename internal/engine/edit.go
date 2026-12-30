package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

// Changes is what can be edited after a download was added. Nil leaves it as it is.
type Changes struct {
	Name        *string  `json:"name"`
	Folder      *string  `json:"folder"`
	URL         *string  `json:"url"`
	Connections *int     `json:"connections"`
	SpeedLimit  OwnLimit `json:"speedLimit"`
	// Quality only applies to videos from pages.
	Quality *string `json:"quality"`
	// Checksum can be any text with a checksum in it. An empty one takes it away.
	Checksum *string `json:"checksum"`
	// Skip are the numbers of the files in a torrent that are not wanted.
	Skip *[]int `json:"skip"`
}

// OwnLimit tells apart "not mentioned" and null, which means the global limit.
type OwnLimit struct {
	Set   bool
	Value *int64
}

func (o *OwnLimit) UnmarshalJSON(text []byte) error {
	o.Set = true
	return json.Unmarshal(text, &o.Value)
}

func (e *Engine) Edit(ids []string, changes Changes) error {
	if changes.URL != nil {
		if err := checkLink(*changes.URL); err != nil {
			return err
		}
	}
	checksum := ""
	if changes.Checksum != nil {
		var err error
		if checksum, err = takeChecksum(*changes.Checksum); err != nil {
			return err
		}
	}
	e.mu.Lock()
	finished := []model.Download{}
	var problem error
	for _, d := range e.pick(ids) {
		if d.Status == model.Finished {
			finished = append(finished, *d)
			continue
		}
		if changes.Skip != nil && d.Torrent != nil {
			problem = errors.Join(problem, e.skip(d, *changes.Skip))
		}
		if changes.Checksum != nil && d.Torrent == nil && d.Inside == nil {
			d.Checksum = checksum
		}
		if changes.Name != nil {
			d.Name = disk.CleanName(*changes.Name)
			d.Kind = d.FindKind()
		}
		if changes.Quality != nil && d.Quality != "" {
			if quality := video.CleanQuality(*changes.Quality); quality != d.Quality {
				d.Quality, d.Name = quality, disk.CleanName(videoName(d.Name, quality))
				d.Kind = d.FindKind()
				e.restart(d)
			}
		}
		if changes.Folder != nil {
			d.Folder = *changes.Folder
		}
		j := e.jobs[d.ID]
		if changes.Connections != nil {
			d.Connections = clampConnections(*changes.Connections)
			if j != nil && j.transfer != nil {
				j.transfer.SetConnections(e.connections(d))
			}
		}
		if changes.SpeedLimit.Set {
			d.SpeedLimit = changes.SpeedLimit.Value
			if j != nil && j.transfer != nil {
				j.transfer.SetLimiter(e.limiter(d))
			}
		}
		if changes.URL != nil && *changes.URL != d.URL && d.Torrent == nil {
			e.relink(d, *changes.URL)
		}
		e.touch(d)
	}
	e.schedule()
	e.mu.Unlock()

	for _, d := range finished {
		if err := e.moveFinished(d, changes); err != nil {
			problem = errors.Join(problem, err)
		}
	}
	return errors.Join(problem, e.save(ids...))
}

// relink gives a download a new link and continues, if the server can prove
// that it is the same file. Call it with the lock.
func (e *Engine) relink(d *model.Download, link string) {
	d.URL, d.Access = link, e.accessTo(link)
	if d.ETag == "" && d.LastModified == "" {
		e.restart(d)
		return
	}
	e.again(d)
}

// restart throws away what a download received. Call it with the lock.
func (e *Engine) restart(d *model.Download) {
	d.Received, d.Parts, d.Resumable, d.Security = 0, []model.Part{}, true, nil
	if j := e.jobs[d.ID]; j != nil {
		j.startOver = true
	}
	e.again(d)
}

// again starts a running or failed download once more. Call it with the lock.
func (e *Engine) again(d *model.Download) {
	switch d.Status {
	case model.Active, model.Failed:
		e.stop(d, model.Queued)
		d.Failure = nil
	}
}

func (e *Engine) moveFinished(d model.Download, changes Changes) error {
	if changes.Name == nil && changes.Folder == nil {
		return nil
	}
	name, folder := d.Name, d.Folder
	if changes.Name != nil {
		name = *changes.Name
	}
	if changes.Folder != nil {
		folder = *changes.Folder
	}
	place := disk.Place
	if d.Torrent != nil {
		defer e.holdShare(d.ID)()
		if d.Torrent.Many {
			place = disk.PlaceFolder
		}
	}
	if d.Inside != nil && d.Inside.Many {
		place = disk.PlaceFolder
	}
	path, err := place(d.Path, folder, name)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(d.Name + " is no longer in its folder.")
	}
	if err != nil {
		return errors.New("Could not move " + d.Name + ". It may be open in another program.")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if now := e.find(d.ID); now != nil {
		now.Path, now.Folder, now.Name = path, folder, filepath.Base(path)
		now.Kind = now.FindKind()
		e.touch(now)
	}
	return nil
}
