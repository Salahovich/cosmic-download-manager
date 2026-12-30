package browser

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/extension"
	"github.com/Salahovich/cosmic-download-manager/internal/door"
)

// bridge returns one in a folder with a short path, because that of a socket cannot be long.
func bridge(t *testing.T) *Bridge {
	folder, err := os.MkdirTemp("", "cos")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	b := New(folder, "com.salahovich.cosmic.unittest")
	b.start = func() error { return errors.New("it was started") }
	return b
}

func ask(t *testing.T, b *Bridge, request Request) Reply {
	t.Helper()
	var in, out bytes.Buffer
	if err := door.Write(&in, request); err != nil {
		t.Fatal(err)
	}
	if err := b.Pass(&in, &out); err != nil {
		t.Fatal(err)
	}
	if length := binary.LittleEndian.Uint32(out.Bytes()); int(length) != out.Len()-4 {
		t.Errorf("the answer says it has %d bytes, but it has %d", length, out.Len()-4)
	}
	var reply Reply
	if err := door.Read(&out, mostAnswered, &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func listen(t *testing.T, b *Bridge, answer func(Request) Reply) io.Closer {
	t.Helper()
	closer, err := b.Listen(answer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closer.Close() })
	return closer
}

func TestPassesQuestionsOn(t *testing.T) {
	b := bridge(t)
	listen(t, b, func(request Request) Reply {
		return Reply{OK: true, Taken: request.Links[0].URL == "https://a.com/ü.zip" && request.Links[0].Access.Cookies[0].Value == "1"}
	})
	var request Request
	text := `{"type":"offer","browser":"edge","links":[{"url":"https://a.com/ü.zip","access":{"cookies":[{"name":"a","value":"1"}]}}]}`
	if err := json.Unmarshal([]byte(text), &request); err != nil {
		t.Fatal(err)
	}
	if reply := ask(t, b, request); !reply.OK || !reply.Taken || !reply.Running {
		t.Errorf("got %+v", reply)
	}
	if reply := ask(t, b, Request{Type: Add, Links: make([]Link, mostLinks+1)}); reply.OK {
		t.Error("too many links were taken")
	}
}

func TestStartsCosmicOnlyWhenNeeded(t *testing.T) {
	b := bridge(t)
	if reply := ask(t, b, Request{Type: Status}); !reply.OK || reply.Running {
		t.Errorf("got %+v", reply)
	}
	if reply := ask(t, b, Request{Type: Show}); reply.OK || reply.Reason == "" {
		t.Errorf("got %+v", reply)
	}
	starts := 0
	b.start = func() error {
		starts++
		time.AfterFunc(300*time.Millisecond, func() { listen(t, b, func(Request) Reply { return Reply{OK: true} }) })
		return nil
	}
	if reply := ask(t, b, Request{Type: Show}); !reply.OK || starts != 1 {
		t.Errorf("got %+v after %d starts", reply, starts)
	}
}

func TestListensAgainAfterACrash(t *testing.T) {
	b := bridge(t)
	if err := os.WriteFile(b.socket(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	listen(t, b, func(Request) Reply { return Reply{OK: true} })
	if reply := ask(t, b, Request{Type: Status}); !reply.Running {
		t.Errorf("got %+v", reply)
	}
}

func TestRefusesLongMessages(t *testing.T) {
	in := bytes.NewReader(binary.LittleEndian.AppendUint32(nil, 1<<31))
	if err := bridge(t).Pass(in, io.Discard); err == nil {
		t.Error("it was read")
	}
}

func TestKnowsBrowsersByTheirArguments(t *testing.T) {
	for _, args := range [][]string{{"chrome-extension://abc/", "--parent-window=0"}, {`C:\x\firefox.json`, extension.FirefoxID}} {
		if !StartedByBrowser(args) {
			t.Error("not known:", args)
		}
	}
	for _, args := range [][]string{nil, {"--hidden"}, {"https://a.com"}} {
		if StartedByBrowser(args) {
			t.Error("taken for a browser:", args)
		}
	}
}

func TestSetsUpAndDisconnects(t *testing.T) {
	b := bridge(t)
	if err := b.SetUp("netscape"); err == nil {
		t.Error("an unknown browser was set up")
	}
	for _, id := range []string{"chromium", "firefox"} {
		if err := b.SetUp(id); err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { _ = b.Disconnect(id) })
		state := func() Browser {
			for _, found := range b.Browsers() {
				if found.ID == id {
					return found
				}
			}
			return Browser{}
		}
		if got := state(); !got.SetUp || got.Seen != 0 {
			t.Errorf("got %+v", got)
		}
		ask(t, b, Request{Type: Hello, Browser: id})
		if time.Since(time.UnixMilli(state().Seen)) > time.Minute {
			t.Error("it was not seen")
		}
		text, err := os.ReadFile(filepath.Join(b.folder, id, "background.js"))
		if err != nil || !strings.Contains(string(text), "'"+b.host+"'") {
			t.Error("the extension asks for another program:", err)
		}
		if err := b.Disconnect(id); err != nil || state().SetUp {
			t.Error("it is still set up:", err)
		}
	}
	text, err := os.ReadFile(b.manifest(chromium))
	for _, id := range []string{extension.ChromiumID, extension.EdgeID} {
		if err != nil || !strings.Contains(string(text), `"chrome-extension://`+id+`/"`) {
			t.Error(id, "may not start Cosmic:", err)
		}
	}
	if _, err := os.Stat(filepath.Join(b.folder, "chromium", "rules.test.js")); err == nil {
		t.Error("the tests were installed too")
	}
}

func TestTellsBrowsersApart(t *testing.T) {
	for path, want := range map[string]string{
		`C:\Program Files\Google\Chrome\Application\chrome.exe`:              "chrome",
		`C:\Users\a\AppData\Local\Chromium\Application\chrome.exe`:           "chromium",
		`C:\Users\a\AppData\Local\Programs\Opera\opera.exe`:                  "opera",
		`C:\Users\a\AppData\Local\Programs\Opera GX\opera.exe`:               "operagx",
		`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`: "brave",
		`C:\Program Files\Zen Browser\zen.exe`:                               "zen",
		`C:\Windows\System32\cmd.exe`:                                        "",
	} {
		got := ""
		for _, k := range browsers {
			if k.is(path) {
				got += k.id
			}
		}
		if got != want {
			t.Errorf("%s is %q", path, got)
		}
	}
}

func TestBrowsersCanShareAPlace(t *testing.T) {
	b := bridge(t)
	k, _ := find("librewolf")
	setUp := func(id string) bool {
		k, _ := find(id)
		return b.isSetUp(k)
	}
	for _, id := range []string{"librewolf", "zen"} {
		if err := b.SetUp(id); err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { _ = b.Disconnect(id) })
	}
	if !setUp("librewolf") || !setUp("zen") || setUp("firefox") {
		t.Error("the wrong ones are set up")
	}
	if err := b.Disconnect("librewolf"); err != nil || setUp("librewolf") || !setUp("zen") {
		t.Error("one took the other with it:", err)
	}
	if err := b.Disconnect("zen"); err != nil || registered(k.registry, b.host) != "" {
		t.Error("the place is still in use:", err)
	}
}

func TestKeepsBrowsersOfOlderVersions(t *testing.T) {
	b := bridge(t)
	k, _ := find("chromium")
	if err := register(k.registry, b.host, b.manifest(k.family)); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = unregister(k.registry, b.host) })
	if err := note(b.seen(k.id)); err != nil {
		t.Fatal(err)
	}
	if err := b.Refresh(); err != nil || !b.isSetUp(k) {
		t.Error("it is not connected anymore:", err)
	}
}
