package fetch

import (
	"context"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// watch measures speeds, replaces slow connections, and finds the best number.
func (t *Transfer) watch(ctx context.Context) {
	ticker := time.NewTicker(measureEvery)
	defer ticker.Stop()
	last, tuned := time.Now(), time.Now()
	var before int64
	best := 0.0
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			t.mu.Lock()
			t.measure(now.Sub(last))
			last = now
			if passed := now.Sub(tuned); passed >= tuneEvery {
				speed := float64(t.received-before) / passed.Seconds()
				tuned, before = now, t.received
				t.tune(speed, &best)
			}
			t.mu.Unlock()
		}
	}
}

func (t *Transfer) measure(passed time.Duration) {
	limited := !t.limiter.Load().unlimited()
	average, busy := t.average(), 0
	for _, s := range t.segments {
		if s.busy {
			busy++
		}
	}
	for _, s := range t.segments {
		now := float64(s.written-s.measured) / passed.Seconds()
		s.measured = s.written
		if !s.busy {
			s.speed = 0
			continue
		}
		if s.speed == 0 {
			s.speed = now
		} else {
			s.speed += (now - s.speed) * 0.3
		}
		if limited || busy < 3 || s.speed > average/5 || s.conn == nil {
			s.slowFor = 0
			continue
		}
		if s.slowFor += passed; s.slowFor >= slowTime {
			s.slowFor = 0
			s.conn.end(errSlow)
		}
	}
}

// tune adds connections for as long as they make the whole download faster.
func (t *Transfer) tune(speed float64, best *float64) {
	if t.settled || speed == 0 || t.spawn == nil || !t.limiter.Load().unlimited() {
		return
	}
	if speed < *best*1.1 || t.target >= mostAutomatic {
		t.settled = true
		return
	}
	*best = speed
	t.target = min(t.target+2, mostAutomatic)
	t.fill()
}

// SetLimiter moves the download to another speed limit.
func (t *Transfer) SetLimiter(limiter *Limiter) { t.limiter.Store(limiter) }

// SetConnections changes the number while it runs. Extra connections finish
// their part first.
func (t *Transfer) SetConnections(count int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.chosen, t.settled = count, count > 0
	if count > 0 {
		t.target = count
	}
	t.fill()
}

// Progress is a picture of a running download.
type Progress struct {
	Info     Info
	Received int64
	Speed    float64
	Parts    []model.Part
	// Connections that turned out best, for the next download from this server.
	Connections int
}

func (t *Transfer) Progress() Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := Progress{Info: t.info, Received: t.received, Connections: t.target, Parts: []model.Part{}}
	for _, s := range t.segments {
		p.Speed += s.speed
		if !t.info.Resumable {
			continue
		}
		p.Parts = append(p.Parts, model.Part{
			ID: s.id, Start: s.start, Length: s.end - s.start, Received: s.written - s.start, Speed: s.speed,
		})
	}
	return p
}
