package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/agent"
	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// office is a Cosmic without windows, and an agent that wants something.
type office struct {
	*agents
	t      *testing.T
	site   string
	folder string
	// asked are the links that the person sees, back are the questions that were taken back.
	asked   []BrowserLink
	back    []string
	started int
}

func openOffice(t *testing.T) *office {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<a href="/a.txt">a</a>`))
		case "/a.txt", "/b.txt":
			http.ServeContent(w, r, r.URL.Path, time.Unix(1, 0), strings.NewReader("hello "+r.URL.Path))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(site.Close)
	folder := t.TempDir()
	e, err := engine.Open(filepath.Join(folder, "cosmic.db"), filepath.Join(folder, "Downloads"), filepath.Join(folder, "tools"), engine.Events{
		Changed: func(engine.Change) {}, Ended: func(model.Download) {}, Busy: func(bool) {}, Done: func(string) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	o := &office{t: t, site: site.URL, folder: folder}
	o.agents = &agents{
		engine: e, changed: func() {}, open: func(string) {},
		ask:      func(links []BrowserLink) { o.asked = append(o.asked, links...) },
		takeBack: func(id string) { o.back = append(o.back, id) },
		started:  func(_ string, entries []model.NewDownload) { o.started += len(entries) },
	}
	o.set("securityCheck", false)
	return o
}

func (o *office) set(name string, value any) {
	o.t.Helper()
	text, _ := json.Marshal(value)
	if err := o.engine.UpdateSettings(map[string]json.RawMessage{name: text}); err != nil {
		o.t.Fatal(err)
	}
}

// want asks for files of the site.
func (o *office) want(paths ...string) []agent.Item {
	o.t.Helper()
	r := agent.Request{Do: agent.Download, Agent: "Robot"}
	for _, path := range paths {
		r.Wanted = append(r.Wanted, agent.Wanted{URL: o.site + path})
	}
	reply := o.answer(o.t.Context(), r)
	if reply.Problem != "" || len(reply.Items) != len(paths) {
		o.t.Fatalf("got %+v", reply)
	}
	return reply.Items
}

func (o *office) status(id string) agent.Item {
	o.t.Helper()
	reply := o.answer(o.t.Context(), agent.Request{Do: agent.Status, IDs: []string{id}})
	if len(reply.Items) != 1 {
		o.t.Fatalf("got %+v", reply)
	}
	return reply.Items[0]
}

func (o *office) until(id string, state agent.State) agent.Item {
	o.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if item := o.status(id); item.State == state {
			return item
		}
	}
	o.t.Fatalf("it is %+v and never %s", o.status(id), state)
	return agent.Item{}
}

// agree is what the window does when the person presses Download.
func (o *office) agree(link BrowserLink) {
	o.t.Helper()
	entries := []model.NewDownload{{URL: link.URL, Name: link.Name, Question: link.Asked.Question}}
	o.questions.sign(entries)
	ids, err := o.engine.AddAll(entries, "")
	if err != nil {
		o.t.Fatal(err)
	}
	o.questions.answered(entries, ids)
}

func TestAsksThePersonFirst(t *testing.T) {
	o := openOffice(t)
	items := o.want("/a.txt", "/b.txt", "/none", "/page")
	if items[0].State != agent.Asking || items[1].State != agent.Asking || items[2].State != agent.Refused || items[3].State != agent.Refused {
		t.Fatalf("got %+v", items)
	}
	if !strings.Contains(items[3].Problem, "find_files") || items[2].Problem == "" {
		t.Errorf("got %+v", items[2:])
	}
	if len(o.asked) != 2 || o.asked[0].Asked.Agent != "Robot" || o.asked[0].Info == nil || len(o.engine.State().Downloads) != 0 {
		t.Fatalf("asked %+v", o.asked)
	}
	if again := o.want("/a.txt"); again[0].ID != items[0].ID || len(o.asked) != 2 {
		t.Error("the person is asked twice")
	}
	o.agree(o.asked[0])
	done := o.until(items[0].ID, agent.Finished)
	if text, err := os.ReadFile(done.Path); err != nil || string(text) != "hello /a.txt" || done.Question != items[0].ID || done.ID == items[0].ID {
		t.Errorf("got %+v, %v", done, err)
	}
	if got := o.until(done.ID, agent.Finished); got.Path != done.Path {
		t.Errorf("got %+v", got)
	}
	if d, _ := o.engine.Download(done.ID); d.Agent != "Robot" {
		t.Errorf("nobody knows who wanted it: %+v", d)
	}
	o.questions.end(items[1].ID, agent.Declined)
	o.questions.end(items[0].ID, agent.Declined)
	if o.status(items[1].ID).State != agent.Declined || o.status(items[0].ID).State != agent.Finished {
		t.Error("the answers are mixed up")
	}
	if lately := o.lately(); lately[0].Text != "Asked for 1 download" || lately[1].Text != "Asked for 2 downloads" {
		t.Errorf("got %+v", lately)
	}
}

func TestStartsAtOnceOnlyInTheDownloadsFolder(t *testing.T) {
	o := openOffice(t)
	o.set("agents", model.StartForAgents)
	items := o.want("/none", "/a.txt")
	if items[0].State != agent.Refused || items[1].State == agent.Asking || len(o.asked) != 0 || o.started != 1 {
		t.Fatalf("got %+v", items)
	}
	o.until(items[1].ID, agent.Finished)
	for folder, asked := range map[string]int{filepath.Join(o.folder, "Downloads", "data"): 0, filepath.Join(o.folder, "DownloadsToo"): 1, `C:\Windows`: 1} {
		o.asked = nil
		reply := o.answer(t.Context(), agent.Request{Do: agent.Download, Agent: "Robot", Folder: folder, Wanted: []agent.Wanted{{URL: o.site + "/b.txt"}}})
		if reply.Problem != "" || len(o.asked) != asked {
			t.Errorf("%s: %+v", folder, reply)
		}
		if asked == 1 {
			o.questions.end(reply.Items[0].ID, agent.Declined)
		}
	}
	for _, folder := range []string{`data`, `\\server\share`, `\\?\C:\x`, `C:data`, `/tmp`} {
		if reply := o.answer(t.Context(), agent.Request{Do: agent.Download, Folder: folder, Wanted: []agent.Wanted{{URL: o.site + "/a.txt"}}}); reply.Problem == "" {
			t.Errorf("%s was taken", folder)
		}
	}
	magnet := agent.Wanted{URL: "magnet:?xt=urn:btih:0123456789012345678901234567890123456789"}
	settings := o.engine.Settings()
	w := want{link: BrowserLink{URL: magnet.URL, Asked: &Asked{}}}
	if !w.needsPerson(settings) {
		t.Error("the person never heard how torrents work")
	}
}

func TestAgentsOnlySeeTheirDownloads(t *testing.T) {
	o := openOffice(t)
	own, err := o.engine.AddOne(model.NewDownload{URL: o.site + "/a.txt", StartAt: new(time.Now().Add(time.Hour).UnixMilli())})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{own}
	if o.status(own).State != agent.Unknown || len(o.answer(t.Context(), agent.Request{Do: agent.List}).Items) != 0 {
		t.Error("the download of the person can be seen")
	}
	for _, do := range []agent.Do{agent.Cancel, agent.Change} {
		o.answer(t.Context(), agent.Request{Do: do, IDs: ids, Change: agent.Pause})
	}
	if d, ok := o.engine.Download(own); !ok || d.Status != model.Queued {
		t.Errorf("it was changed: %+v", d)
	}
	if o.answer(t.Context(), agent.Request{Do: agent.Show, IDs: ids}).Problem == "" {
		t.Error("it was shown")
	}
	o.set("agentsSeeAll", true)
	if item := o.status(own); item.State != agent.Snoozed || item.StartAt == "" {
		t.Errorf("got %+v", item)
	}
	o.answer(t.Context(), agent.Request{Do: agent.Change, IDs: ids, Change: agent.Pause})
	if got := o.status(own).State; got != agent.Paused {
		t.Error("it is", got)
	}
	reply := o.answer(t.Context(), agent.Request{Do: agent.Cancel, IDs: ids})
	if _, ok := o.engine.Download(own); ok || reply.Items[0].State != agent.Withdrawn {
		t.Errorf("it is still there: %+v", reply)
	}
}

func TestCancelsButNeverDeletes(t *testing.T) {
	o := openOffice(t)
	o.set("agents", model.StartForAgents)
	id := o.want("/a.txt")[0].ID
	path := o.until(id, agent.Finished).Path
	reply := o.answer(t.Context(), agent.Request{Do: agent.Cancel, IDs: []string{id}})
	if _, err := os.Stat(path); err != nil || reply.Items[0].State != agent.Finished {
		t.Errorf("the file is gone: %+v", reply)
	}
	o.set("agents", model.AskForAgents)
	asked := o.want("/b.txt")[0].ID
	reply = o.answer(t.Context(), agent.Request{Do: agent.Cancel, IDs: []string{asked}})
	if reply.Items[0].State != agent.Withdrawn || !slices.Equal(o.back, []string{asked}) {
		t.Errorf("got %+v, took back %v", reply, o.back)
	}
}

func TestCanBeTurnedOff(t *testing.T) {
	o := openOffice(t)
	o.set("agents", model.AgentsOff)
	for _, do := range []agent.Do{agent.Inspect, agent.Find, agent.Download, agent.List, agent.Status, agent.Change, agent.Cancel, agent.Show} {
		if o.answer(t.Context(), agent.Request{Do: do, IDs: []string{"1"}, Link: o.site}).Problem == "" {
			t.Error(do, "still works")
		}
	}
	if len(o.lately()) != 0 {
		t.Errorf("got %+v", o.lately())
	}
}

func TestChoosesFilesByNumber(t *testing.T) {
	files := []model.TorrentFile{{Index: 0}, {Index: 1}, {Index: 5}}
	if skip, err := without(files, []int{5, 0}); err != nil || !slices.Equal(skip, []int{1}) {
		t.Error(skip, err)
	}
	if _, err := without(files, []int{2}); err == nil {
		t.Error("a file that is not there was found")
	}
	if _, err := without(nil, []int{0}); err == nil {
		t.Error("nothing is known yet")
	}
}
