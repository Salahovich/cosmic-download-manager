// Package engine owns the list, the queue, the settings and the state of every
// download. It knows nothing about the window.
package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/network"
	"github.com/Salahovich/cosmic-download-manager/internal/store"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

const (
	reportEvery = 250 * time.Millisecond
	// Asking about more links at once would look like an attack to a server.
	inspections = 8
	// noteShares is how often it is written down how much was shared.
	noteShares = time.Minute
)

// Events are called one after another, never at the same time.
type Events struct {
	Changed func(Change)
	// Ended is called when a download finished or failed.
	Ended func(model.Download)
	// Busy is called with true when the computer should stay awake, and with false when it may sleep.
	Busy func(bool)
	// Done is called with what the person wants when nothing is left to download.
	Done func(action string)
}

type Engine struct {
	client   *fetch.Client
	tools    *tools.Tools
	videos   *video.Reader
	torrents *torrent.Client
	store    *store.Store
	events   Events
	asking   chan struct{}
	wake     chan struct{}
	quit     chan struct{}
	ended    chan struct{}

	// access is how a browser would ask for links it has sent.
	access *memory[*model.Access]
	// looked are the archives that somebody looked into.
	looked *memory[looked]

	// saving keeps writes to the database in the same order as the changes.
	saving sync.Mutex

	// reporting keeps changes in the order of their numbers.
	reporting sync.Mutex

	// running counts jobs until their very last step, longer than jobs does.
	running sync.WaitGroup

	mu     sync.Mutex
	list   []*model.Download
	groups []*model.Group
	jobs   map[string]*job
	// shares are the finished torrents that others get from here.
	shares   map[string]*share
	settings model.Settings
	// global is the limit shared by all downloads without their own.
	global  *fetch.Limiter
	closing bool
	// watching is true while something looks at the clock for snoozed downloads.
	watching bool
	outage   outage
	// awake is what Busy was called with last. Only the loop changes it.
	awake    bool
	whenDone model.WhenDone
	// checking counts the files that are compared with their checksum, or checked for threats.
	checking int
	// scans has a place for each file that is checked for threats at the same time.
	scans chan struct{}
	// life ends when Cosmic closes.
	life context.Context
	end  context.CancelFunc

	// number is that of the last Change.
	number int64
	news   news
	meter  meter
}

// Open loads the list and continues what was running when Cosmic closed.
func Open(database, downloadsFolder, toolsFolder string, events Events) (*Engine, error) {
	return open(database, downloadsFolder, events, func(client *fetch.Client, changed func()) *tools.Tools {
		return tools.Open(toolsFolder, client, changed)
	})
}

// prepareTorrents is for tests, which stay on this computer.
var prepareTorrents = func(*torrent.Client) {}

type toolbox func(client *fetch.Client, changed func()) *tools.Tools

func open(database, downloadsFolder string, events Events, box toolbox) (*Engine, error) {
	if err := os.MkdirAll(filepath.Dir(database), 0o755); err != nil {
		return nil, err
	}
	db, err := store.Open(database)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		client: fetch.NewClient(), store: db, events: events,
		asking: make(chan struct{}, inspections), scans: make(chan struct{}, mostScans), wake: make(chan struct{}, 1), quit: make(chan struct{}), ended: make(chan struct{}),
		jobs: map[string]*job{}, shares: map[string]*share{}, news: news{downloads: map[string]bool{}},
		access: newMemory[*model.Access](mostRemembered), looked: newMemory[looked](mostLooked),
		settings: model.DefaultSettings(downloadsFolder), outage: outage{known: network.Offline, local: network.IsLocal},
	}
	e.life, e.end = context.WithCancel(context.Background())
	e.list, err = db.Downloads()
	var problem error
	e.groups, problem = db.Groups()
	if err = errors.Join(err, problem, db.Settings(&e.settings)); err != nil {
		db.Close()
		return nil, err
	}
	if e.settings.SpeedMode == model.SpeedUnlimited && e.settings.SpeedLimit > 0 {
		e.settings.SpeedMode = model.SpeedModerate
		e.settings.ModerateSpeed = e.settings.SpeedLimit
	}
	e.settings.NormalizeSpeed()
	e.global = fetch.NewLimiter(e.settings.SpeedLimit)
	e.client.SetProxy(e.Proxy)
	e.client.SetOffline(func() bool { return e.outage.known() })
	e.tools = box(e.client, e.noteTools)
	e.videos = video.NewReader(e.client, e.tools, func() string { return e.Settings().SignIn })
	e.videos.Environment = func() []string { return proxyOf(e.Settings()).Environment() }
	e.torrents = torrent.NewClient(filepath.Join(filepath.Dir(database), "torrents"), e.Proxy)
	e.torrents.LimitUpload(e.settings.UploadLimit)
	prepareTorrents(e.torrents)
	go e.loop()
	e.mu.Lock()
	for _, d := range e.list {
		switch {
		case d.Status == model.Active:
			d.Status = model.Queued
		case d.Status == model.Finished:
			if unverified(d) {
				e.verify(d)
			}
			if d.Torrent != nil && d.Torrent.Sharing {
				e.share(d)
			}
		}
	}
	e.tidyGroups()
	e.schedule()
	e.mu.Unlock()
	return e, nil
}

// Close stops all downloads and keeps what they received.
func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closing {
		e.mu.Unlock()
		return nil
	}
	e.closing = true
	e.end()
	for _, j := range e.jobs {
		j.cancel(errStopped)
	}
	for _, s := range e.shares {
		s.cancel()
	}
	e.mu.Unlock()
	e.running.Wait()
	e.torrents.Close()
	e.tools.Close()
	close(e.quit)
	<-e.ended
	if e.awake && e.events.Busy != nil {
		e.events.Busy(false)
	}
	e.saveHour()
	return e.store.Close()
}

// InstallTools downloads what video sites need, or brings it up to date.
func (e *Engine) InstallTools() { e.tools.Install() }

func (e *Engine) find(id string) *model.Download {
	for _, d := range e.list {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// pick returns the downloads with these ids that still exist. Call it with the lock.
func (e *Engine) pick(ids []string) []*model.Download {
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	found := []*model.Download{}
	for _, d := range e.list {
		if wanted[d.ID] {
			found = append(found, d)
		}
	}
	return found
}
