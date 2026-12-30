package engine

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

type packed struct {
	*httptest.Server
	data   []byte
	tag    atomic.Value
	sent   atomic.Int64
	speed  int
	broken atomic.Bool
	mu     sync.Mutex
	// asked is true for each byte that somebody wanted.
	asked []bool
}

// ask notes a range. How much is sent says less, because a connection that is
// cut short has some on its way already. "bytes=0-" only asks what the file is.
func (p *packed) ask(header string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	from, to := 0, len(p.data)-1
	if n, _ := fmt.Sscanf(header, "bytes=%d-%d", &from, &to); header != "" && n < 2 {
		return
	}
	for at := from; at <= min(to, len(p.data)-1); at++ {
		p.asked[at] = true
	}
}

func (p *packed) wanted() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	count := 0
	for _, asked := range p.asked {
		if asked {
			count++
		}
	}
	return count
}

var inZip = []struct {
	name string
	data []byte
}{
	{"Trip/film.mp4", content(30, 6*megabyte).data}, {"Trip/one.jpg", content(31, 3*megabyte).data},
	{"Trip/two.jpg", content(32, 2*megabyte).data}, {"Trip/notes/read me.txt", bytes.Repeat([]byte("words "), 50_000)},
}

type counting struct {
	http.ResponseWriter
	sent *atomic.Int64
}

func (c counting) Write(data []byte) (int, error) {
	n, err := c.ResponseWriter.Write(data)
	c.sent.Add(int64(n))
	return n, err
}

func (c counting) Flush() { c.ResponseWriter.(http.Flusher).Flush() }

func servePacked(t *testing.T, speed int) *packed {
	t.Helper()
	var all bytes.Buffer
	w := zip.NewWriter(&all)
	for _, one := range inZip {
		to, err := w.Create(one.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = to.Write(one.data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	p := &packed{data: all.Bytes(), speed: speed, asked: make([]bool, all.Len())}
	p.tag.Store(`"1"`)
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := p.data
		if p.broken.Load() {
			data = bytes.Clone(data)
			for at := 100; at < len(data)-2000; at += 1000 {
				data[at] ^= 0xff
			}
		}
		p.ask(r.Header.Get("Range"))
		w = counting{w, &p.sent}
		if p.speed > 0 {
			w = slowly{w, p.speed}
		}
		w.Header().Set("ETag", p.tag.Load().(string))
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(p.Close)
	return p
}

func (f *fixture) inside(link string, skip ...int) model.Download {
	f.t.Helper()
	files, err := f.LookInside(context.Background(), link)
	f.check(err)
	if len(files) != len(inZip) {
		f.t.Fatalf("got %+v", files)
	}
	err = f.Add([]model.NewDownload{{URL: link, Name: "Trip.zip", Skip: skip, Inside: true}}, "")
	f.check(err)
	state := f.State()
	return state.Downloads[len(state.Downloads)-1]
}

func (f *fixture) has(path string, at int) {
	f.t.Helper()
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, inZip[at].data) {
		f.t.Errorf("%s is wrong: %v", path, err)
	}
}

func TestSomeFilesOfAZip(t *testing.T) {
	p := servePacked(t, 0)
	f := setup(t, serve(t, 1, 0))
	d := f.inside(p.URL+"/Trip.zip", 0)
	f.is(d.ID, model.Finished)
	d = f.get(d.ID)
	folder := filepath.Join(f.folder, "Trip")
	f.has(filepath.Join(folder, "one.jpg"), 1)
	f.has(filepath.Join(folder, "two.jpg"), 2)
	f.has(filepath.Join(folder, "notes", "read me.txt"), 3)
	if d.Path != folder || d.Kind != "image" || *d.Size != 5*megabyte+300_000 || d.Inside.Files != 3 || d.Inside.All != 4 {
		t.Errorf("got %+v %+v", d, d.Inside)
	}
	if wanted := p.wanted(); wanted > 6*megabyte {
		t.Errorf("asked for %d bytes", wanted)
	}
	if left := f.files(); len(left) != 1 {
		t.Errorf("left over: %v", left)
	}
	// One file comes without a folder, under its own name.
	one := f.inside(p.URL+"/Trip.zip", 0, 1, 3)
	f.is(one.ID, model.Finished)
	f.has(filepath.Join(f.folder, "two.jpg"), 2)

	f.check(f.Edit([]string{d.ID}, Changes{Name: new("Holiday")}))
	f.has(filepath.Join(f.folder, "Holiday", "one.jpg"), 1)
	f.Close()
	f.open()
	f.check(f.Remove([]string{d.ID, one.ID}, true))
	if left := f.files(); len(left) != 0 {
		t.Errorf("left over: %v", left)
	}
}

func TestZipGoesOnAfterAPauseAndARestart(t *testing.T) {
	p := servePacked(t, 2*megabyte)
	f := setup(t, serve(t, 1, 0))
	d := f.inside(p.URL+"/Trip.zip", 1)
	for range 2 {
		f.partly(d.ID)
		f.check(f.Pause([]string{d.ID}))
		f.until("stop", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) == 0 })
		before := f.get(d.ID).Received
		f.Close()
		f.open()
		if after := f.get(d.ID); after.Received < before || after.Inside == nil || len(after.Inside.Plan.Pick) != 3 || after.ETag != `"1"` {
			t.Fatalf("got %+v, before %d", after, before)
		}
		f.check(f.Resume([]string{d.ID}))
		f.until("more", func() bool { return f.get(d.ID).Received > before+300_000 || f.get(d.ID).Status == model.Finished })
	}
	f.is(d.ID, model.Finished)
	f.has(filepath.Join(f.folder, "Trip", "film.mp4"), 0)
	f.has(filepath.Join(f.folder, "Trip", "two.jpg"), 2)
	if sent := p.sent.Load(); sent > 11*megabyte {
		t.Errorf("the server sent %d bytes", sent)
	}
}

