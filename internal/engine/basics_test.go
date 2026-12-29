package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// unplug lets the engine believe that there is no internet, for all hosts.
func (f *fixture) unplug() *atomic.Bool {
	offline := &atomic.Bool{}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.outage.known = offline.Load
	f.outage.local = func(string) bool { return false }
	return offline
}

func (f *fixture) set(settings string) {
	f.t.Helper()
	changes := map[string]json.RawMessage{}
	f.check(json.Unmarshal([]byte(settings), &changes))
	f.check(f.UpdateSettings(changes))
}

func TestWaitsForTheInternet(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 12*megabyte, 3*megabyte))
	offline := f.unplug()
	id := f.add("/1.bin")[0]
	f.partly(id)
	if !f.awake.Load() {
		t.Error("the computer may sleep during a download")
	}
	offline.Store(true)
	f.site.CloseClientConnections()
	f.site.Listener.Close()
	f.until("it waits", func() bool { return f.get(id).Step == model.Offline })
	if d := f.get(id); d.Status != model.Queued || d.Received == 0 || d.Failure != nil || d.Speed != 0 {
		t.Errorf("without the internet: %+v", d)
	}
	next := f.add("/2.bin")[0]
	f.until("the next one waits", func() bool { return f.get(next).Step == model.Offline })
	if !f.awake.Load() {
		t.Error("the computer may sleep before the internet is back")
	}

	// The same site at another address, because the old one is taken.
	again := serve(t, 12*megabyte, 0)
	for _, d := range f.State().Downloads {
		link := strings.Replace(d.URL, f.site.URL, again.URL, 1)
		f.check(f.Edit([]string{d.ID}, Changes{URL: &link}))
	}
	f.site = again
	kept := f.get(id).Received
	time.Sleep(100 * time.Millisecond)
	if again.requests.Load() != 0 {
		t.Error("it tried without the internet")
	}
	offline.Store(false)
	for _, id := range []string{id, next} {
		f.is(id, model.Finished)
		f.right(id)
	}
	if f.get(id).Step != "" || kept == 0 {
		t.Errorf("afterwards: %+v", f.get(id))
	}
	f.until("the computer may sleep", func() bool { return !f.awake.Load() })
}

func TestFailsWhenOnlyTheServerIsAway(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	f.unplug()
	f.set(`{"tries": 1}`)
	f.site.Close()
	id := f.add("/1.bin")[0]
	f.is(id, model.Failed)
}

func TestMayAlwaysSleep(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 4*megabyte, 4*megabyte))
	f.set(`{"keepAwake": false}`)
	id := f.add("/1.bin")[0]
	f.partly(id)
	time.Sleep(2 * reportEvery)
	if f.awake.Load() {
		t.Error("the computer was kept awake")
	}
}

