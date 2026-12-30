package engine

import (
	"context"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

const inspectTime = 15 * time.Second

// Inspect asks the server about a link before anything is downloaded.
func (e *Engine) Inspect(ctx context.Context, link string) (model.LinkInfo, error) {
	if torrent.IsLink(link) {
		return e.inspectTorrent(ctx, link)
	}
	if err := checkLink(link); err != nil {
		return model.LinkInfo{}, err
	}
	if video.IsPage(link) {
		if !e.videos.Ready() {
			return needsTools(link), nil
		}
		return e.inspectVideo(ctx, link)
	}
	select {
	case e.asking <- struct{}{}:
		defer func() { <-e.asking }()
	case <-ctx.Done():
		return model.LinkInfo{}, ctx.Err()
	}
	asked := ctx
	ctx, cancel := context.WithTimeout(ctx, inspectTime)
	defer cancel()
	info, err := e.client.As(e.accessTo(link)).Inspect(ctx, link)
	if err != nil {
		return model.LinkInfo{}, explain(err, link, 1)
	}
	if isTorrentFile(info) {
		if found, ok := e.fetchTorrent(ctx, link, info); ok {
			return found, nil
		}
	}
	if video.IsStream(info.Name, info.ContentType) {
		if !e.videos.Ready() {
			return needsTools(link), nil
		}
		return e.inspectVideo(asked, link)
	}
	// yt-dlp knows many more sites than the list of video.IsPage.
	if info.ContentType == "text/html" && model.KindOf(model.NameFromLink(link)) == model.Other && e.videos.Ready() {
		if found, err := e.inspectVideo(asked, link); err == nil {
			found.Page = true
			return found, nil
		}
	}
	return describe(link, info), nil
}

// describe says what the server has told about a file.
func describe(link string, info fetch.Info) model.LinkInfo {
	name := disk.CleanName(info.Name)
	result := model.LinkInfo{URL: link, Name: name, Kind: model.KindOf(name), Resumable: info.Resumable, Page: isWebPage(info)}
	if info.Size >= 0 {
		result.Size = new(info.Size)
	}
	return result
}

func needsTools(link string) model.LinkInfo {
	return model.LinkInfo{URL: link, Name: model.NameFromLink(link), Kind: model.Video, Video: true, NeedsTools: true}
}

func (e *Engine) inspectVideo(ctx context.Context, link string) (model.LinkInfo, error) {
	info, err := e.videos.Inspect(ctx, link, e.accessTo(link))
	if err != nil {
		return model.LinkInfo{}, explain(err, link, 1)
	}
	return info, nil
}
