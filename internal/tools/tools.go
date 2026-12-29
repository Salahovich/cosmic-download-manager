// Package tools gets the programs that Cosmic needs for video sites, and keeps
// yt-dlp up to date. They are downloaded once, when the person asks for it.
package tools

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
)

const (
	checkEvery = 24 * time.Hour
	// Another program could be larger, but surely not this much.
	largestUnpacked = 2 << 30
)

// tool is a program that comes as a zip file from GitHub.
type tool struct {
	name string
	// url and sums are the zip file and the list with its SHA-256.
	url, sums string
	// file is the program inside the zip file, and keep tells what else to unpack.
	file string
	keep func(name string) bool
	// check are arguments that make the program say its version and end.
	check []string
	// size is about how large the zip file is, until the server says.
	size int64
	// found is a program that is on the computer already, or "".
	found func() string
}

func fromGitHub(repository, zipped, sums string) (string, string) {
	base := "https://github.com/" + repository + "/releases/latest/download/"
	return base + zipped, base + sums
}

// known has the programs for Windows. Other systems have to bring their own.
func known() []tool {
	everything := func(string) bool { return true }
	nothing := func() string { return "" }
	reader := tool{name: "yt-dlp", file: "yt-dlp.exe", check: []string{"--version"}, keep: everything, size: 24 << 20, found: nothing}
	reader.url, reader.sums = fromGitHub("yt-dlp/yt-dlp", "yt-dlp_win.zip", "SHA2-256SUMS")
	scripts := tool{name: "deno", file: "deno.exe", check: []string{"--version"}, keep: everything, size: 44 << 20, found: nothing}
	scripts.url, scripts.sums = fromGitHub("denoland/deno", "deno-x86_64-pc-windows-msvc.zip", "deno-x86_64-pc-windows-msvc.zip.sha256sum")
	joiner := tool{name: "ffmpeg", size: 95 << 20, check: []string{"-version"}, file: "ffmpeg-master-latest-win64-gpl-shared/bin/ffmpeg.exe", found: onPath("ffmpeg")}
	joiner.url, joiner.sums = fromGitHub("yt-dlp/FFmpeg-Builds", "ffmpeg-master-latest-win64-gpl-shared.zip", "checksums.sha256")
	joiner.keep = func(name string) bool {
		return strings.HasSuffix(name, "/bin/ffmpeg.exe") || strings.HasSuffix(name, ".dll") || strings.HasSuffix(name, "/LICENSE.txt")
	}
	if runtime.GOOS != "windows" {
		reader.found, scripts.found = onPath("yt-dlp"), onPath("deno")
	}
	return []tool{reader, scripts, joiner}
}

func onPath(name string) func() string {
	return func() string {
		found, err := exec.LookPath(name)
		if err != nil {
			return ""
		}
		return found
	}
}

// Paths are the programs, ready to run.
type Paths struct {
	YtDlp, Deno, FFmpeg string
	// Cache is a folder in which yt-dlp keeps what it learned about YouTube.
	Cache string
}

