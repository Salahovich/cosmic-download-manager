package tools

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
)

func TestMain(m *testing.M) {
	switch os.Getenv("COSMIC_TEST_PROGRAM") {
	case "parent":
		// Starts a child that would run for a long time, and tells its number.
		os.Setenv("COSMIC_TEST_PROGRAM", "child")
		child := exec.Command(os.Args[0])
		child.Start()
		os.WriteFile(os.Getenv("COSMIC_TEST_FILE"), fmt.Append(nil, child.Process.Pid), 0o644)
		time.Sleep(time.Minute)
	case "child":
		time.Sleep(time.Minute)
	case "fails":
		fmt.Println("text")
		fmt.Fprintln(os.Stderr, strings.Repeat("x", 100_000)+"the end")
		os.Exit(3)
	case "works":
		fmt.Print(strings.Repeat("y", 1_000_000))
	default:
		os.Exit(m.Run())
	}
}

func TestRun(t *testing.T) {
	t.Setenv("COSMIC_TEST_PROGRAM", "works")
	if out, err := Run(t.Context(), os.Args[0]); err != nil || len(out) != 1_000_000 {
		t.Errorf("%d bytes, %v", len(out), err)
	}
	t.Setenv("COSMIC_TEST_PROGRAM", "fails")
	var failed *RunError
	if _, err := Run(t.Context(), os.Args[0]); !errors.As(err, &failed) || !strings.HasSuffix(failed.Output, "the end") || len(failed.Output) > longestTail {
		t.Errorf("gave %.100v", err)
	}
}

func TestStopsEverythingItStarted(t *testing.T) {
	note := filepath.Join(t.TempDir(), "pid")
	t.Setenv("COSMIC_TEST_PROGRAM", "parent")
	t.Setenv("COSMIC_TEST_FILE", note)
	ctx, cancel := context.WithCancelCause(t.Context())
	stopped := errors.New("stopped")
	var pid int
	go func() {
		for pid == 0 {
			time.Sleep(10 * time.Millisecond)
			text, _ := os.ReadFile(note)
			fmt.Sscan(string(text), &pid)
		}
		cancel(stopped)
	}()
	started := time.Now()
	if _, err := Run(ctx, os.Args[0]); !errors.Is(err, stopped) {
		t.Errorf("gave %v", err)
	}
	if took := time.Since(started); took > 4*time.Second {
		t.Errorf("took %s", took)
	}
	for deadline := time.Now().Add(3 * time.Second); alive(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the child is still running")
		}
	}
}

// release is a server with one version of each tool.
type release struct {
	*httptest.Server
	mu    sync.Mutex
	files map[string][]byte
	gets  atomic.Int32
	check []string
}

func zipped(files map[string]string) []byte {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, text := range files {
		one, _ := w.Create(name)
		one.Write([]byte(text))
	}
	w.Close()
	return out.Bytes()
}

func (r *release) publish(name string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[name+".zip"] = data
	r.files[name+".sums"] = fmt.Appendf(nil, "%x *other.zip\r\n%x  %s.zip\r\n", sha256.Sum256(nil), sha256.Sum256(data), name)
}

