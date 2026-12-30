// Package engine owns the list, the queue, the settings and the state of every
// download. It knows nothing about the window.
package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/archive"
	"github.com/Salahovich/cosmic-download-manager/internal/disk"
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
	// access is how a browser would ask for links it has sent.
	access map[string]*model.Access
	// looked are the archives that somebody looked into.
	looked map[string]looked
	outage outage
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

	number          int64
	changed         map[string]bool
	removed         []string
	groupsChanged   bool
	settingsChanged bool
	toolsChanged    bool
	whenDoneChanged bool
	justEnded       []model.Download

	meter meter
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
		jobs: map[string]*job{}, shares: map[string]*share{}, changed: map[string]bool{}, access: map[string]*model.Access{}, looked: map[string]looked{},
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
	ended := e.justEnded
	e.justEnded = nil
	var change *Change
	if len(e.changed) > 0 || len(e.removed) > 0 || e.groupsChanged || e.settingsChanged || e.toolsChanged || e.whenDoneChanged {
		e.number++
		change = &Change{Number: e.number, Downloads: []model.Download{}, Removed: append([]string{}, e.removed...)}
		for _, d := range e.list {
			if e.changed[d.ID] {
				change.Downloads = append(change.Downloads, *d)
			}
		}
		if e.groupsChanged {
			change.Groups = new(e.copyGroups())
		}
		if e.settingsChanged {
			change.Settings = new(e.settings)
		}
		if e.toolsChanged {
			change.Tools = new(e.tools.Status())
		}
		if e.whenDoneChanged {
			change.WhenDone = new(e.whenDone)
		}
		clear(e.changed)
		e.removed, e.groupsChanged, e.settingsChanged, e.toolsChanged, e.whenDoneChanged = nil, false, false, false, false
	}
	e.mu.Unlock()
	if change != nil && e.events.Changed != nil {
		e.events.Changed(*change)
	}
	for _, d := range ended {
		if e.events.Ended != nil {
			e.events.Ended(d)
		}
	}
}

// touch marks a download as changed and has it reported soon. Call it with the lock.
func (e *Engine) touch(d *model.Download) {
	e.changed[d.ID] = true
	e.nudge()
}

// noteTools has the status of the video tools reported soon.
func (e *Engine) noteTools() {
	e.mu.Lock()
	e.toolsChanged = true
	e.mu.Unlock()
	e.nudge()
}

// InstallTools downloads what video sites need, or brings it up to date.
func (e *Engine) InstallTools() { e.tools.Install() }

func (e *Engine) nudge() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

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

// Add puts downloads at the end of the queue. With a name for a group, they are kept together.
func (e *Engine) Add(entries []model.NewDownload, group string) error {
	_, err := e.add(entries, group)
	return err
}

// AddOne returns the id of the new download.
func (e *Engine) AddOne(entry model.NewDownload) (string, error) {
	added, err := e.add([]model.NewDownload{entry}, "")
	if err != nil {
		return "", err
	}
	return added[0].ID, nil
}

// Download returns one of the list.
func (e *Engine) Download(id string) (model.Download, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d := e.find(id); d != nil {
		return *d, true
	}
	return model.Download{}, false
}

func (e *Engine) add(entries []model.NewDownload, group string) ([]*model.Download, error) {
	e.mu.Lock()
	settings := e.settings
	e.mu.Unlock()
	now := time.Now().UnixMilli()
	added := []*model.Download{}
	for index, entry := range entries {
		if torrent.IsLink(entry.URL) {
			d, err := e.addTorrent(entry)
			if err != nil {
				return nil, err
			}
			if name := strings.TrimSpace(entry.Name); name != "" {
				d.Name = disk.CleanName(name)
			}
			d.Kind = d.FindKind()
			added = append(added, e.fill(d, entry, settings, now+int64(index)))
			continue
		}
		if err := checkLink(entry.URL); err != nil {
			return nil, err
		}
		checksum, err := takeChecksum(entry.Checksum)
		if err != nil {
			return nil, err
		}
		name := cmp.Or(strings.TrimSpace(entry.Name), model.NameFromLink(entry.URL))
		quality := entry.Quality
		if quality == "" && video.IsPage(entry.URL) {
			quality = settings.VideoQuality
		}
		if quality != "" {
			quality = video.CleanQuality(quality)
			name = videoName(name, quality)
		}
		name = disk.CleanName(name)
		if entry.Inside && len(entry.Skip) > 0 {
			d, err := e.addInside(entry, name)
			if err != nil {
				return nil, err
			}
			added = append(added, e.fill(d, entry, settings, now+int64(index)))
			continue
		}
		d := &model.Download{Name: name, Kind: model.KindOf(name), Quality: quality, Access: e.accessTo(entry.URL), Checksum: checksum}
		added = append(added, e.fill(d, entry, settings, now+int64(index)))
	}
	var together *model.Group
	if group = strings.TrimSpace(group); group != "" && len(added) > 1 {
		together = newGroup(group)
		for _, d := range added {
			d.Group = together.ID
		}
	}
	if err := e.store.Add(added); err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.list = append(e.list, added...)
	for _, d := range added {
		e.touch(d)
	}
	if together != nil {
		e.groups, e.groupsChanged = append(e.groups, together), true
	}
	e.schedule()
	e.mu.Unlock()
	if together == nil {
		return added, nil
	}
	return added, e.saveGroups()
}