func TestWhenDone(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, 2*megabyte, 4*megabyte))
	if f.SetWhenDone(model.ShutDownWhenDone) == nil {
		t.Error("it would shut down at once")
	}
	first := f.add("/1.bin")[0]
	if f.SetWhenDone("explode") == nil {
		t.Error("it took an unknown action")
	}
	f.check(f.SetWhenDone(model.ShutDownWhenDone))
	f.is(first, model.Finished)
	f.until("the last minute began", func() bool { return f.State().WhenDone.At != nil })

	// Something new to download takes it back for now.
	second := f.add("/2.bin")[0]
	f.until("the last minute ended", func() bool { return f.State().WhenDone.At == nil })
	if f.State().WhenDone.Action != model.ShutDownWhenDone {
		t.Error("it was forgotten")
	}
	f.is(second, model.Finished)
	f.until("the last minute began again", func() bool { return f.State().WhenDone.At != nil })
	f.DoNow()
	if action := <-f.done; action != model.ShutDownWhenDone {
		t.Errorf("got %q", action)
	}
	if left := f.State().WhenDone; left.Action != "" || left.At != nil {
		t.Errorf("it would happen again: %+v", left)
	}

	third := f.add("/3.bin")[0]
	f.check(f.SetWhenDone(model.SleepWhenDone))
	f.is(third, model.Finished)
	f.until("the last minute began", func() bool { return f.State().WhenDone.At != nil })
	f.check(f.SetWhenDone(""))
	f.DoNow()
	select {
	case action := <-f.done:
		t.Errorf("it still did %q", action)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestChecksum(t *testing.T) {
	t.Parallel()
	f := setup(t, serve(t, megabyte, 0))
	sum := func(path string) string {
		all := sha256.Sum256(f.site.data(path))
		return hex.EncodeToString(all[:])
	}
	good, bad := "SHA256: "+strings.ToUpper(sum("/1.bin"))+"  one.iso", sum("/3.bin")
	f.check(f.Add([]model.NewDownload{{URL: f.site.URL + "/1.bin", Checksum: good}, {URL: f.site.URL + "/2.bin", Checksum: bad}}, ""))
	if f.Add([]model.NewDownload{{URL: f.site.URL + "/3.bin", Checksum: "abc"}}, "") == nil {
		t.Error("it took something else as a checksum")
	}
	for range 2 {
		d := <-f.ended
		want := map[string]string{"1.bin": model.Matches, "2.bin": model.Differs}[d.Name]
		if d.Status != model.Finished || d.Verdict != want || d.Step != "" {
			t.Errorf("%s: %+v", d.Name, d)
		}
	}
	id := f.State().Downloads[1].ID
	result, err := f.Checksum(context.Background(), id, "")
	if err != nil || result.Name != "SHA-256" || result.Value != sum("/2.bin") || result.Verdict != "" {
		t.Errorf("got %+v, %v", result, err)
	}
	if result, err = f.Checksum(context.Background(), id, result.Value); err != nil || result.Verdict != model.Matches || f.get(id).Verdict != model.Matches {
		t.Errorf("got %+v, %v", result, err)
	}
	f.check(f.Close())
	f.open()
	if d := f.get(id); d.Verdict != model.Matches || d.Checksum != sum("/2.bin") {
		t.Errorf("after a restart: %+v", d)
	}
}

func TestProxy(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := basicOf(r); user != "me" || password != "secret" {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		asked.Add(1)
		// The website only exists behind the proxy.
		w.Write([]byte("from " + r.URL.String()))
	}))
	t.Cleanup(proxy.Close)
	f := setup(t, serve(t, megabyte, 0))
	f.set(`{"tries": 1, "proxy": "own", "proxyUser": "me", "proxyAddress": "` + strings.TrimPrefix(proxy.URL, "http://") + `"}`)
	add := func() string {
		f.check(f.Add([]model.NewDownload{{URL: "http://files.example.test/a.txt"}}, ""))
		all := f.State().Downloads
		return all[len(all)-1].ID
	}
	id := add()
	f.is(id, model.Failed)
	if said := f.get(id).Failure.Message; !strings.Contains(said, "proxy") {
		t.Errorf("it said %q", said)
	}
	f.set(`{"proxyPassword": "secret"}`)
	f.check(f.Resume([]string{id}))
	f.is(id, model.Finished)
	if text, _ := os.ReadFile(f.get(id).Path); string(text) != "from http://files.example.test/a.txt" || asked.Load() == 0 {
		t.Errorf("got %q", text)
	}
	if f.UpdateSettings(map[string]json.RawMessage{"proxyAddress": json.RawMessage(`"ftp://x"`)}) == nil {
		t.Error("it took a bad address")
	}

	f.check(f.Close())
	raw, err := os.ReadFile(f.database())
	f.check(err)
	log, _ := os.ReadFile(f.database() + "-wal")
	if strings.Contains(string(raw)+string(log), `"secret"`) {
		t.Error("the password can be read in the database")
	}
	f.open()
	if f.Settings().ProxyPassword != "secret" {
		t.Error("the password was lost")
	}
}

func basicOf(r *http.Request) (user, password string, ok bool) {
	r.Header.Set("Authorization", r.Header.Get("Proxy-Authorization"))
	return r.BasicAuth()
}
