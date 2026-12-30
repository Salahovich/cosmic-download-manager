package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const megabyte = 1 << 20

type file struct {
	data []byte
	tag  string
}

var files sync.Map

func content(seed byte, size int) file {
	key := [2]int{int(seed), size}
	if known, ok := files.Load(key); ok {
		return known.(file)
	}
	data := make([]byte, size)
	rand.NewChaCha8([32]byte{seed}).Read(data)
	made := file{data, fmt.Sprintf(`"%x"`, sha256.Sum256(data))}
	files.Store(key, made)
	return made
}

// site serves /1.bin, /2.bin and so on, each with its own bytes, at a steady speed.
type site struct {
	*httptest.Server
	size, speed int
	noRanges    bool
	broken      atomic.Bool
	requests    atomic.Int32
}

func (s *site) data(path string) []byte { return content(path[1], s.size).data }

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.requests.Add(1)
	if s.broken.Load() {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	file := content(r.URL.Path[1], s.size)
	if s.noRanges {
		r.Header.Del("Range")
	}
	if r.URL.Query().Get("tag") != "no" {
		w.Header().Set("ETag", file.tag)
	}
	if s.speed > 0 {
		w = slowly{w, s.speed}
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.data))
}

type slowly struct {
	http.ResponseWriter
	speed int
}

func (s slowly) Write(data []byte) (int, error) {
	sent := 0
	for len(data) > 0 {
		n, err := s.ResponseWriter.Write(data[:min(s.speed/50, len(data))])
		sent += n
		if err != nil {
			return sent, err
		}
		s.ResponseWriter.(http.Flusher).Flush()
		data = data[n:]
		time.Sleep(time.Second / 50)
	}
	return sent, nil
}

func serve(t *testing.T, size, speed int) *site {
	t.Helper()
	s := &site{size: size, speed: speed}
	s.Server = httptest.NewServer(s)
	t.Cleanup(s.Close)
	return s
}

type fixture struct {
	*Engine
	t      *testing.T
	folder string
	site   *site
	ended  chan model.Download
	done   chan string
	awake  atomic.Bool
}

func setup(t *testing.T, s *site) *fixture {
	t.Helper()
	f := &fixture{t: t, folder: filepath.Join(t.TempDir(), "in"), site: s}
	f.open()
	t.Cleanup(func() { f.Close() })
	return f
}

func (f *fixture) database() string {
	return filepath.Join(filepath.Dir(f.folder), "data", "cosmic.db")
}

func (f *fixture) open() {
	f.t.Helper()
	f.ended = make(chan model.Download, 100)
	f.done = make(chan string, 1)
	e, err := Open(f.database(), f.folder, filepath.Join(filepath.Dir(f.folder), "tools"), Events{
		Ended: func(d model.Download) { f.ended <- d }, Busy: f.awake.Store, Done: func(action string) { f.done <- action },
	})
	if err != nil {
		f.t.Fatal(err)
	}
	f.Engine = e
}

func (f *fixture) check(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) add(paths ...string) []string {
	f.t.Helper()
	entries := []model.NewDownload{}
	for _, path := range paths {
		entries = append(entries, model.NewDownload{URL: f.site.URL + path})
	}
	f.check(f.Add(entries, ""))
	ids := []string{}
	for _, d := range f.State().Downloads[len(f.State().Downloads)-len(paths):] {
		ids = append(ids, d.ID)
	}
	return ids
}

func (f *fixture) get(id string) model.Download {
	for _, d := range f.State().Downloads {
		if d.ID == id {
			return d
		}
	}
	return model.Download{}
}

func (f *fixture) until(what string, test func() bool) {
	f.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if test() {
			return
		}
	}
	f.t.Fatalf("waited too long until %s: %+v", what, f.State().Downloads)
}

func (f *fixture) is(id string, status model.Status) {
	f.t.Helper()
	f.until("it is "+string(status), func() bool { return f.get(id).Status == status })
}

func (f *fixture) partly(id string) {
	f.t.Helper()
	f.until("some bytes arrived", func() bool { d := f.get(id); return d.Status == model.Active && d.Received > 0 })
}

