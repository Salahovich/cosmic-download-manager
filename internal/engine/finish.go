package engine

import (
	"cmp"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// complete moves the file into place under its final name.
func (e *Engine) complete(j *job, id string) (string, error) {
	path := j.file.Name()
	if info := j.transfer.Progress(); info.Info.Size < 0 {
		// The size was not known, and a stream that broke may have left more behind.
		if err := j.file.Truncate(info.Received); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
	}
	if err := errors.Join(j.file.Sync(), j.file.Close()); err != nil {
		return "", &fetch.WriteError{Err: err}
	}
	j.file = nil
	return e.place(id, path)
}

// place moves a complete file to where the person wants it.
func (e *Engine) place(id, path string) (string, error) {
	for {
		e.mu.Lock()
		d := e.find(id)
		if d == nil {
			e.mu.Unlock()
			removeUnfinished(path)
			return "", errStopped
		}
		folder, name := d.Folder, d.Name
		e.mu.Unlock()

		placed, err := placeAny(path, folder, name)
		if err != nil {
			return "", &fetch.WriteError{Err: err}
		}

		e.mu.Lock()
		same := d.Folder == folder && d.Name == name
		if same {
			d.Path, d.Name = placed, filepath.Base(placed)
			d.Kind = d.FindKind()
		}
		e.mu.Unlock()
		if same {
			return placed, nil
		}
		// The person renamed it in this very moment.
		path = placed
	}
}

// placeAny moves a file or a folder, and marks what is in it.
func placeAny(path, folder, name string) (string, error) {
	place, mark := disk.Place, disk.MarkFromInternet
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		place, mark = disk.PlaceFolder, disk.MarkFolder
	}
	placed, err := place(path, folder, name)
	if err == nil {
		mark(placed)
	}
	return placed, err
}

// finish gives the download its next state after the job ended.
func (e *Engine) finish(j *job, id, path string, err error) {
	if j.file != nil {
		path = j.file.Name()
		j.file.Close()
	}
	e.mu.Lock()
	d := e.find(id)
	e.measure(time.Now())
	if d != nil && j.transfer != nil {
		e.count(d, j, 0)
	}
	delete(e.jobs, id)
	if d == nil {
		e.mu.Unlock()
		removeUnfinished(path)
		e.afterwards(j)
		return
	}

	d.Speed, d.Step = 0, ""
	alone(d)
	switch {
	case err == nil:
		if info, err := os.Stat(path); err == nil && j.video != nil {
			// Joining changes the size a little.
			d.Received = info.Size()
		}
		d.Status, d.Failure, d.Access = model.Finished, nil, nil
		d.Size, d.Parts = new(d.Received), []model.Part{}
		d.FinishedAt = new(time.Now().UnixMilli())
		// A small file can be done before its speed was ever measured.
		d.Seconds = max(d.Seconds, 0.001)
		d.PeakSpeed = max(d.PeakSpeed, float64(d.Received)/d.Seconds)
		if d.Inside != nil {
			// What came over the internet was packed.
			d.Size = new(d.Inside.Plan.Unpacked)
		}
		if d.Torrent != nil {
			d.Path = path
			e.shareFinished(d)
		}
	case d.Status == model.Active && !e.closing && e.cutOff(err, d.URL):
		d.Status = model.Queued
	case d.Status == model.Active && !e.closing:
		d.Status, d.Failure = model.Failed, explain(err, d.URL, e.settings.Tries)
	}
	leftover := ""
	if err != nil {
		d.Parts = still(d.Parts)
		if !d.Resumable || j.startOver {
			leftover = cmp.Or(path, d.Path)
			d.Received, d.Parts, d.Path = 0, []model.Part{}, ""
		}
	}
	if d.Status == model.Finished && e.settings.SecurityCheck {
		d.Security = &model.Security{}
	}
	over := *d
	if d.Status == model.Finished && unverified(d) {
		e.verify(d)
	} else if d.Status == model.Finished || d.Status == model.Failed {
		e.news.ended = append(e.news.ended, over)
	}
	e.touch(d)
	loose := e.tidyGroups()
	e.mu.Unlock()

	removeUnfinished(leftover)
	if err := errors.Join(e.save(id), e.saveLoose(loose)); err != nil {
		log.Println("could not save a download:", err)
	}
	if err == nil {
		e.remember(over, j)
	}
	e.afterwards(j)
}

func (e *Engine) afterwards(j *job) {
	j.cancel(nil)
	close(j.done)
	e.mu.Lock()
	e.schedule()
	e.mu.Unlock()
	e.nudge()
}

// remember adds a finished file to the statistics.
func (e *Engine) remember(d model.Download, j *job) {
	err := e.store.AddFile(model.FileRecord{
		Name: d.Name, URL: d.URL, Kind: d.Kind, Size: d.Received, Seconds: d.Seconds, PeakSpeed: d.PeakSpeed, FinishedAt: *d.FinishedAt,
	})
	if progress := j.transfer.Progress(); j.video == nil && j.torrent == nil && d.Connections == 0 && progress.Info.Resumable && d.Seconds > 5 {
		err = errors.Join(err, e.store.SaveConnections(hostOf(d.URL), progress.Connections))
	}
	if err != nil {
		log.Println("could not save the statistics:", err)
	}
}

func still(parts []model.Part) []model.Part {
	copies := make([]model.Part, len(parts))
	for index, part := range parts {
		part.Speed = 0
		copies[index] = part
	}
	return copies
}