// fill adds what the person chose, and what is the same for every new download.
func (e *Engine) fill(d *model.Download, entry model.NewDownload, settings model.Settings, addedAt int64) *model.Download {
	d.URL, d.Folder, d.Status, d.Parts = entry.URL, cmp.Or(entry.Folder, settings.Folder), model.Queued, []model.Part{}
	d.Connections, d.SpeedLimit = clampConnections(entry.Connections), entry.SpeedLimit
	d.StartAt, d.OneByOne, d.Resumable, d.AddedAt = entry.StartAt, entry.OneByOne, true, addedAt
	if settings.SortByKind {
		d.Folder = filepath.Join(d.Folder, d.Kind.Folder())
	}
	return d
}

func checkLink(link string) error {
	parsed, err := url.Parse(link)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("Cosmic can only download links that start with http:// or https://.")
	}
	return nil
}

func clampConnections(count int) int { return min(max(count, 0), fetch.MaxConnections) }

func (e *Engine) Pause(ids []string) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status != model.Active && d.Status != model.Queued {
			continue
		}
		e.stop(d, model.Paused)
		d.StartAt = nil
		changed = append(changed, d.ID)
	}
	e.schedule()
	e.mu.Unlock()
	return e.save(changed...)
}

// Resume continues paused downloads and tries failed ones again.
func (e *Engine) Resume(ids []string) error {
	e.mu.Lock()
	changed := []string{}
	for _, d := range e.pick(ids) {
		if d.Status != model.Paused && d.Status != model.Failed {
			continue
		}
		d.Status, d.Failure = model.Queued, nil
		e.outage.since = time.Time{}
		e.touch(d)
		changed = append(changed, d.ID)
	}
	e.schedule()
	e.mu.Unlock()
	return e.save(changed...)
}

// Remove takes downloads off the list. Unfinished files always go, finished
// ones only when asked.
func (e *Engine) Remove(ids []string, deleteFiles bool) error {
	e.mu.Lock()
	picked := e.pick(ids)
	finished := []model.Download{}
	for _, d := range picked {
		if d.Status == model.Finished {
			finished = append(finished, *d)
		}
	}
	e.mu.Unlock()

	kept := map[string]bool{}
	var problem error
	for _, d := range finished {
		if !deleteFiles {
			break
		}
		remove := func() error { return os.Remove(d.Path) }
		if d.Torrent != nil {
			e.holdShare(d.ID)
			remove = func() error { return e.removeFinished(d) }
		}
		if d.Inside != nil && d.Inside.Many {
			remove = func() error { return archive.Remove(d.Path, d.Inside.Plan) }
		}
		if err := remove(); err != nil && !errors.Is(err, os.ErrNotExist) {
			kept[d.ID] = true
			problem = errors.New("Could not delete " + d.Name + ". It may be open in another program.")
		}
	}

	e.mu.Lock()
	gone := map[string]bool{}
	ends, leftovers := []chan struct{}{}, []string{}
	copies := []model.Download{}
	for _, d := range picked {
		if kept[d.ID] || e.find(d.ID) == nil {
			continue
		}
		gone[d.ID] = true
		e.removed = append(e.removed, d.ID)
		copies = append(copies, *d)
		if s := e.shares[d.ID]; s != nil {
			s.cancel()
			ends = append(ends, s.done)
		}
		if j := e.jobs[d.ID]; j != nil {
			j.cancel(errStopped)
			ends = append(ends, j.done)
		} else if d.Status != model.Finished {
			leftovers = append(leftovers, d.Path)
		}
	}
	e.list = slices.DeleteFunc(e.list, func(d *model.Download) bool { return gone[d.ID] })
	loose := e.tidyGroups()
	e.nudge()
	e.schedule()
	e.mu.Unlock()

	removed := []string{}
	for id := range gone {
		removed = append(removed, id)
	}
	err := errors.Join(e.store.Remove(removed), e.saveLoose(loose))
	for _, done := range ends {
		<-done
	}
	e.forgetTorrents(copies)
	for _, path := range leftovers {
		removeUnfinished(path)
	}
	return errors.Join(problem, err)
}

