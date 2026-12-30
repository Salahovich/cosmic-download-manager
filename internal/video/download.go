package video

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// The files in the folder of an unfinished video. Clean removes only these.
const (
	pictureFile = "picture.part"
	soundFile   = "sound.part"
	joinedFile  = "joined.part"
	recordFile  = "progress.json"
)

// Clean removes the folder of an unfinished video, and nothing that Cosmic did
// not put there.
func Clean(folder string) error {
	var problem error
	for _, name := range []string{pictureFile, soundFile, joinedFile, recordFile, recordFile + ".new"} {
		if err := os.Remove(filepath.Join(folder, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
	}
	if err := os.Remove(folder); err != nil && !errors.Is(err, os.ErrNotExist) {
		problem = errors.Join(problem, err)
	}
	return problem
}

type Options struct {
	Link, Quality string
	// Access is how a browser has asked for the link, or nil.
	Access *model.Access
	// Folder exists and is only for this video. What an earlier run left in it is used.
	Folder string
	// Named is called with the title of the video and its final extension.
	Named       func(title, extension string)
	Connections int
	Tries       int
	Limiter     *fetch.Limiter
}

// Download gets one video from a page. It has the methods of fetch.Transfer.
type Download struct {
	reader  *Reader
	options Options
	// saving keeps two notes from being written at the same time.
	saving sync.Mutex

	mu      sync.Mutex
	step    model.Step
	limiter *fetch.Limiter
	// connections is the number the person chose, or 0.
	connections int
	streams     []*stream
}

func New(reader *Reader, options Options) *Download {
	return &Download{reader: reader, options: options, limiter: options.Limiter, connections: options.Connections, step: model.Preparing}
}

// Run downloads until the video is complete, and returns the path of the file.
func (d *Download) Run(ctx context.Context) (string, error) {
	page, at, err := d.reader.read(ctx, d.options.Link, d.options.Access, freshFor)
	if err != nil {
		return "", err
	}
	for renewed := 0; ; renewed++ {
		before := d.Progress().Received
		path, err := d.run(ctx, page)
		if err == nil || ctx.Err() != nil {
			return path, err
		}
		// The addresses of the files expire. The page then has new ones.
		var status *fetch.StatusError
		if !errors.As(err, &status) || status.Code >= 500 || status.Code == http.StatusTooManyRequests {
			return "", err
		}
		moved := d.Progress().Received > before
		if renewed == 3 || renewed > 0 && !moved && time.Since(at) < time.Minute {
			return "", failure("%s refused to send this video.", "Try again later. If it keeps happening, update the video tools in Settings, Video sites.", siteOf(d.options.Link))
		}
		d.setStep(model.Preparing)
		if page, at, err = d.reader.read(ctx, d.options.Link, d.options.Access, 0); err != nil {
			return "", err
		}
	}
}

func (d *Download) run(ctx context.Context, page *page) (string, error) {
	before := d.before()
	picture, sound := before.keep(page, d.options.Quality)
	extension := extensionFor(picture, sound)
	d.options.Named(page.name(), extension)

	streams := []*stream{}
	if picture != nil {
		streams = append(streams, &stream{format: picture, name: pictureFile, about: picture.about(page.Duration)})
	}
	if sound != nil {
		streams = append(streams, &stream{format: sound, name: soundFile, about: sound.about(page.Duration)})
	}
	if len(streams) == 0 {
		return "", failure("Cosmic found no video at this link on %s.", "Open the video itself, then copy its link.", siteOf(d.options.Link))
	}
	for _, s := range streams {
		s.saved = saved{Format: s.format.ID}
		if known := before.Streams[s.name]; known.Format == s.format.ID {
			s.saved = known
		}
	}
	defer func() {
		if err := d.Save(); err != nil {
			log.Println("could not save the progress of a video:", err)
		}
		d.closeFiles()
	}()
	if err := waitFor(ctx, streams); err != nil {
		return "", err
	}
	d.mu.Lock()
	d.streams, d.step = streams, ""
	d.mu.Unlock()

	for _, s := range streams {
		if s.saved.Complete {
			continue
		}
		if err := d.fetch(ctx, s); err != nil {
			return "", err
		}
		if err := d.Save(); err != nil {
			return "", &fetch.WriteError{Err: err}
		}
	}
	d.closeFiles()

	from := filepath.Join(d.options.Folder, streams[0].name)
	only := streams[0].format
	if len(streams) == 1 && streams[0].saved.Pieces == 0 && complete(only, d.options.Quality, extension) {
		return from, nil
	}
	return d.join(ctx, streams, extension)
}
