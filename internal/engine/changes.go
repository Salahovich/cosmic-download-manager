package engine

import (
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

// saveEvery is how much progress a crash can cost. Only tests change it.
var saveEvery = 5 * time.Second

// State is everything the interface shows. Number is that of the last Change in it.
type State struct {
	Number    int64            `json:"number"`
	Downloads []model.Download `json:"downloads"`
	Groups    []model.Group    `json:"groups"`
	Settings  model.Settings   `json:"settings"`
	Tools     tools.Status     `json:"tools"`
	WhenDone  model.WhenDone   `json:"whenDone"`
}

// Change holds only what is new since the change with the number before.
type Change struct {
	Number    int64            `json:"number"`
	Downloads []model.Download `json:"downloads"`
	Removed   []string         `json:"removed"`
	// Groups are all groups, when anything about them changed.
	Groups   *[]model.Group  `json:"groups,omitempty"`
	Settings *model.Settings `json:"settings,omitempty"`
	Tools    *tools.Status   `json:"tools,omitempty"`
	WhenDone *model.WhenDone `json:"whenDone,omitempty"`
}

// news is what has changed since the last report. The lock of the engine protects it.
type news struct {
	downloads                         map[string]bool
	removed                           []string
	groups, settings, tools, whenDone bool
	// ended are the downloads that have just finished or failed.
	ended []model.Download
}

func (n *news) any() bool {
	return len(n.downloads) > 0 || len(n.removed) > 0 || n.groups || n.settings || n.tools || n.whenDone
}

// loop measures, saves the statistics, and reports what changed.
func (e *Engine) loop() {
	defer close(e.ended)
	ticker := time.NewTicker(reportEvery)
	defer ticker.Stop()
	ticking, saved, noted := true, time.Now(), time.Now()
	for {
		select {
		case <-e.quit:
			return
		case <-e.wake:
		case now := <-ticker.C:
			e.mu.Lock()
			e.measure(now)
			e.mu.Unlock()
			if now.Sub(saved) >= saveEvery {
				saved = now
				e.saveHour()
			}
			if now.Sub(noted) >= noteShares {
				noted = now
				e.saveShares()
			}
		}
		e.mu.Lock()
		e.checkDone()
		e.mu.Unlock()
		e.report()
		e.stayAwake()

		// Nothing runs most of the time, and then nothing should wake the computer.
		e.mu.Lock()
		busy := len(e.jobs) > 0 || len(e.shares) > 0
		e.mu.Unlock()
		if busy && !ticking {
			ticker.Reset(reportEvery)
		} else if !busy && ticking {
			ticker.Stop()
			e.saveHour()
		}
		ticking = busy
	}
}

// Sync reports what is new at once, and returns the number of the last change.
func (e *Engine) Sync() int64 {
	e.report()
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.number
}

func (e *Engine) report() {
	e.reporting.Lock()
	defer e.reporting.Unlock()
	e.mu.Lock()
	fresh := e.news
	e.news = news{downloads: map[string]bool{}}
	var change *Change
	if fresh.any() {
		e.number++
		change = &Change{Number: e.number, Downloads: []model.Download{}, Removed: append([]string{}, fresh.removed...)}
		for _, d := range e.list {
			if fresh.downloads[d.ID] {
				change.Downloads = append(change.Downloads, *d)
			}
		}
		if fresh.groups {
			change.Groups = new(e.copyGroups())
		}
		if fresh.settings {
			change.Settings = new(e.settings)
		}
		if fresh.tools {
			change.Tools = new(e.tools.Status())
		}
		if fresh.whenDone {
			change.WhenDone = new(e.whenDone)
		}
	}
	e.mu.Unlock()
	if change != nil && e.events.Changed != nil {
		e.events.Changed(*change)
	}
	for _, d := range fresh.ended {
		if e.events.Ended != nil {
			e.events.Ended(d)
		}
	}
}

// touch marks a download as changed and has it reported soon. Call it with the lock.
func (e *Engine) touch(d *model.Download) {
	e.news.downloads[d.ID] = true
	e.nudge()
}

// noteTools has the status of the video tools reported soon.
func (e *Engine) noteTools() {
	e.mu.Lock()
	e.news.tools = true
	e.mu.Unlock()
	e.nudge()
}

func (e *Engine) nudge() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// save writes downloads as they are now. Progress that may not be on the disk
// yet stays out, so after a crash the database never promises too much.
func (e *Engine) save(ids ...string) error {
	e.saving.Lock()
	defer e.saving.Unlock()
	e.mu.Lock()
	copies := []model.Download{}
	for _, d := range e.pick(ids) {
		c := *d
		if j := e.jobs[d.ID]; j != nil {
			c.Received, c.Parts = j.safe.Received, j.safe.Parts
		}
		copies = append(copies, c)
	}
	e.mu.Unlock()
	return e.store.Save(copies...)
}

func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := State{Number: e.number, Downloads: make([]model.Download, 0, len(e.list)), Groups: e.copyGroups(), Settings: e.settings, Tools: e.tools.Status(), WhenDone: e.whenDone}
	for _, d := range e.list {
		state.Downloads = append(state.Downloads, *d)
	}
	return state
}
