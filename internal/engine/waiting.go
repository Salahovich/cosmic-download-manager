package engine

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// checkEvery is how often the clock is looked at while a download is snoozed. A
// timer for the whole time would be late when the computer sleeps in between.
// Only tests change it.
var checkEvery = 20 * time.Second

// Snooze lets unfinished downloads wait until a time, in milliseconds since 1970.
func (e *Engine) Snooze(ids []string, at int64) error {
	if at <= time.Now().UnixMilli() {
		return errors.New("That time has already passed.")
	}
	return e.requeue(ids, func(d *model.Download) {
		if d.Status == model.Active {
			e.stop(d, model.Queued)
		}
		d.StartAt = &at
	})
}

// StartNow ends the waiting of downloads that are snoozed or go one after
// another. They are next as soon as there is a free place. Several at once still
// go one after another.
func (e *Engine) StartNow(ids []string) error {
	now := time.Now().UnixMilli()
	return e.requeue(ids, func(d *model.Download) {
		if d.Status != model.Active {
			e.outage.since = time.Time{}
			d.StartAt, d.OneByOne = &now, d.OneByOne && len(ids) > 1
		}
	})
}

// requeue puts unfinished downloads that are not running back into the queue after a change.
func (e *Engine) requeue(ids []string, change func(*model.Download)) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status == model.Finished {
			continue
		}
		change(d)
		if d.Status != model.Active {
			d.Status, d.Failure = model.Queued, nil
		}
		e.touch(d)
		changed = append(changed, d.ID)
	}
	e.schedule()
	e.mu.Unlock()
	return e.save(changed...)
}

// schedule starts waiting downloads while there is a free place. Those with a
// time that has come go first, and those that go one after another go last, and
// only while nothing else runs. Call it with the lock.
func (e *Engine) schedule() {
	if e.closing {
		return
	}
	now := time.Now().UnixMilli()
	active, snoozed := 0, false
	waiting := []*model.Download{}
	for _, d := range e.list {
		snoozes := d.StartAt != nil && *d.StartAt > now
		offline := d.Status == model.Queued && !snoozes && e.blocked(d)
		if offline != (d.Step == model.Offline) {
			d.Step = ""
			if offline {
				d.Step = model.Offline
			}
			e.touch(d)
		}
		switch {
		case d.Status == model.Active:
			active++
		case d.Status != model.Queued || offline:
		case snoozes:
			snoozed = true
		// A job that is still stopping has the file open. It calls schedule at its end.
		case e.jobs[d.ID] == nil:
			waiting = append(waiting, d)
		}
	}
	e.watchClock(snoozed)
	slices.SortStableFunc(waiting, func(a, b *model.Download) int { return cmp.Compare(turn(a), turn(b)) })
	for _, d := range waiting {
		if active >= e.settings.Simultaneous {
			return
		}
		if d.OneByOne && active > 0 {
			continue
		}
		e.start(d)
		active++
	}
}

func turn(d *model.Download) int {
	switch {
	case d.StartAt != nil:
		return 0
	case d.OneByOne:
		return 2
	default:
		return 1
	}
}

// watchClock looks again soon while something is snoozed. Call it with the lock.
func (e *Engine) watchClock(needed bool) {
	if !needed || e.watching {
		return
	}
	e.watching = true
	time.AfterFunc(e.untilNext(), func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.watching = false
		now := time.Now().UnixMilli()
		for _, d := range e.list {
			// The window shows that its time has come, even when there is no free place.
			if d.Status == model.Queued && d.StartAt != nil && *d.StartAt <= now {
				e.touch(d)
			}
		}
		e.schedule()
	})
}

func (e *Engine) untilNext() time.Duration {
	next := checkEvery
	for _, d := range e.list {
		if d.Status == model.Queued && d.StartAt != nil {
			if left := time.Until(time.UnixMilli(*d.StartAt)); left > 0 {
				next = min(next, left+5*time.Millisecond)
			}
		}
	}
	return next
}
