// Package app connects the engine to the window. It decides nothing itself.
package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/browser"
	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/icons"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/power"
	"github.com/Salahovich/cosmic-download-manager/internal/update"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// HiddenFlag starts Cosmic in the tray, without a window.
const HiddenFlag = "--hidden"

// Service has the calls that the interface can make. The TypeScript side is
// frontend/src/backend/engine.ts.
type Service struct {
	folder   string
	cache    string
	notifier *notifications.NotificationService
	engine   *engine.Engine
	icons    *icons.Store
	hidden   atomic.Bool

	bridge   *browser.Bridge
	listener io.Closer

	agents        *agents
	agentApps     *agent.Apps
	agentListener io.Closer

	// show brings the window of Cosmic to the front.
	show func()
	mu   sync.Mutex
	// links came from browsers and wait for the window.
	links  []BrowserLink
	smalls map[string]*small
	// stopFinding ends the search for files on a website.
	stopFinding context.CancelFunc
	// opened counts the small windows there have been.
	opened int

	updater *update.Updater
	// updates ends when Cosmic does.
	updates context.Context
	stop    context.CancelFunc
	// relabel gives the menu next to the clock the words of the language.
	relabel func()
	// announced is the version that the person was told about.
	announced atomic.Value
}

// New keeps its data in the folder. What can be fetched again goes into cache:
// the programs for video sites, the icons of websites, and newer versions of Cosmic.
func New(folder, cache, version string, notifier *notifications.NotificationService, bridge *browser.Bridge, apps *agent.Apps) *Service {
	s := &Service{folder: folder, cache: cache, notifier: notifier, bridge: bridge, agentApps: apps, smalls: map[string]*small{}, relabel: func() {}}
	proxy := func(request *http.Request) (*url.URL, error) { return s.engine.Proxy(request) }
	s.icons = icons.New(filepath.Join(cache, "icons"), proxy)
	s.updates, s.stop = context.WithCancel(context.Background())
	program, _ := os.Executable()
	s.updater = update.New(filepath.Join(cache, "update"), version, update.BuiltIn(), update.Installed(program), proxy, s.updated)
	return s
}

// ServiceStartup is called by Wails before the window opens.
func (s *Service) ServiceStartup(context.Context, application.ServiceOptions) error {
	downloads, err := disk.DownloadsFolder()
	if err != nil {
		return err
	}
	s.engine, err = engine.Open(filepath.Join(s.folder, "cosmic.db"), downloads, filepath.Join(s.cache, "tools"), engine.Events{
		Changed: s.changed, Ended: s.ended, Busy: power.KeepAwake, Done: s.done,
	})
	if err != nil {
		return err
	}
	s.agents = s.newAgents()
	s.relabel()
	go s.updater.Run(s.updates, func() bool { return s.engine.Settings().AutoUpdate })
	return nil
}

// ServiceShutdown is called by Wails when the app quits.
func (s *Service) ServiceShutdown() error {
	s.stop()
	for _, listener := range []io.Closer{s.listener, s.agentListener} {
		if listener != nil {
			_ = listener.Close()
		}
	}
	return s.engine.Close()
}

// changed tells the window what is new. A hidden window does not need to know.
func (s *Service) changed(change engine.Change) {
	s.changedSmall(change)
	if change.Settings != nil {
		s.relabel()
	}
	if change.WhenDone != nil && change.WhenDone.At != nil {
		// The window only learns about it when it is open.
		go s.lastMinute(change.WhenDone.Action)
	}
	if !s.hidden.Load() {
		application.Get().Event.Emit("changes", change)
	}
}

func (s *Service) ended(d model.Download) {
	if s.endedSmall(d) {
		return
	}
	settings := s.engine.Settings()
	options := notifications.NotificationOptions{ID: "download-" + d.ID, Title: s.say("Download finished"), Body: d.Name}
	switch {
	case d.Security != nil && d.Security.Rating == model.Bad:
		options.Title, options.Body = s.say(d.Security.Title), s.say(d.Security.Detail)
	case d.Verdict == model.Differs:
		options.Title, options.Body = s.say("This file is not the right one"), d.Name+"\n"+s.say("Its checksum differs from yours.")
	case d.Status == model.Finished && settings.NotifyWhenFinished:
	case d.Status == model.Failed && settings.NotifyWhenFailed:
		options.Title, options.Body = s.say("Download failed"), d.Name+"\n"+s.say(d.Failure.Message)
	default:
		return
	}
	s.notify(options)
}

// Shown and Hidden follow the window.
func Shown(s *Service) {
	if s.hidden.Swap(false) {
		application.Get().Event.Emit("refresh", nil)
	}
}

