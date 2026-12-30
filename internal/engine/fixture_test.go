package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
