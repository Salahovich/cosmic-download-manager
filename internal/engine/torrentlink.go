package engine

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
)

// lookTime is how long somebody waits for the files behind a magnet link before
// choosing without them. Only tests change it.
var lookTime = 45 * time.Second

// inspectTorrent waits a while for the files behind a magnet link.
func (e *Engine) inspectTorrent(ctx context.Context, link string) (model.LinkInfo, error) {
	hash, name, err := torrent.Parse(link)
	if err != nil {
		return model.LinkInfo{}, errors.New("This magnet link is not complete. Copy it once more.")
	}
	looking, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	details, err := e.torrents.Look(looking, link)
	switch {
	case err == nil:
		return infoOf(link, details), nil
	case ctx.Err() != nil:
		return model.LinkInfo{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return model.LinkInfo{URL: link, Name: name, Kind: model.Other, Resumable: true, Torrent: true}, nil
	}
	log.Println("could not look at the torrent", hash+":", err)
	return model.LinkInfo{}, &model.Failure{Message: "Cosmic cannot read this torrent: " + reason(err) + ".", Advice: "Look for another link."}
}

func infoOf(link string, details torrent.Details) model.LinkInfo {
	return model.LinkInfo{
		URL: link, Name: details.Name, Kind: details.Kind(nil), Size: new(details.Size(nil)), Resumable: true,
		Torrent: true, Files: details.Files,
	}
}

// ReadTorrent takes the content of a .torrent file.
func (e *Engine) ReadTorrent(content []byte) (model.LinkInfo, error) {
	link, details, err := e.torrents.Read(content)
	if err != nil {
		return model.LinkInfo{}, errors.New("Cosmic cannot read this file: " + reason(err) + ".")
	}
	return infoOf(link, details), nil
}

func isTorrentFile(info fetch.Info) bool {
	return info.ContentType == "application/x-bittorrent" || strings.EqualFold(filepath.Ext(info.Name), ".torrent")
}

// fetchTorrent reads a .torrent file from a website, of which the server has told the info. It returns false when
// the file is something else.
func (e *Engine) fetchTorrent(ctx context.Context, link string, info fetch.Info) (model.LinkInfo, bool) {
	content, _, err := e.client.As(e.accessTo(link)).Get(ctx, link, nil)
	if err != nil {
		return model.LinkInfo{}, false
	}
	found, err := e.ReadTorrent(content)
	if err != nil {
		return model.LinkInfo{}, false
	}
	source := describe(link, info)
	if !strings.EqualFold(filepath.Ext(source.Name), ".torrent") {
		source.Name += ".torrent"
	}
	if source.Size == nil {
		source.Size = new(int64(len(content)))
	}
	found.Source = &source
	return found, true
}
