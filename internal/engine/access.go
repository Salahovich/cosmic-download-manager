package engine

import (
	"context"
	"errors"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

const (
	// Links that a browser sent but that were never downloaded are forgotten after this many.
	// It has room for the files of a whole website.
	mostRemembered = 20_000
	// The browser holds its own download back for this long at most.
	offerTime = 10 * time.Second
)

// Remember keeps how a browser would ask for a link, until it is downloaded.
func (e *Engine) Remember(link string, access *model.Access) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.access) >= mostRemembered {
		clear(e.access)
	}
	if access == nil || access.Empty() {
		delete(e.access, link)
		return
	}
	e.access[link] = access
}

// CheckLink returns an error for what is no web link and no magnet link.
func (e *Engine) CheckLink(link string) error {
	if torrent.IsLink(link) {
		return nil
	}
	return checkLink(link)
}

func (e *Engine) accessTo(link string) *model.Access {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.access[link]
}

// Fits tells whether the server sends Cosmic the same file that a browser is
// about to get. Some links work only once, or only as the answer to a form. A
// file smaller than the least does not fit either.
//
// It also returns what is known of the file, or nil when the link is a page after all.
func (e *Engine) Fits(ctx context.Context, link, contentType string, size, least int64) (*model.LinkInfo, error) {
	if torrent.IsLink(link) {
		return nil, errors.New("the files of a torrent have to be chosen")
	}
	if err := checkLink(link); err != nil {
		return nil, err
	}
	if video.IsPage(link) {
		return nil, errors.New("this link is a page")
	}
	ctx, cancel := context.WithTimeout(ctx, offerTime)
	defer cancel()
	info, err := e.client.As(e.accessTo(link)).Inspect(ctx, link)
	switch {
	case err != nil:
		return nil, err
	case info.ContentType == "text/html" && contentType != "text/html":
		return nil, errors.New("the server sends a page instead of the file")
	case size > 0 && info.Size > 0 && size != info.Size:
		return nil, errors.New("the server sends another file")
	case isTorrentFile(info):
		if found, ok := e.fetchTorrent(ctx, link, info); ok {
			return &found, nil
		}
		return nil, errors.New("the server sends no torrent")
	case video.IsStream(info.Name, info.ContentType):
		return nil, errors.New("the file only lists the pieces of a video")
	case info.Size > 0 && info.Size < least:
		return nil, errors.New("the file is small")
	case info.ContentType == "text/html":
		return nil, nil
	}
	found := describe(link, info)
	return &found, nil
}