func Hidden(s *Service) { s.hidden.Store(true) }

func (s *Service) State() engine.State { return s.engine.State() }

func (s *Service) Inspect(ctx context.Context, url string) (model.LinkInfo, error) {
	return s.engine.Inspect(ctx, url)
}

// Sync returns the number of the last change, which is on its way to the window by then.
func (s *Service) Sync() int64 { return s.engine.Sync() }

func (s *Service) Add(downloads []model.NewDownload, group string) error {
	s.agents.questions.sign(downloads)
	ids, err := s.engine.AddAll(downloads, group)
	if err == nil {
		s.agents.questions.answered(downloads, ids)
	}
	return err
}

func (s *Service) Group(ids []string, name string) error { return s.engine.Group(ids, name) }

func (s *Service) Ungroup(ids []string) error { return s.engine.Ungroup(ids) }

func (s *Service) EditGroup(id string, changes engine.GroupChanges) error {
	return s.engine.EditGroup(id, changes)
}

func (s *Service) Edit(ids []string, changes engine.Changes) error {
	return s.engine.Edit(ids, changes)
}

func (s *Service) Pause(ids []string) error { return s.engine.Pause(ids) }

func (s *Service) Resume(ids []string) error { return s.engine.Resume(ids) }

// Snooze takes the time in milliseconds since 1970.
func (s *Service) Snooze(ids []string, at int64) error { return s.engine.Snooze(ids, at) }

func (s *Service) StartNow(ids []string) error { return s.engine.StartNow(ids) }

func (s *Service) Remove(ids []string, deleteFiles bool) error {
	return s.engine.Remove(ids, deleteFiles)
}

// finding is how far the search for files on a website is.
type finding struct {
	Pages int `json:"pages"`
	Files int `json:"files"`
}

// FindFiles looks for files on a page and on those behind it. Only one search runs at a time.
func (s *Service) FindFiles(ctx context.Context, url, depth string) (model.SiteFiles, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.mu.Lock()
	if s.stopFinding != nil {
		s.stopFinding()
	}
	s.stopFinding = stop
	s.mu.Unlock()
	return s.engine.FindFiles(ctx, url, depth, func(pages, files int) {
		if ctx.Err() == nil {
			application.Get().Event.Emit("finding", finding{pages, files})
		}
	})
}

// StopFinding ends the search, which then returns what it has.
func (s *Service) StopFinding() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopFinding != nil {
		s.stopFinding()
	}
}

// LookInside returns the files in a ZIP, 7z, RAR or ISO file that is still on its server.
func (s *Service) LookInside(ctx context.Context, url string) ([]model.TorrentFile, error) {
	return s.engine.LookInside(ctx, url)
}

// Swarm returns the files of a torrent, the people it is exchanged with, and how far each of so many slices is.
func (s *Service) Swarm(id string, blocks int) (model.Swarm, error) {
	return s.engine.Swarm(id, blocks)
}

// Share begins or ends giving finished torrents to others.
func (s *Service) Share(ids []string, on bool) error { return s.engine.Share(ids, on) }

// ReadTorrent takes the content of a .torrent file.
func (s *Service) ReadTorrent(content []byte) (model.LinkInfo, error) {
	return s.engine.ReadTorrent(content)
}

// Open and ShowInFolder take an id and never a path, so a page can only reach
// files that Cosmic downloaded.
func (s *Service) Open(id string) error {
	path, err := s.engine.Openable(id)
	if err != nil {
		return err
	}
	return openFile(path)
}

func (s *Service) ShowInFolder(id string) error {
	path, err := s.engine.Path(id)
	if err != nil {
		return err
	}
	return application.Get().Env.OpenFileManager(path, true)
}

func (s *Service) UpdateSettings(changes map[string]json.RawMessage) error {
	if text, ok := changes["startWithSystem"]; ok {
		var on bool
		if err := json.Unmarshal(text, &on); err != nil {
			return err
		}
		if err := startWithSystem(on); err != nil {
			return err
		}
	}
	return s.engine.UpdateSettings(changes)
}

// SiteIcon returns a data address, or nothing. Without ask it only looks on disk.
func (s *Service) SiteIcon(ctx context.Context, link string, ask bool) string {
	return s.icons.Get(ctx, link, ask)
}

func (s *Service) InstallTools() { s.engine.InstallTools() }

func startWithSystem(on bool) error {
	autostart := application.Get().Autostart
	if on {
		return autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{HiddenFlag}})
	}
	return autostart.Disable()
}

func (s *Service) History(days int) (model.History, error) { return s.engine.History(days) }

func (s *Service) ClearHistory() error { return s.engine.ClearHistory() }
