package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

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
