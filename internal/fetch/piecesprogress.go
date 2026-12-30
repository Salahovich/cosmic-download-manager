package fetch

import (
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func (p *Pieces) measure(passed time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.waiting {
		if one.ready {
			continue
		}
		now := float64(one.got-one.measured) / passed.Seconds()
		one.measured = one.got
		if one.speed == 0 {
			one.speed = now
		} else {
			one.speed += (now - one.speed) * 0.3
		}
	}
}

func (p *Pieces) SetLimiter(limiter *Limiter) { p.limiter.Store(limiter) }

func (p *Pieces) SetConnections(count int) {
	p.mu.Lock()
	p.choose(count)
	p.mu.Unlock()
	p.wake()
}

// Written tells how much is in the file, to continue from there later.
func (p *Pieces) Written() (done int, bytes int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done, p.bytes
}

// Progress guesses the size from the pieces so far, because no server says it.
// Size is -1 as long as there is nothing to guess from.
func (p *Pieces) Progress() Progress {
	p.mu.Lock()
	defer p.mu.Unlock()
	progress := Progress{Received: p.bytes, Connections: p.target, Parts: []model.Part{}}
	progress.Info = Info{Size: -1, Resumable: true}
	if p.done > 0 {
		progress.Parts = append(progress.Parts, model.Part{ID: 0, Length: p.bytes, Received: p.bytes})
	}
	at := p.bytes
	average := int64(0)
	if p.done > 0 {
		average = p.bytes / int64(p.done)
	}
	for index := p.done; index < p.next; index++ {
		one := p.waiting[index]
		length := max(one.size, one.got, average, 1)
		if one.size > 0 {
			length = one.size
		}
		progress.Parts = append(progress.Parts, model.Part{ID: index + 1, Start: at, Length: length, Received: one.got, Speed: one.speed})
		progress.Received += one.got
		progress.Speed += one.speed
		at += length
	}
	if p.done == len(p.options.Pieces) {
		progress.Info.Size = p.bytes
	} else if p.seconds > 0 && p.all > 0 {
		progress.Info.Size = max(at, int64(float64(p.bytes)*p.all/p.seconds))
	}
	return progress
}