func (f *fixture) right(id string) {
	f.t.Helper()
	d := f.get(id)
	got, err := os.ReadFile(d.Path)
	f.check(err)
	if !bytes.Equal(got, f.site.data(strings.TrimPrefix(d.URL, f.site.URL))) {
		f.t.Errorf("%s has wrong bytes", d.Name)
	}
}

// files lists the folder, to notice anything left behind.
func (f *fixture) files() []string {
	names := []string{}
	entries, _ := os.ReadDir(f.folder)
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestDownloadsAndRemembers(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 3*megabyte, 0))
	ids := f.add("/1.bin", "/2.bin", "/1.bin")
	for _, id := range ids {
		f.is(id, model.Finished)
		f.right(id)
	}
	if got := f.files(); !slices.Equal(got, []string{"1 (1).bin", "1.bin", "2.bin"}) {
		t.Errorf("files: %v", got)
	}
	f.until("all ended", func() bool { return len(f.ended) == 3 })
	f.check(f.Close())
	f.open()
	if d := f.get(ids[0]); d.Status != model.Finished || *d.Size != 3*megabyte || d.Seconds <= 0 {
		t.Errorf("after a restart: %+v", d)
	}
	h, err := f.History(1)
	f.check(err)
	if len(h.Files) != 3 || len(h.Hours) == 0 || h.Hours[len(h.Hours)-1].Bytes == 0 {
		t.Errorf("history: %+v", h)
	}
}

func TestQueue(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 2*megabyte))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"simultaneous": json.RawMessage("2")}))
	ids := f.add("/1.bin", "/2.bin", "/3.bin", "/4.bin")
	most := 0
	f.until("all finished", func() bool {
		active, done := 0, 0
		for _, d := range f.State().Downloads {
			switch d.Status {
			case model.Active:
				active++
			case model.Finished:
				done++
			}
		}
		most = max(most, active)
		return done == len(ids)
	})
	if most != 2 {
		t.Errorf("%d ran at once", most)
	}
}

func TestPauseResumeAndRestart(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 12*megabyte, 3*megabyte))
	id := f.add("/1.bin")[0]
	f.partly(id)
	f.check(f.Pause([]string{id}))
	f.check(f.Resume([]string{id})) // at once, while the first job is still ending
	f.partly(id)
	f.check(f.Pause([]string{id}))
	f.until("the job ended", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) == 0 })
	before := f.get(id)
	if before.Status != model.Paused || before.Received == 0 || before.Speed != 0 {
		t.Fatalf("paused: %+v", before)
	}
	f.check(f.Close())
	f.open()
	if after := f.get(id); after.Received != before.Received || after.Status != model.Paused {
		t.Errorf("had %d, after a restart %d", before.Received, after.Received)
	}
	f.check(f.Resume([]string{id}))
	f.partly(id)
	if d := f.get(id); d.Received < before.Received {
		t.Error("started again instead of continuing")
	}
	f.check(f.Close()) // running
	f.open()
	f.is(id, model.Finished)
	f.right(id)
	if got := f.files(); len(got) != 1 {
		t.Errorf("files: %v", got)
	}
}

func TestStreamStartsAgainAfterAPause(t *testing.T) {
	t.Parallel()
	s := serve(t, 4*megabyte, 4*megabyte)
	s.noRanges = true
	f := setup(t, s)
	id := f.add("/1.bin")[0]
	f.partly(id)
	if d := f.get(id); d.Resumable || len(d.Parts) != 0 || d.Speed == 0 && d.Received == 0 {
		t.Errorf("a stream: %+v", d)
	}
	f.check(f.Pause([]string{id}))
	f.until("nothing is left", func() bool { return f.get(id).Received == 0 && len(f.files()) == 0 })
	f.check(f.Resume([]string{id}))
	f.is(id, model.Finished)
	f.right(id)
}

