package video

import (
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func (d *Download) setStep(step model.Step) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.step = step
}

func (d *Download) SetLimiter(limiter *fetch.Limiter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.limiter = limiter
	for _, s := range d.streams {
		if s.whole != nil {
			s.whole.SetLimiter(limiter)
		}
		if s.pieces != nil {
			s.pieces.SetLimiter(limiter)
		}
	}
}

func (d *Download) SetConnections(count int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.connections = count
	for _, s := range d.streams {
		if s.whole != nil {
			s.whole.SetConnections(count)
		}
		if s.pieces != nil {
			s.pieces.SetConnections(count)
		}
	}
}

// Step is what the download is busy with when it is not downloading.
func (d *Download) Step() model.Step {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.step
}

// The parts of the sound get other numbers than those of the picture.
const soundParts = 1 << 20

// Progress shows all streams as one file, one after the other. Its size is a
// guess until every server has said its own, and -1 without anything to go by.
func (d *Download) Progress() fetch.Progress {
	d.mu.Lock()
	defer d.mu.Unlock()
	all := fetch.Progress{Info: fetch.Info{Resumable: true}, Parts: []model.Part{}}
	known := len(d.streams) > 0
	for index, s := range d.streams {
		start, size := all.Info.Size, s.about
		one := s.progress()
		if one.Info.Size > 0 {
			size = one.Info.Size
		}
		for _, part := range one.Parts {
			part.ID += index * soundParts
			part.Start += start
			all.Parts = append(all.Parts, part)
		}
		all.Received += one.Received
		all.Speed += one.Speed
		all.Info.Size += max(size, one.Received)
		known = known && size > 0
	}
	if !known {
		all.Info.Size, all.Parts = -1, []model.Part{}
	}
	return all
}

// progress is how far one stream is, also when it is not running.
func (s *stream) progress() fetch.Progress {
	switch {
	case s.whole != nil:
		return s.whole.Progress()
	case s.pieces != nil:
		return s.pieces.Progress()
	}
	one := fetch.Progress{Received: s.saved.Bytes, Info: s.saved.Info, Parts: s.saved.Parts}
	if s.saved.Pieces > 0 && s.saved.Bytes > 0 {
		one.Parts = []model.Part{{Length: s.saved.Bytes, Received: s.saved.Bytes}}
		if s.saved.Complete {
			one.Info.Size = s.saved.Bytes
		}
	}
	return one
}
