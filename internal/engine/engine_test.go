package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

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