func TestExpiredLinkGetsANewOne(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"", "?tag=no"} {
		f := setup(t, serve(t, 8*megabyte, 3*megabyte))
		f.check(f.UpdateSettings(map[string]json.RawMessage{"tries": json.RawMessage("1")}))
		id := f.add("/1.bin" + query)[0]
		f.partly(id)
		f.check(f.Pause([]string{id}))
		f.until("the job ended", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) == 0 })
		f.site.broken.Store(true)
		f.check(f.Resume([]string{id}))
		f.is(id, model.Failed)
		if d := f.get(id); !strings.Contains(d.Failure.Message, "expired") || d.Received == 0 {
			t.Errorf("failed: %+v, received %d", d.Failure, d.Received)
		}
		f.site.broken.Store(false)
		link := f.site.URL + "/1.bin?new=1&" + strings.TrimPrefix(query, "?")
		f.check(f.Edit([]string{id}, Changes{URL: &link}))
		f.is(id, model.Finished)
		got, err := os.ReadFile(f.get(id).Path)
		f.check(err)
		if !bytes.Equal(got, f.site.data("/1.bin")) {
			t.Error("wrong bytes")
		}
	}
}

func TestEditWhileRunningAndAfter(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 4*megabyte, 2*megabyte))
	id := f.add("/1.bin")[0]
	f.partly(id)
	moved := filepath.Join(f.folder, "moved")
	var changes Changes
	f.check(json.Unmarshal([]byte(`{"name":"film: one.mp4","speedLimit":1048576,"connections":3}`), &changes))
	changes.Folder = &moved
	f.check(f.Edit([]string{id}, changes))
	if d := f.get(id); d.Name != "film_ one.mp4" || d.Kind != "video" || *d.SpeedLimit != megabyte {
		t.Errorf("edited: %+v", d)
	}
	f.check(json.Unmarshal([]byte(`{"speedLimit":null}`), &changes))
	f.check(f.Edit([]string{id}, changes))
	if d := f.get(id); d.SpeedLimit != nil {
		t.Error("null did not bring back the global limit")
	}
	f.is(id, model.Finished)
	if d := f.get(id); d.Path != filepath.Join(moved, "film_ one.mp4") {
		t.Errorf("at %s", d.Path)
	}

	name := "b.mkv"
	f.check(f.Edit([]string{id}, Changes{Name: &name, Folder: &f.folder}))
	if d := f.get(id); d.Path != filepath.Join(f.folder, name) || d.Name != name {
		t.Errorf("at %s", d.Path)
	}
	path, err := f.Path(id)
	f.check(err)
	f.check(os.Remove(path))
	if _, err := f.Path(id); err == nil {
		t.Error("a missing file has a path")
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 2*megabyte, megabyte))
	running := f.add("/1.bin")[0]
	f.partly(running)
	f.check(f.Remove([]string{running}, false))
	if got := f.files(); len(got) != 0 || len(f.State().Downloads) != 0 {
		t.Errorf("left %v", got)
	}
	f.site.speed = 0
	ids := f.add("/2.bin", "/3.bin")
	f.is(ids[0], model.Finished)
	f.is(ids[1], model.Finished)
	f.check(f.Remove(ids[:1], false))
	f.check(f.Remove(ids[1:], true))
	if got := f.files(); !slices.Equal(got, []string{"2.bin"}) {
		t.Errorf("files: %v", got)
	}
}

func TestOwnLimitReplacesTheGlobalOne(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 20*megabyte, 0))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"speedLimit": json.RawMessage("1048576")}))
	f.check(f.Add([]model.NewDownload{
		{URL: f.site.URL + "/1.bin"}, {URL: f.site.URL + "/2.bin"}, {URL: f.site.URL + "/3.bin", SpeedLimit: new(int64(4 * megabyte))},
	}, ""))
	time.Sleep(3 * time.Second)
	list := f.State().Downloads
	shared, own := list[0].Received+list[1].Received, list[2].Received
	if shared < 2*megabyte || shared > 4*megabyte || own < 9*megabyte || own > 15*megabyte {
		t.Errorf("in 3 seconds: %d MB with 1 MB/s shared, %d MB with 4 MB/s", shared/megabyte, own/megabyte)
	}
}