func newRelease(t *testing.T) *release {
	r := &release{files: map[string][]byte{}}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.mu.Lock()
		data, ok := r.files[strings.TrimPrefix(q.URL.Path, "/")]
		r.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if strings.HasSuffix(q.URL.Path, ".zip") {
			r.gets.Add(1)
		}
		http.ServeContent(w, q, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(r.Close)
	r.publish("yt-dlp", zipped(map[string]string{"yt-dlp.exe": "one", "_internal/a.dll": "a"}))
	r.publish("ffmpeg", zipped(map[string]string{"x/bin/ffmpeg.exe": "f", "x/doc/long.txt": "d"}))
	return r
}

func (r *release) open(folder string) (*Tools, func()) {
	changed := make(chan struct{}, 1000)
	everything := func(string) bool { return true }
	nothing := func() string { return "" }
	t := open(folder, fetch.NewClient(), func() { changed <- struct{}{} }, []tool{
		{name: "yt-dlp", url: r.URL + "/yt-dlp.zip", sums: r.URL + "/yt-dlp.sums", file: "yt-dlp.exe", keep: everything, size: 10, found: nothing, check: r.check},
		{name: "ffmpeg", url: r.URL + "/ffmpeg.zip", sums: r.URL + "/ffmpeg.sums", file: "x/bin/ffmpeg.exe", found: nothing, size: 5,
			keep: func(name string) bool { return strings.HasSuffix(name, ".exe") }},
	})
	wait := func() {
		for t.Status().Installing {
			<-changed
		}
	}
	return t, wait
}

func TestInstallsOnceAndUpdates(t *testing.T) {
	r := newRelease(t)
	folder := filepath.Join(t.TempDir(), "tools")
	box, wait := r.open(folder)
	if s := box.Status(); s.Ready || s.Size != 15 {
		t.Errorf("before: %+v", s)
	}
	box.Install()
	box.Install()
	wait()
	paths, ready := box.Paths()
	if text, _ := os.ReadFile(paths.YtDlp); !ready || string(text) != "one" || box.Status().Problem != "" {
		t.Fatalf("after: %+v %+v", box.Status(), paths)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(paths.YtDlp), "_internal", "a.dll")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(paths.FFmpeg), "..", "doc")); err == nil {
		t.Error("unpacked more than needed")
	}
	box.Close()

	// The same version is not downloaded again, a new one is.
	box, wait = r.open(folder)
	if !box.Status().Ready {
		t.Fatal("forgot the tools")
	}
	gets := r.gets.Load()
	box.Install()
	wait()
	if r.gets.Load() != gets {
		t.Error("downloaded the same version again")
	}
	r.publish("yt-dlp", zipped(map[string]string{"yt-dlp.exe": "two"}))
	box.mu.Lock()
	box.status.Checked = time.Now().Add(-25 * time.Hour).UnixMilli()
	box.mu.Unlock()
	old, _ := box.Paths() // starts the update in the background
	wait()
	fresh, _ := box.Paths()
	if text, _ := os.ReadFile(fresh.YtDlp); string(text) != "two" {
		t.Error("did not update")
	}
	if _, err := os.Stat(old.YtDlp); err != nil {
		t.Error("removed a version that something could still use")
	}
	if fresh.FFmpeg != old.FFmpeg {
		t.Error("replaced FFmpeg too")
	}
	box.Close()
	box, _ = r.open(folder)
	defer box.Close()
	left, _ := filepath.Glob(filepath.Join(folder, "*-*"))
	if len(left) != 2 || !box.Status().Ready {
		t.Errorf("left %v", left)
	}
}

func TestRefusesDamagedAndHostileFiles(t *testing.T) {
	for name, test := range map[string]struct {
		change func(r *release)
		want   string
	}{
		"damaged": {func(r *release) { r.files["yt-dlp.zip"] = []byte("other bytes") }, "damaged"},
		"missing": {func(r *release) { delete(r.files, "yt-dlp.sums") }, "github.com"},
		"escapes": {func(r *release) {
			r.publish("yt-dlp", zipped(map[string]string{"yt-dlp.exe": "x", "../../evil.exe": "x"}))
		}, "github.com"},
		"does not start": {func(r *release) { r.check = []string{"--version"} }, "virus scanner"},
		"empty":          {func(r *release) { r.publish("yt-dlp", zipped(nil)) }, "github.com"},
	} {
		r := newRelease(t)
		test.change(r)
		root := t.TempDir()
		folder := filepath.Join(root, "a", "tools")
		box, wait := r.open(folder)
		box.Install()
		wait()
		if s := box.Status(); s.Ready || !strings.Contains(s.Problem, test.want) {
			t.Errorf("%s: %+v", name, s)
		}
		box.Close()
		if left, _ := filepath.Glob(filepath.Join(folder, "*")); len(left) != 0 {
			t.Errorf("%s left %v", name, left)
		}
		if _, err := os.Stat(filepath.Join(root, "evil.exe")); err == nil {
			t.Errorf("%s wrote outside its folder", name)
		}
	}
}

func TestSumOf(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("B", 64)
	if got := sumOf(a+"  one.zip\n"+b+"  two.zip\n", "two.zip"); got != strings.ToLower(b) {
		t.Error(got)
	}
	if got := sumOf("\r\nAlgorithm : SHA256\r\nHash      : "+b+"\r\nPath      : C:\\deno.exe\r\n", "deno.zip"); got != strings.ToLower(b) {
		t.Error(got)
	}
	if got := sumOf(a+"  one.zip\n"+b+"  two.zip\n", "three.zip"); got != "" {
		t.Error(got)
	}
}