// removeUnfinished checks the ending, so that a mix-up can never cost a finished file.
func removeUnfinished(path string) {
	if !strings.HasSuffix(path, disk.Suffix) {
		return
	}
	remove := os.Remove
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		remove = video.Clean
		if torrent.IsFolder(path) {
			remove = torrent.Clean
		}
		if archive.IsFolder(path) {
			remove = os.RemoveAll
		}
	}
	if err := remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Println("could not remove an unfinished file:", err)
	}
	if !archive.IsFolder(path) {
		_ = os.RemoveAll(archive.Folder(path))
	}
}

// Changes is what can be edited after a download was added. Nil leaves it as it is.
type Changes struct {
	Name        *string  `json:"name"`
	Folder      *string  `json:"folder"`
	URL         *string  `json:"url"`
	Connections *int     `json:"connections"`
	SpeedLimit  OwnLimit `json:"speedLimit"`
	// Quality only applies to videos from pages.
	Quality *string `json:"quality"`
	// Checksum can be any text with a checksum in it. An empty one takes it away.
	Checksum *string `json:"checksum"`
	// Skip are the numbers of the files in a torrent that are not wanted.
	Skip *[]int `json:"skip"`
}

// OwnLimit tells apart "not mentioned" and null, which means the global limit.
type OwnLimit struct {
	Set   bool
	Value *int64
}

func (o *OwnLimit) UnmarshalJSON(text []byte) error {
	o.Set = true
	return json.Unmarshal(text, &o.Value)
}

func (e *Engine) Edit(ids []string, changes Changes) error {
	if changes.URL != nil {
		if err := checkLink(*changes.URL); err != nil {
			return err
		}
	}
	checksum := ""
	if changes.Checksum != nil {
		var err error
		if checksum, err = takeChecksum(*changes.Checksum); err != nil {
			return err
		}
	}
	e.mu.Lock()
	finished := []model.Download{}
	var problem error
	for _, d := range e.pick(ids) {
		if d.Status == model.Finished {
			finished = append(finished, *d)
			continue
		}
		if changes.Skip != nil && d.Torrent != nil {
			problem = errors.Join(problem, e.skip(d, *changes.Skip))
		}
		if changes.Checksum != nil && d.Torrent == nil && d.Inside == nil {
			d.Checksum = checksum
		}
		if changes.Name != nil {
			d.Name = disk.CleanName(*changes.Name)
			d.Kind = d.FindKind()
		}
		if changes.Quality != nil && d.Quality != "" {
			if quality := video.CleanQuality(*changes.Quality); quality != d.Quality {
				d.Quality, d.Name = quality, disk.CleanName(videoName(d.Name, quality))
				d.Kind = d.FindKind()
				e.restart(d)
			}
		}
		if changes.Folder != nil {
			d.Folder = *changes.Folder
		}
		j := e.jobs[d.ID]
		if changes.Connections != nil {
			d.Connections = clampConnections(*changes.Connections)
			if j != nil && j.transfer != nil {
				j.transfer.SetConnections(e.connections(d))
			}
		}
		if changes.SpeedLimit.Set {
			d.SpeedLimit = changes.SpeedLimit.Value
			if j != nil && j.transfer != nil {
				j.transfer.SetLimiter(e.limiter(d))
			}
		}
		if changes.URL != nil && *changes.URL != d.URL && d.Torrent == nil {
			e.relink(d, *changes.URL)
		}
		e.touch(d)
	}
	e.schedule()
	e.mu.Unlock()

	for _, d := range finished {
		if err := e.moveFinished(d, changes); err != nil {
			problem = errors.Join(problem, err)
		}
	}
	return errors.Join(problem, e.save(ids...))
}

