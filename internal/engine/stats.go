package engine

import (
	"log"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// meter collects the speed of everything together until it is saved.
type meter struct {
	last time.Time
	hour model.HourRecord
	// The highest speed is taken over a second, because shorter bursts say little.
	bytes   int64
	seconds float64
}

// measure takes over the progress of all running downloads. Call it with the lock.
func (e *Engine) measure(now time.Time) {
	e.countShares()
	passed := min(now.Sub(e.meter.last).Seconds(), 1)
	e.meter.last = now
	var bytes int64
	running := false
	for id, j := range e.jobs {
		d := e.find(id)
		if d == nil || d.Status != model.Active || j.transfer == nil {
			continue
		}
		running = true
		bytes += e.count(d, j, passed)
		e.news.downloads[id] = true
	}
	if !running || passed <= 0 {
		return
	}
	m := &e.meter
	m.bytes += bytes
	m.seconds += passed
	m.hour.Bytes += bytes
	m.hour.Seconds += passed
	if m.seconds >= 1 {
		m.hour.PeakSpeed = max(m.hour.PeakSpeed, float64(m.bytes)/m.seconds)
		m.bytes, m.seconds = 0, 0
	}
}

// count brings a download up to date and returns the bytes that are new.
func (e *Engine) count(d *model.Download, j *job, passed float64) int64 {
	progress := j.transfer.Progress()
	if j.video != nil {
		d.Step = j.video.Step()
		if d.Step == model.Preparing && progress.Received == 0 {
			// The page is not read yet. What is known from before still counts.
			d.Seconds += passed
			return 0
		}
	}
	if j.torrent != nil {
		d.Step = j.torrent.Step()
		e.countTorrent(d, j.uploaded, j.torrent.Swarm())
		if d.Step == model.Looking {
			d.Seconds += passed
			return 0
		}
	}
	fresh := max(progress.Received-j.counted, 0)
	if fresh > 0 {
		j.moved = time.Now()
		e.outage.began = time.Time{}
	}
	j.counted = progress.Received
	d.Received, d.Parts, d.Speed = progress.Received, progress.Parts, progress.Speed
	if j.video != nil {
		d.Size = nil
		if progress.Info.Size > 0 {
			d.Size = new(progress.Info.Size)
		}
	}
	d.Seconds += passed
	d.PeakSpeed = max(d.PeakSpeed, progress.Speed)
	return fresh
}

func (e *Engine) saveHour() {
	e.mu.Lock()
	hour := e.meter.hour
	e.meter.hour = model.HourRecord{}
	e.mu.Unlock()
	if hour.Seconds == 0 {
		return
	}
	now := time.Now()
	hour.At = time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, now.Location()).UnixMilli()
	if err := e.store.AddHour(hour); err != nil {
		log.Println("could not save the statistics:", err)
	}
}

// History returns what is known about the last days, today included.
func (e *Engine) History(days int) (model.History, error) {
	e.saveHour()
	now := time.Now()
	since := time.Date(now.Year(), now.Month(), now.Day()-days+1, 0, 0, 0, 0, now.Location())
	return e.store.History(since.UnixMilli())
}

func (e *Engine) ClearHistory() error {
	e.mu.Lock()
	e.meter.hour = model.HourRecord{}
	e.mu.Unlock()
	return e.store.ClearHistory()
}
