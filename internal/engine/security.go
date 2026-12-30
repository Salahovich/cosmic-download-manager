package engine

import (
	"errors"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/guard"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// mostScans is how many files are checked at the same time.
const mostScans = 3

var (
	// inspect is only another one in tests.
	inspect = guard.Check
	// leastScan is how long a check is shown at least. Most take less, and would only flicker.
	leastScan = 1200 * time.Millisecond
)

// scan checks a finished file for threats and notes the result. When Cosmic
// closes before that, it does it again after the next start.
func (e *Engine) scan(id string) {
	select {
	case e.scans <- struct{}{}:
		defer func() { <-e.scans }()
	case <-e.life.Done():
		return
	}
	begin := time.Now()
	for {
		path, link, wanted := e.scanning(id)
		if !wanted {
			return
		}
		found := inspect(e.life, path, link)
		select {
		case <-time.After(leastScan - time.Since(begin)):
		case <-e.life.Done():
		}
		if e.judge(id, path, found) {
			return
		}
	}
}

// scanning shows that a check begins, and tells what to check.
func (e *Engine) scanning(id string) (path, link string, wanted bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	d := e.find(id)
	if d == nil || d.Security == nil || e.life.Err() != nil {
		return "", "", false
	}
	if !e.settings.SecurityCheck {
		d.Security = nil
		return "", "", false
	}
	if d.Step != model.Scanning {
		d.Step = model.Scanning
		e.touch(d)
	}
	return d.Path, d.URL, true
}

// judge notes what a check found. It is false when the person moved the file
// during the check, so that it has to begin again.
func (e *Engine) judge(id, path string, found model.Security) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	d := e.find(id)
	// Without a result there, it was started again.
	if d == nil || d.Security == nil || e.life.Err() != nil {
		return true
	}
	if d.Path != path {
		return false
	}
	d.Security = &found
	return true
}

// Openable is where a finished file is, unless opening it would be dangerous.
func (e *Engine) Openable(id string) (string, error) {
	path, err := e.Path(id)
	e.mu.Lock()
	defer e.mu.Unlock()
	if d := e.find(id); d != nil && d.Security != nil {
		switch d.Security.Rating {
		case "":
			return "", errors.New("Cosmic is still checking this file. Try again in a moment.")
		case model.Bad:
			return "", errors.New(d.Security.Detail)
		}
	}
	return path, err
}
