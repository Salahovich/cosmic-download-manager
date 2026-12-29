package engine

import (
	"errors"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// lastMinute is the time to stop what happens when everything is done. Only tests change it.
var lastMinute = time.Minute

// SetWhenDone chooses what the computer does once nothing is left to download.
// It happens once, and Cosmic forgets it when it closes.
func (e *Engine) SetWhenDone(action string) error {
	switch action {
	case "", model.SleepWhenDone, model.ShutDownWhenDone, model.QuitWhenDone:
	default:
		return errors.New("Cosmic does not know this action.")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if action != "" && !e.unfinished() {
		return errors.New("There is nothing left to wait for.")
	}
	e.whenDone, e.whenDoneChanged = model.WhenDone{Action: action}, true
	e.nudge()
	return nil
}

// DoNow does not wait for the end of the last minute.
func (e *Engine) DoNow() {
	e.mu.Lock()
	at := e.whenDone.At
	e.mu.Unlock()
	if at != nil {
		e.actWhenDone(at)
	}
}

// unfinished tells whether something is still on its way. What is paused or has
// failed does not count, but what is snoozed does. Call it with the lock.
func (e *Engine) unfinished() bool {
	if len(e.jobs) > 0 || e.checking > 0 {
		return true
	}
	for _, d := range e.list {
		if d.Status == model.Active || d.Status == model.Queued {
			return true
		}
	}
	return false
}

// checkDone starts the last minute, or ends it when there is something to do again. Call it with the lock.
func (e *Engine) checkDone() {
	if e.whenDone.Action == "" || e.closing {
		return
	}
	busy := e.unfinished()
	switch {
	case !busy && e.whenDone.At == nil:
		at := new(time.Now().Add(lastMinute).UnixMilli())
		e.whenDone.At = at
		e.whenDoneChanged = true
		time.AfterFunc(lastMinute, func() { e.actWhenDone(at) })
	case busy && e.whenDone.At != nil:
		e.whenDone.At, e.whenDoneChanged = nil, true
	}
}

// actWhenDone gets the last minute that it belongs to. Another one may have begun since.
func (e *Engine) actWhenDone(at *int64) {
	e.mu.Lock()
	if e.closing || e.whenDone.At != at {
		e.mu.Unlock()
		return
	}
	action := e.whenDone.Action
	e.whenDone, e.whenDoneChanged = model.WhenDone{}, true
	e.nudge()
	e.mu.Unlock()
	if e.events.Done != nil {
		e.events.Done(action)
	}
}
