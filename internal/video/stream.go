package video

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// stream is the picture, the sound, or both in one file.
type stream struct {
	format *format
	name   string
	file   *os.File
	// about is the size as far as the page knows it.
	about int64
	saved saved
	// One of these is set while it runs.
	whole  *fetch.Transfer
	pieces *fetch.Pieces
}

// longestWait is for a clock that was changed meanwhile, or a site that is not worth it.
const longestWait = time.Minute

// waitFor returns when the site sends all the streams that are still missing.
func waitFor(ctx context.Context, streams []*stream) error {
	wait := time.Duration(0)
	for _, s := range streams {
		if !s.saved.Complete {
			wait = max(wait, time.Until(time.UnixMilli(int64(s.format.AvailableAt*1000))))
		}
	}
	if wait <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(min(wait, longestWait)):
		return nil
	}
}

// fetch downloads one stream, or the rest of it.
func (d *Download) fetch(ctx context.Context, s *stream) error {
	header := s.format.header()
	if s.format.Protocol == "http" || s.format.Protocol == "https" {
		return d.fetchWhole(ctx, s, header)
	}
	pieces, err := d.pieces(ctx, s.format, header)
	if err != nil {
		return d.explain(err)
	}
	file, size, err := d.open(s)
	if err != nil {
		return err
	}
	before := s.saved
	if before.Pieces != len(pieces) || size < before.Bytes {
		before = saved{Format: s.format.ID, Pieces: len(pieces)}
	}
	if err := file.Truncate(before.Bytes); err != nil {
		return &fetch.WriteError{Err: err}
	}
	if err := disk.Room(d.options.Folder, s.about-before.Bytes); err != nil {
		return err
	}
	d.mu.Lock()
	run := fetch.NewPieces(d.reader.client, fetch.PiecesOptions{
		Pieces: pieces, Header: header, File: file, Done: before.Done, Bytes: before.Bytes,
		Connections: d.connections, Tries: d.options.Tries, Limiter: d.limiter,
	})
	s.saved, s.pieces = before, run
	d.mu.Unlock()
	if err := run.Run(ctx); err != nil {
		return err
	}
	d.mu.Lock()
	s.saved.Complete = true
	d.mu.Unlock()
	return nil
}

// open opens the file of a stream and tells how long it is.
func (d *Download) open(s *stream) (*os.File, int64, error) {
	file, err := os.OpenFile(filepath.Join(d.options.Folder, s.name), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, 0, &fetch.WriteError{Err: err}
	}
	d.mu.Lock()
	s.file = file
	d.mu.Unlock()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, &fetch.WriteError{Err: err}
	}
	return file, info.Size(), nil
}

func (d *Download) fetchWhole(ctx context.Context, s *stream, header http.Header) error {
	file, size, err := d.open(s)
	if err != nil {
		return err
	}
	options := fetch.Options{
		URL: s.format.URL, Header: header, Most: s.format.Options.Most, Tries: d.options.Tries,
		Open: func(info fetch.Info) (io.WriterAt, error) {
			if info.ContentType == "text/html" {
				return nil, failure("%s sent a page instead of the video.", "Try again later.", siteOf(d.options.Link))
			}
			return file, disk.Fit(file, max(info.Size, 0))
		},
	}
	if before := s.saved; before.Info.Resumable && len(before.Parts) > 0 && size == before.Info.Size {
		options.Info, options.Parts, options.File = before.Info, before.Parts, file
	}
	d.mu.Lock()
	options.Connections, options.Limiter = d.connections, d.limiter
	run := fetch.NewTransfer(d.reader.client, options)
	s.whole = run
	d.mu.Unlock()
	if err := run.Run(ctx); err != nil {
		var own *model.Failure
		if errors.As(err, &own) {
			return own
		}
		return err
	}
	if progress := run.Progress(); progress.Info.Size < 0 {
		// The size was not known, and a stream that broke may have left more behind.
		if err := file.Truncate(progress.Received); err != nil {
			return &fetch.WriteError{Err: err}
		}
	}
	d.mu.Lock()
	s.saved.Complete = true
	d.mu.Unlock()
	return nil
}

func (d *Download) pieces(ctx context.Context, f *format, header http.Header) ([]fetch.Piece, error) {
	if f.Protocol != "http_dash_segments" {
		return d.reader.client.Playlist(ctx, f.URL, header)
	}
	list := []fetch.Piece{}
	for _, one := range f.Fragments {
		link := one.URL
		if link == "" {
			link = f.Base + one.Path
		}
		list = append(list, fetch.Piece{URL: link, Seconds: one.Duration})
	}
	return list, nil
}

func (d *Download) explain(err error) error {
	switch {
	case errors.Is(err, fetch.ErrProtected):
		return failure("%s protects this video against copying.", "Cosmic cannot download it, and no update will change that.", siteOf(d.options.Link))
	case errors.Is(err, fetch.ErrLive):
		return failure("This is a live stream on %s.", "Cosmic can download it when it is over.", siteOf(d.options.Link))
	}
	return err
}

func (d *Download) closeFiles() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, s := range d.streams {
		if s.file != nil {
			s.file.Close()
			s.file = nil
		}
	}
}