func TestSortsIntoFolders(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 1000, 0))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"sortByKind": json.RawMessage("true")}))
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/1.bin", Name: "song.mp3"}, {URL: f.site.URL + "/2.bin"}}, ""))
	list := f.State().Downloads
	f.is(list[0].ID, model.Finished)
	f.is(list[1].ID, model.Finished)
	if got := f.files(); !slices.Equal(got, []string{"2.bin", "Music"}) {
		t.Errorf("files: %v", got)
	}
}

func TestRefusesOtherLinks(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 1, 0))
	for _, link := range []string{"file:///C:/Windows/win.ini", "ftp://a.com/b", "javascript:alert(1)", "http://", ""} {
		if f.Add([]model.NewDownload{{URL: link}}, "") == nil {
			t.Errorf("accepted %q", link)
		}
	}
}

func TestChangesAddUp(t *testing.T) {
	t.Parallel()
	s := serve(t, 2*megabyte, 4*megabyte)
	seen := map[string]model.Download{}
	last := int64(0)
	done := make(chan bool, 10)
	folder := t.TempDir()
	e, err := Open(filepath.Join(folder, "x.db"), folder, folder, Events{Changed: func(c Change) {
		if c.Number != last+1 {
			t.Errorf("change %d after %d", c.Number, last)
		}
		last = c.Number
		for _, d := range c.Downloads {
			seen[d.ID] = d
			if d.Status == model.Finished && d.Step == "" {
				done <- true
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Add([]model.NewDownload{{URL: s.URL + "/1.bin"}, {URL: s.URL + "/2.bin"}}, ""); err != nil {
		t.Fatal(err)
	}
	<-done
	<-done
	state := e.State()
	e.Close()
	for _, d := range state.Downloads {
		if a, b := fmt.Sprintf("%+v", d), fmt.Sprintf("%+v", seen[d.ID]); d.Status != seen[d.ID].Status || d.Received != seen[d.ID].Received {
			t.Errorf("state %s, changes %s", a, b)
		}
	}
}

// TestKill ends the whole process at random moments, as a crash would.
func TestKill(t *testing.T) {
	if folder := os.Getenv("COSMIC_TEST_CHILD"); folder != "" {
		saveEvery = 200 * time.Millisecond
		e, err := Open(filepath.Join(folder, "cosmic.db"), folder, filepath.Join(folder, "tools"), Events{Ended: func(model.Download) { os.Exit(0) }})
		if err != nil {
			t.Fatal(err)
		}
		list := e.State().Downloads
		if len(list) == 1 && list[0].Status == model.Finished {
			os.Exit(0) // it was killed right after the end
		}
		if len(list) == 0 {
			if err := e.Add([]model.NewDownload{{URL: os.Getenv("COSMIC_TEST_LINK")}}, ""); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Minute)
		return
	}
	t.Parallel()
	s := serve(t, 14*megabyte, megabyte)
	folder := t.TempDir()
	for round := 0; ; round++ {
		if round == 60 {
			t.Fatal("never finished")
		}
		child := exec.Command(os.Args[0], "-test.run=^TestKill$")
		child.Env = append(os.Environ(), "COSMIC_TEST_CHILD="+folder, "COSMIC_TEST_LINK="+s.URL+"/1.bin")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		// A busy computer starts the child slowly, so the time counts from its first request.
		ended := make(chan struct{})
		go func(before int32) {
			for s.requests.Load() == before {
				select {
				case <-ended:
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
			select {
			case <-ended:
			case <-time.After(time.Duration(300+rand.IntN(1200)) * time.Millisecond):
				child.Process.Kill()
			}
		}(s.requests.Load())
		err := child.Wait()
		close(ended)
		if err == nil {
			t.Logf("finished after %d kills", round)
			break
		}
	}
	got, err := os.ReadFile(filepath.Join(folder, "1.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, s.data("/1.bin")) {
		t.Error("wrong bytes")
	}
}

func TestRefusedConnectionIsExplained(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	link := server.URL + "/file.bin"
	server.Close()
	_, err := http.Get(link)
	if got := explain(err, link, 1).Message; got != "127.0.0.1 does not accept connections." {
		t.Errorf("got %q for %v", got, err)
	}
}
