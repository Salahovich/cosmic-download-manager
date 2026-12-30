package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

// downloadVideo does the same as download for a video from a page. When it
// fails, it returns the folder with what is there so far.
func (e *Engine) downloadVideo(ctx context.Context, j *job, d model.Download) (string, error) {
	folder := d.Path
	if info, err := os.Stat(folder); folder == "" || err != nil || !info.IsDir() {
		var err error
		if folder, err = disk.CreateFolder(d.Folder, d.Name); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
	}

	e.mu.Lock()
	now := e.find(d.ID)
	if now == nil {
		e.mu.Unlock()
		return folder, errStopped
	}
	now.Path, now.Resumable = folder, true
	run := video.New(e.videos, video.Options{
		Link: d.URL, Access: d.Access, Quality: d.Quality, Folder: folder, Tries: e.settings.Tries,
		Connections: e.connections(now), Limiter: e.limiter(now),
		Named: func(title, extension string) { e.nameVideo(d.ID, title, extension) },
	})
	j.transfer, j.video = run, run
	e.touch(now)
	e.mu.Unlock()
	if err := e.save(d.ID); err != nil {
		return folder, err
	}

	var file string
	err := e.whileSaving(ctx, j, d.ID, func() (err error) {
		file, err = run.Run(ctx)
		return err
	})
	if err != nil {
		return folder, err
	}
	placed, err := e.place(d.ID, file)
	if err != nil {
		return folder, err
	}
	removeUnfinished(folder)
	return placed, nil
}

// nameVideo takes the title when the name is still our guess from the link, and
// always the right extension.
func (e *Engine) nameVideo(id, title, extension string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	d := e.find(id)
	if d == nil {
		return
	}
	name := withoutMedia(d.Name)
	if d.Name == disk.CleanName(videoName(model.NameFromLink(d.URL), d.Quality)) {
		name = title
	}
	// The clean name could be too long for the extension, so both are cleaned together.
	if full := disk.CleanName(name + extension); full != d.Name {
		e.rename(d, full)
		e.touch(d)
	}
}

// videoName adds the extension that a video or its sound will most likely get.
func videoName(name, quality string) string {
	if quality == video.Audio {
		return withoutMedia(name) + ".m4a"
	}
	return withoutMedia(name) + ".mp4"
}

// withoutMedia drops .mp4 and the like, but keeps the end of "Episode 1.5".
func withoutMedia(name string) string {
	if kind := model.KindOf(name); kind == model.Video || kind == model.Audio {
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}