// Status is what the interface shows.
type Status struct {
	Ready      bool `json:"ready"`
	Installing bool `json:"installing"`
	// Received and Size are the bytes of this installation, or of the next one.
	Received int64 `json:"received"`
	Size     int64 `json:"size"`
	// Checked is when yt-dlp was last known to be the newest one.
	Checked int64  `json:"checked,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// installed is written down in tools.json.
type installed struct {
	// Folder is inside the folder of all tools.
	Folder string `json:"folder"`
	Hash   string `json:"hash"`
}

type Tools struct {
	client  *fetch.Client
	folder  string
	changed func()
	list    []tool
	ctx     context.Context
	stop    context.CancelFunc
	running sync.WaitGroup

	mu     sync.Mutex
	status Status
	have   map[string]installed
}

// Open looks at what is in the folder. It downloads nothing.
func Open(folder string, client *fetch.Client, changed func()) *Tools {
	return open(folder, client, changed, known())
}

// Fixed is for tests. Its programs are always ready and never change.
func Fixed(folder string, paths Paths) *Tools {
	fixed := func(path string) func() string { return func() string { return path } }
	return open(folder, nil, func() {}, []tool{
		{name: "yt-dlp", found: fixed(paths.YtDlp)}, {name: "deno", found: fixed(paths.Deno)}, {name: "ffmpeg", found: fixed(paths.FFmpeg)},
	})
}

func open(folder string, client *fetch.Client, changed func(), list []tool) *Tools {
	t := &Tools{client: client, folder: folder, changed: changed, list: list, have: map[string]installed{}}
	t.ctx, t.stop = context.WithCancel(context.Background())
	var saved struct {
		Tools   map[string]installed `json:"tools"`
		Checked int64                `json:"checked"`
	}
	if text, err := os.ReadFile(t.record()); err == nil && json.Unmarshal(text, &saved) == nil {
		t.status.Checked = saved.Checked
		for _, one := range list {
			at := saved.Tools[one.name]
			if at.Folder == "" || !filepath.IsLocal(at.Folder) {
				continue
			}
			if _, err := os.Stat(filepath.Join(folder, at.Folder, one.file)); err == nil {
				t.have[one.name] = at
			}
		}
	}
	t.sweep()
	t.look()
	return t
}

// Close stops an installation.
func (t *Tools) Close() {
	t.stop()
	t.running.Wait()
}

func (t *Tools) record() string { return filepath.Join(t.folder, "tools.json") }

// sweep removes versions that were replaced while something still used them.
func (t *Tools) sweep() {
	for _, one := range t.list {
		old, _ := filepath.Glob(filepath.Join(t.folder, one.name+"-*"))
		for _, path := range old {
			if filepath.Base(path) == t.have[one.name].Folder {
				continue
			}
			if err := os.RemoveAll(path); err != nil {
				log.Println("could not remove an old tool:", err)
			}
		}
	}
}

func (t *Tools) path(one tool) string {
	if at, ok := t.have[one.name]; ok {
		return filepath.Join(t.folder, at.Folder, filepath.FromSlash(one.file))
	}
	return one.found()
}

// look brings the status up to date. Call it with the lock.
func (t *Tools) look() {
	t.status.Ready, t.status.Size, t.status.Received = true, 0, 0
	for _, one := range t.list {
		if t.path(one) == "" {
			t.status.Ready = false
			t.status.Size += one.size
		}
	}
}

func (t *Tools) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Paths returns the programs, or false when some are missing. Now and then it
// looks for a new yt-dlp in the background, because the sites change all the time.
func (t *Tools) Paths() (Paths, bool) {
	t.mu.Lock()
	paths := map[string]string{}
	for _, one := range t.list {
		paths[one.name] = t.path(one)
	}
	ready := t.status.Ready
	_, own := t.have["yt-dlp"]
	old := own && time.Since(time.UnixMilli(t.status.Checked)) > checkEvery
	t.mu.Unlock()
	if ready && old {
		t.start(true)
	}
	return Paths{paths["yt-dlp"], paths["deno"], paths["ffmpeg"], filepath.Join(t.folder, "cache")}, ready
}

// Install gets what is missing and the newest yt-dlp, in the background.
func (t *Tools) Install() { t.start(false) }

func (t *Tools) start(quietly bool) {
	t.mu.Lock()
	if t.status.Installing || t.ctx.Err() != nil {
		t.mu.Unlock()
		return
	}
	t.status.Installing, t.status.Problem = true, ""
	t.mu.Unlock()
	t.changed()
	t.running.Go(func() {
		err := t.install()
		t.mu.Lock()
		t.look()
		t.status.Installing = false
		if err != nil {
			log.Println("could not install the video tools:", err)
			if quietly {
				// Not worth a message. The tools still work, and tomorrow is another day.
				t.status.Checked = time.Now().UnixMilli()
			} else {
				t.status.Problem = explain(err)
			}
		}
		t.mu.Unlock()
		t.changed()
	})
}

func explain(err error) string {
	var write *fetch.WriteError
	switch {
	case errors.Is(err, errBroken):
		return "A tool arrived damaged. Try again."
	case errors.Is(err, errNoStart):
		return "Windows did not let a video tool start. Look for a message from your virus scanner, then try again."
	case errors.As(err, &write):
		return "The video tools could not be saved. Check the free space on your drive, then try again."
	}
	return "Could not download the video tools from github.com. Check your internet connection, then try again."
}

var (
	errBroken  = errors.New("the file does not have the expected SHA-256")
	errNoStart = errors.New("the program does not start")
)

func (t *Tools) install() error {
	if err := os.MkdirAll(t.folder, 0o755); err != nil {
		return &fetch.WriteError{Err: err}
	}
	for _, one := range t.list {
		t.mu.Lock()
		at, own := t.have[one.name]
		missing := t.path(one) == ""
		t.mu.Unlock()
		// The others work for years. Only yt-dlp has to follow the sites.
		if !missing && !(own && one.name == "yt-dlp") {
			continue
		}
		if one.url == "" {
			return fmt.Errorf("%s is missing", one.name)
		}
		var err error
		for range 2 {
			// A new release can come out between reading the list and the file.
			if err = t.get(one, at); !errors.Is(err, errBroken) {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", one.name, err)
		}
	}
	t.mu.Lock()
	t.status.Checked = time.Now().UnixMilli()
	t.mu.Unlock()
	return t.save()
}

func (t *Tools) save() error {
	t.mu.Lock()
	text, err := json.Marshal(map[string]any{"tools": t.have, "checked": t.status.Checked})
	t.mu.Unlock()
	if err != nil {
		return err
	}
	next := t.record() + ".new"
	if err := errors.Join(os.WriteFile(next, text, 0o644), os.Rename(next, t.record())); err != nil {
		return &fetch.WriteError{Err: err}
	}
	return nil
}

var sha = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

// sumOf finds the SHA-256 of a file in a list of them, or in a text about one file.
func sumOf(text, name string) string {
	for line := range strings.Lines(text) {
		if fields := strings.Fields(line); len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(sha.FindString(fields[0]))
		}
	}
	if all := sha.FindAllString(text, 2); len(all) == 1 {
		return strings.ToLower(all[0])
	}
	return ""
}

// get downloads, checks and unpacks a tool, unless it is the one we have.
func (t *Tools) get(one tool, have installed) error {
	text, _, err := t.client.Get(t.ctx, one.sums, http.Header{})
	if err != nil {
		return err
	}
	hash := sumOf(string(text), path.Base(one.url))
	if hash == "" {
		return errors.New("its SHA-256 is not in the list")
	}
	if hash == have.Hash {
		return nil
	}

	file, err := os.CreateTemp(t.folder, one.name+"-*")
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := t.download(one, file); err != nil {
		return err
	}
	sum := sha256.New()
	size, err := io.Copy(sum, io.NewSectionReader(file, 0, 1<<62))
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	if hex.EncodeToString(sum.Sum(nil)) != hash {
		return errBroken
	}

	folder, err := os.MkdirTemp(t.folder, one.name+"-*")
	if err != nil {
		return &fetch.WriteError{Err: err}
	}
	if err := unpack(file, size, folder, one.keep); err != nil {
		os.RemoveAll(folder)
		return err
	}
	if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(one.file))); err != nil {
		os.RemoveAll(folder)
		return errors.New(one.file + " is not in the zip file")
	}
	if one.check != nil {
		// The first start is slow, because Windows looks at every new program. And
		// one that does not start must not replace one that does.
		ctx, cancel := context.WithTimeout(t.ctx, 2*time.Minute)
		defer cancel()
		if _, err := Run(ctx, filepath.Join(folder, filepath.FromSlash(one.file)), one.check...); err != nil {
			os.RemoveAll(folder)
			return errors.Join(errNoStart, err)
		}
	}
	t.mu.Lock()
	t.have[one.name] = installed{Folder: filepath.Base(folder), Hash: hash}
	t.mu.Unlock()
	return t.save()
}

func (t *Tools) download(one tool, file *os.File) error {
	transfer := fetch.NewTransfer(t.client, fetch.Options{
		URL: one.url, Tries: 3, Limiter: fetch.NewLimiter(0),
		Open: func(info fetch.Info) (io.WriterAt, error) {
			if err := file.Truncate(0); err != nil {
				return nil, err
			}
			return file, file.Truncate(max(0, info.Size))
		},
	})
	t.mu.Lock()
	before, planned := t.status.Received, one.size
	updating := t.status.Ready
	t.mu.Unlock()
	report := func() {
		progress := transfer.Progress()
		t.mu.Lock()
		// An update of yt-dlp is not part of what was announced.
		if !updating {
			t.status.Received = before + progress.Received
			if progress.Info.Size > 0 {
				t.status.Size += progress.Info.Size - planned
				planned = progress.Info.Size
			}
		}
		t.mu.Unlock()
		t.changed()
	}
	done := make(chan struct{})
	var watching sync.WaitGroup
	watching.Go(func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				report()
			}
		}
	})
	err := transfer.Run(t.ctx)
	close(done)
	watching.Wait()
	report()
	return err
}

func unpack(file io.ReaderAt, size int64, folder string, keep func(string) bool) error {
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return err
	}
	var total uint64
	for _, entry := range archive.File {
		if total += entry.UncompressedSize64; total > largestUnpacked {
			return errors.New("the zip file is far too large")
		}
		if entry.FileInfo().IsDir() || !keep(entry.Name) {
			continue
		}
		name := filepath.FromSlash(entry.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("%q leads out of the folder", entry.Name)
		}
		if err := unpackOne(entry, filepath.Join(folder, name)); err != nil {
			return &fetch.WriteError{Err: err}
		}
	}
	return nil
}

func unpackOne(entry *zip.File, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	from, err := entry.Open()
	if err != nil {
		return err
	}
	defer from.Close()
	file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.CopyN(file, from, int64(entry.UncompressedSize64))
	return errors.Join(err, file.Close())
}