func TestZipProblems(t *testing.T) {
	p := servePacked(t, 0)
	f := setup(t, serve(t, 1, 0))
	link := p.URL + "/Trip.zip"
	if err := f.Add([]model.NewDownload{{URL: link, Skip: []int{1}, Inside: true}}, ""); err == nil {
		t.Error("added without a look")
	}
	if _, err := f.LookInside(context.Background(), f.site.URL+"/1.bin"); err == nil {
		t.Error("one byte is no ZIP file")
	}
	p.broken.Store(true)
	d := f.inside(link, 1)
	f.is(d.ID, model.Failed)
	if d = f.get(d.ID); d.Received != 0 || len(f.files()) != 0 {
		t.Errorf("got %+v, files %v", d.Failure, f.files())
	}
	p.broken.Store(false)
	f.check(f.Resume([]string{d.ID}))
	f.is(d.ID, model.Finished)
}

func TestAnotherZipIsNotMixedIn(t *testing.T) {
	p := servePacked(t, 2*megabyte)
	f := setup(t, serve(t, 1, 0))
	d := f.inside(p.URL+"/Trip.zip", 1)
	f.partly(d.ID)
	f.check(f.Pause([]string{d.ID}))
	p.tag.Store(`"2"`)
	f.check(f.Resume([]string{d.ID}))
	f.is(d.ID, model.Failed)
	if failure := f.get(d.ID).Failure; failure == nil || failure.Advice != "Remove this download, then look inside the new one." {
		t.Errorf("got %+v", failure)
	}
	f.check(f.Remove([]string{d.ID}, false))
	if left := f.files(); len(left) != 0 {
		t.Errorf("left over: %v", left)
	}
}

// Each of them has the same files, see internal/archive/testdata/make.ps1.
func TestSomeFilesOfOtherArchives(t *testing.T) {
	f := setup(t, serve(t, 1, 0))
	for _, test := range []struct{ sample, ending, format string }{
		{"blocks.7z", ".7z", "7z"}, {"windows.iso.gz", ".iso", "iso"}, {"udf250.iso.gz", ".ISO", "iso"}, {"old_best.rar", ".rar", "rar"},
	} {
		data, err := os.ReadFile(filepath.Join("..", "archive", "testdata", test.sample))
		f.check(err)
		if filepath.Ext(test.sample) == ".gz" {
			from, err := gzip.NewReader(bytes.NewReader(data))
			f.check(err)
			data, err = io.ReadAll(from)
			f.check(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("ETag", `"1"`)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		}))
		t.Cleanup(server.Close)
		name := "Trip " + test.sample
		link := server.URL + "/files" + test.ending
		files, err := f.LookInside(context.Background(), link)
		f.check(err)
		first, skip := "", []int{}
		for _, one := range files {
			if one.Size > 4000 && first == "" {
				first = one.Path
			} else if one.Path != "empty.txt" && one.Path != "testdir/test.txt" {
				skip = append(skip, one.Index)
			}
		}
		f.check(f.Add([]model.NewDownload{{URL: link, Name: name + test.ending, Skip: skip, Inside: true}}, ""))
		state := f.State()
		d := state.Downloads[len(state.Downloads)-1]
		f.is(d.ID, model.Finished)
		d = f.get(d.ID)
		if d.Inside.Format != test.format || d.Inside.Files != 2 || d.Inside.All != len(files) || filepath.Base(d.Path) != name {
			t.Errorf("%s: got %+v %+v", test.sample, d, d.Inside)
		}
		if about, err := os.Stat(filepath.Join(d.Path, filepath.FromSlash(first))); err != nil || about.Size() < 4000 {
			t.Errorf("%s: %s is wrong: %v", test.sample, first, err)
		}
		// All that is kept about it comes back after a restart.
		f.Close()
		f.open()
		if after := f.get(d.ID); after.Inside == nil || after.Inside.Format != test.format || len(after.Inside.Plan.Places) != len(d.Inside.Plan.Places) {
			t.Errorf("%s: got %+v after a restart", test.sample, after.Inside)
		}
	}
	if _, err := f.LookInside(context.Background(), f.site.URL+"/1.rar"); err == nil {
		t.Error("one byte is no RAR file")
	}
}