// relink gives a download a new link and continues, if the server can prove
// that it is the same file. Call it with the lock.
func (e *Engine) relink(d *model.Download, link string) {
	d.URL, d.Access = link, e.access[link]
	if d.ETag == "" && d.LastModified == "" {
		e.restart(d)
		return
	}
	e.again(d)
}

// restart throws away what a download received. Call it with the lock.
func (e *Engine) restart(d *model.Download) {
	d.Received, d.Parts, d.Resumable, d.Security = 0, []model.Part{}, true, nil
	if j := e.jobs[d.ID]; j != nil {
		j.startOver = true
	}
	e.again(d)
}

// again starts a running or failed download once more. Call it with the lock.
func (e *Engine) again(d *model.Download) {
	switch d.Status {
	case model.Active, model.Failed:
		e.stop(d, model.Queued)
		d.Failure = nil
	}
}

func (e *Engine) moveFinished(d model.Download, changes Changes) error {
	if changes.Name == nil && changes.Folder == nil {
		return nil
	}
	name, folder := d.Name, d.Folder
	if changes.Name != nil {
		name = *changes.Name
	}
	if changes.Folder != nil {
		folder = *changes.Folder
	}
	place := disk.Place
	if d.Torrent != nil {
		defer e.holdShare(d.ID)()
		if d.Torrent.Many {
			place = disk.PlaceFolder
		}
	}
	if d.Inside != nil && d.Inside.Many {
		place = disk.PlaceFolder
	}
	path, err := place(d.Path, folder, name)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(d.Name + " is no longer in its folder.")
	}
	if err != nil {
		return errors.New("Could not move " + d.Name + ". It may be open in another program.")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if now := e.find(d.ID); now != nil {
		now.Path, now.Folder, now.Name = path, folder, filepath.Base(path)
		now.Kind = now.FindKind()
		e.touch(now)
	}
	return nil
}

// UpdateSettings takes the settings that change, by their JSON names.
func (e *Engine) UpdateSettings(changes map[string]json.RawMessage) error {
	text, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	e.saving.Lock()
	defer e.saving.Unlock()
	e.mu.Lock()
	next := e.settings
	if err := json.Unmarshal(text, &next); err != nil {
		e.mu.Unlock()
		return err
	}
	next.Simultaneous = min(max(next.Simultaneous, 1), 50)
	next.Connections = clampConnections(next.Connections)
	next.Tries = min(max(next.Tries, 1), 100)
	next.SpeedLimit, next.UploadLimit = max(next.SpeedLimit, 0), max(next.UploadLimit, 0)
	if err := proxyOf(next).Check(); err != nil {
		e.mu.Unlock()
		return err
	}
	otherProxy := proxyOf(next) != proxyOf(e.settings)
	connections := next.Connections != e.settings.Connections
	otherShare := next.Share != e.settings.Share
	e.settings, e.settingsChanged = next, true
	e.global.Set(next.SpeedLimit)
	e.torrents.LimitUpload(next.UploadLimit)
	if otherShare {
		e.reshare()
	}
	for id, j := range e.jobs {
		if d := e.find(id); connections && d != nil && j.transfer != nil {
			j.transfer.SetConnections(e.connections(d))
		}
	}
	e.schedule()
	e.nudge()
	e.mu.Unlock()
	if otherProxy {
		// Connections that wait for more work still go the old way.
		e.client.SetProxy(e.Proxy)
	}
	return e.store.SaveSettings(next)
}

func (e *Engine) connections(d *model.Download) int {
	return cmp.Or(d.Connections, e.settings.Connections)
}

func (e *Engine) limiter(d *model.Download) *fetch.Limiter {
	if d.SpeedLimit == nil {
		return e.global
	}
	return fetch.NewLimiter(*d.SpeedLimit)
}

// Path is where a finished file is. Openable is the one for opening it.
func (e *Engine) Path(id string) (string, error) {
	e.mu.Lock()
	d := e.find(id)
	if d == nil || d.Status != model.Finished {
		e.mu.Unlock()
		return "", errors.New("This download is not finished.")
	}
	path, name := d.Path, d.Name
	e.mu.Unlock()
	if _, err := os.Stat(path); err != nil {
		return "", errors.New(name + " is no longer in its folder.")
	}
	return path, nil
}

func (e *Engine) Settings() model.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings
}
