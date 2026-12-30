package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fake"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

func TestMain(m *testing.M) {
	fake.Main()
	prepareTorrents = func(c *torrent.Client) { c.Local = true }
	// Tests must not wake the antivirus of this computer.
	inspect = func(context.Context, string, string) model.Security { return model.Security{Rating: model.Good} }
	leastScan = 0
	os.Exit(m.Run())
}

const (
	pictureSize = 3 * megabyte
	soundSize   = megabyte / 2
)

// channel is a video site. Every page has a film with the picture and the sound
// apart, in two qualities.
type channel struct {
	*httptest.Server
	speed int
	reads atomic.Int32
}

func newChannel(t *testing.T, speed int) *channel {
	c := &channel{speed: speed}
	c.Server = httptest.NewServer(c)
	t.Cleanup(c.Close)
	return c
}

func (c *channel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.Trim(r.URL.Path, "/")
	switch name {
	case "watch":
		c.reads.Add(1)
		format := func(id string, height int, video, audio string) map[string]any {
			return map[string]any{"format_id": id, "url": c.URL + "/" + id, "protocol": "https", "ext": "mp4", "height": height, "vcodec": video, "acodec": audio}
		}
		json.NewEncoder(w).Encode(map[string]any{"title": "A film", "formats": []any{
			format("3", 0, "none", "mp4a"), format("2", 480, "avc1", "none"), format("1", 1080, "avc1", "none"),
		}})
	case "private":
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "ERROR: [site] x: Private video")
	default:
		data := content(name[0]-'0', size1(name)).data
		w.Header().Set("ETag", content(name[0]-'0', size1(name)).tag)
		if c.speed > 0 {
			w = slowly{w, c.speed}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
}

func size1(name string) int {
	if name == "3" {
		return soundSize
	}
	return pictureSize
}

func setupVideos(t *testing.T, c *channel) *fixture {
	t.Helper()
	f := &fixture{t: t, folder: filepath.Join(t.TempDir(), "in")}
	f.reopen()
	f.site = &site{Server: c.Server}
	t.Cleanup(func() { f.Close() })
	return f
}

func (f *fixture) reopen() {
	f.t.Helper()
	f.ended = make(chan model.Download, 100)
	folder := f.t.TempDir()
	e, err := open(f.database(), f.folder, Events{Ended: func(d model.Download) { f.ended <- d }}, func(*fetch.Client, func()) *tools.Tools {
		return fake.Tools(folder)
	})
	f.check(err)
	f.Engine = e
}

func (f *fixture) addVideo(name, quality string) string {
	f.t.Helper()
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/watch", Name: name, Quality: quality}}, ""))
	list := f.State().Downloads
	return list[len(list)-1].ID
}

func (f *fixture) film(id string, streams ...byte) {
	f.t.Helper()
	f.until("the check ended", func() bool { return f.get(id).Step == "" })
	d := f.get(id)
	want := []byte{}
	for _, seed := range streams {
		want = append(want, content(seed, size1(string('0'+rune(seed)))).data...)
	}
	got, err := os.ReadFile(d.Path)
	f.check(err)
	if !bytes.Equal(got, want) {
		f.t.Errorf("%s has wrong bytes", d.Name)
	}
	if d.Size == nil || *d.Size != int64(len(want)) || d.Received != *d.Size || d.Step != "" || len(d.Parts) != 0 {
		f.t.Errorf("finished as %+v", d)
	}
}

func TestVideo(t *testing.T) {
	t.Parallel()
	f := setupVideos(t, newChannel(t, 0))
	f.check(f.UpdateSettings(map[string]json.RawMessage{"sortByKind": json.RawMessage("true")}))
	film, small, sound := f.addVideo("", "best"), f.addVideo("Own name 1.5", "720"), f.addVideo("", "audio")
	for _, id := range []string{film, small, sound} {
		f.is(id, model.Finished)
	}
	f.film(film, 1, 3)
	f.film(small, 2, 3)
	f.film(sound, 3)
	for id, want := range map[string]string{film: "Video/A film.mp4", small: "Video/Own name 1.5.mp4", sound: "Music/A film.m4a"} {
		if got := f.get(id).Path; got != filepath.Join(f.folder, want) {
			t.Errorf("at %s, not %s", got, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(f.folder, "*", "*.cosmic")); len(left) > 0 {
		t.Errorf("left %v", left)
	}
	// It is written right after the window knows.
	var h model.History
	for range 100 {
		var err error
		h, err = f.History(1)
		f.check(err)
		if len(h.Files) == 3 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("history: %+v", h.Files)
}

func TestVideoPauseAndRestart(t *testing.T) {
	t.Parallel()
	f := setupVideos(t, newChannel(t, 2*megabyte))
	id := f.addVideo("", "1080")
	f.partly(id)
	f.check(f.Pause([]string{id}))
	f.until("the job ended", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.jobs) == 0 })
	before := f.get(id)
	if before.Received == 0 || before.Step != "" || !before.Resumable || before.Quality != "1080" {
		t.Fatalf("paused: %+v", before)
	}
	f.check(f.Close())
	f.reopen()
	if after := f.get(id); after.Received != before.Received || after.Quality != "1080" {
		t.Errorf("after a restart: %+v", after)
	}
	f.check(f.Resume([]string{id}))
	f.until("it goes on", func() bool { d := f.get(id); return d.Received > before.Received })
	f.check(f.Close()) // running
	f.reopen()
	f.is(id, model.Finished)
	f.film(id, 1, 3)
	if got := f.files(); !slices.Equal(got, []string{"A film.mp4"}) {
		t.Errorf("files: %v", got)
	}
}

func TestVideoChangesQualityAndGoes(t *testing.T) {
	t.Parallel()
	f := setupVideos(t, newChannel(t, megabyte))
	id := f.addVideo("", "1080")
	f.partly(id)
	quality := "480"
	f.check(f.Edit([]string{id}, Changes{Quality: &quality}))
	f.partly(id)
	quality = "audio"
	f.check(f.Edit([]string{id}, Changes{Quality: &quality}))
	f.is(id, model.Finished)
	f.film(id, 3)
	if d := f.get(id); d.Name != "A film.m4a" || d.Kind != model.Audio {
		t.Errorf("%+v", d)
	}
	other := f.addVideo("", "best")
	f.partly(other)
	f.check(f.Remove([]string{other}, false))
	f.until("nothing else is left", func() bool { return slices.Equal(f.files(), []string{"A film.m4a"}) })
}

func TestVideoFailures(t *testing.T) {
	t.Parallel()
	f := setupVideos(t, newChannel(t, 0))
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/private", Quality: "best"}}, ""))
	id := f.State().Downloads[0].ID
	f.is(id, model.Failed)
	if d := f.get(id); !strings.Contains(d.Failure.Message, "private") || d.Step != "" {
		t.Errorf("%+v", d.Failure)
	}
	f.check(f.Remove([]string{id}, false))
	if got := f.files(); len(got) != 0 {
		t.Errorf("files: %v", got)
	}
}

// Without the tools, a link to a known site asks for them and fails clearly.
func TestVideoWithoutTools(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 1, 0))
	link := "https://www.youtube.com/watch?v=jNQXAC9IVRw"
	info, err := f.Inspect(t.Context(), link)
	if err != nil || !info.Video || !info.NeedsTools {
		t.Errorf("%+v, %v", info, err)
	}
	f.check(f.Add([]model.NewDownload{{URL: link}}, ""))
	d := f.State().Downloads[0]
	if d.Quality != "1080" || d.Name != "watch.mp4" {
		t.Errorf("added %+v", d)
	}
	f.is(d.ID, model.Failed)
	if d := f.get(d.ID); !strings.Contains(d.Failure.Message, "video tools") {
		t.Errorf("%+v", d.Failure)
	}
	if s := f.State().Tools; s.Ready || s.Size == 0 {
		t.Errorf("%+v", s)
	}
}
