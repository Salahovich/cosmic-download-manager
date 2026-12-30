package fetch

import (
	"context"
	"errors"
	"time"
)

// segment is a stretch of the file with at most one connection working on it.
type segment struct {
	id         int
	start, end int64
	// claimed is where the next bytes go. A split can only take what is behind it.
	claimed int64
	// written is the end of what is on the disk.
	written int64
	// fresh is when the last bytes arrived.
	fresh    time.Time
	busy     bool
	speed    float64
	measured int64
	slowFor  time.Duration
	conn     *connection
}

func (s *segment) left() int64 { return s.end - s.claimed }

// split downloads over several connections, each with its own part of the file.
func (t *Transfer) split(parent context.Context, first *connection) error {
	ctx, stop := context.WithCancelCause(parent)
	defer stop(nil)
	idle := make(chan struct{})

	work := func(first *connection) {
		err := t.work(ctx, first)
		if err != nil && !errors.Is(err, errRefused) {
			stop(err)
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		// A refused worker has already left the count, see leave.
		if !errors.Is(err, errRefused) {
			t.workers--
		}
		if t.workers == 0 {
			t.spawn = nil
			close(idle)
		}
	}

	t.mu.Lock()
	t.target = t.chosen
	t.settled = t.chosen > 0
	if t.target == 0 {
		most := firstConnections
		if t.options.Known > 0 {
			most = min(t.options.Known, mostAutomatic)
		}
		t.target = int(min(int64(most), max(1, t.info.Size/firstPart)))
	}
	t.workers = 1
	t.spawn = func() {
		// Every waiting worker needs a part. More than that would leave at once.
		for t.workers < t.target && t.workers > 0 && t.open() > 0 {
			t.workers++
			go work(nil)
		}
	}
	go work(first)
	t.mu.Unlock()

	<-idle
	if parent.Err() == nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return parent.Err()
}

// fill starts workers up to the target. Call it with the lock.
func (t *Transfer) fill() {
	if t.spawn != nil {
		t.spawn()
	}
}

// open is how many more workers would find something to do. Call it with the lock.
func (t *Transfer) open() int {
	count := 0
	for _, s := range t.segments {
		if s.left() > 0 && !s.busy {
			count++
		} else if s.left() >= 2*smallestPart {
			count += int(s.left()/smallestPart) - 1
		}
	}
	// Those that were started but have no part yet.
	busy := 0
	for _, s := range t.segments {
		if s.busy {
			busy++
		}
	}
	return count - (t.workers - busy)
}

// take finds the next part: one nobody works on, or else half of the part that
// would finish last. Call it with the lock.
func (t *Transfer) take() *segment {
	if t.workers > t.target {
		return nil
	}
	var last *segment
	average := t.average()
	longest := 0.0
	for _, s := range t.segments {
		if s.left() <= 0 {
			continue
		}
		if !s.busy {
			s.busy = true
			return s
		}
		speed := s.speed
		if speed < average/100 || speed == 0 {
			speed = max(average/100, 1)
		}
		if wait := float64(s.left()) / speed; wait > longest && s.left() >= 2*smallestPart {
			last, longest = s, wait
		}
	}
	if last == nil {
		return nil
	}
	middle := last.claimed + last.left()/2
	half := &segment{id: t.nextID, start: middle, end: last.end, claimed: middle, written: middle, measured: middle, busy: true}
	t.nextID++
	last.end = middle
	t.segments = append(t.segments, half)
	return half
}

func (t *Transfer) average() float64 {
	sum, count := 0.0, 0
	for _, s := range t.segments {
		if s.busy && s.speed > 0 {
			sum += s.speed
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func (t *Transfer) reached(s *segment, end int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return s.claimed >= end
}

// write saves the bytes that still belong to the part, and tells whether it is complete.
func (t *Transfer) write(s *segment, bytes []byte) (full bool, err error) {
	t.mu.Lock()
	at := s.claimed
	bytes = bytes[:min(int64(len(bytes)), s.left())]
	s.claimed += int64(len(bytes))
	t.mu.Unlock()

	if len(bytes) > 0 {
		if _, err := t.file.WriteAt(bytes, at); err != nil {
			t.mu.Lock()
			s.claimed = at
			t.mu.Unlock()
			return false, &WriteError{err}
		}
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	s.written += int64(len(bytes))
	s.fresh = time.Now()
	t.received += int64(len(bytes))
	return s.left() <= 0, nil
}
