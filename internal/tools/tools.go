// Package tools gets the programs that Cosmic needs for video sites, and keeps
// yt-dlp up to date. They are downloaded once, when the person asks for it.
package tools

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
)

const (
	checkEvery = 24 * time.Hour
	// Another program could be larger, but surely not this much.
	largestUnpacked = 2 << 30
)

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
