package engine

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/guard"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/torrent"
	"github.com/Salahovich/cosmic-download-manager/internal/video"
)

const inspectTime = 15 * time.Second

// Windows has its own number for ECONNREFUSED, and Go does not translate it.
const windowsRefused = syscall.Errno(10061)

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

// explain turns an error into words for a person.
func explain(err error, link string, tries int) *model.Failure {
	host := hostOf(link)
	var failure *model.Failure
	var status *fetch.StatusError
	var space *disk.NoSpaceError
	var write *fetch.WriteError
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	var proxy *fetch.ProxyError
	var dial *net.OpError
	var timeout net.Error
	switch {
	case errors.As(err, &failure):
		return failure
	case errors.As(err, &proxy) && proxy.Code == http.StatusProxyAuthRequired, errors.As(err, &status) && status.Code == http.StatusProxyAuthRequired:
		return &model.Failure{Message: "The proxy wants a name and a password.", Advice: "Enter them in Settings, Network, then try again."}
	case errors.As(err, &proxy):
		return &model.Failure{Message: fmt.Sprintf("The proxy refused the connection to %s (%d).", host, proxy.Code), Advice: "Check the proxy in Settings, Network."}
	case errors.As(err, &dial) && (dial.Op == "proxyconnect" || dial.Op == "socks connect"):
		return &model.Failure{Message: "The proxy does not answer.", Advice: "Check the proxy in Settings, Network, then try again."}
	case errors.As(err, &status):
		return explainStatus(status.Code, host)
	case guard.Infected(err):
		return &model.Failure{Message: "Your antivirus found something dangerous in this file.", Advice: "Look for it on another website."}
	case errors.As(err, &space):
		return &model.Failure{
			Message: fmt.Sprintf("There is not enough space on the drive. The file needs %s, and %s is free.", size(space.Need), size(space.Free)),
			Advice:  "Make room or choose Edit to save it on another drive, then try again.",
		}
	case errors.Is(err, os.ErrPermission):
		return &model.Failure{Message: "Windows does not let Cosmic write in this folder.", Advice: "Choose Edit and pick another folder, then try again."}
	case errors.As(err, &write):
		return &model.Failure{Message: "The file could not be saved: " + reason(write.Err) + ".", Advice: "Check the drive and the folder, then try again."}
	case errors.As(err, &name):
		return &model.Failure{Message: "Could not find " + host + ".", Advice: "Check the link and your internet connection, then try again."}
	case errors.As(err, &certificate):
		return &model.Failure{Message: host + " could not prove that it is the real one.", Advice: "The connection would not be safe, so Cosmic does not use it."}
	case errors.Is(err, fetch.ErrInsecure):
		return &model.Failure{Message: "This protected link leads to an unprotected one.", Advice: "Look for another link on the website."}
	case errors.Is(err, fetch.ErrChanging):
		return &model.Failure{Message: "The file on " + host + " keeps changing.", Advice: "Try again later."}
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, windowsRefused):
		return &model.Failure{Message: host + " does not accept connections.", Advice: "Try again later."}
	case errors.Is(err, fetch.ErrStalled), errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return &model.Failure{Message: host + " does not answer.", Advice: "Check your internet connection, then try again."}
	}
	if tries > 1 {
		return &model.Failure{
			Message: fmt.Sprintf("The connection to %s broke %d times in a row.", host, tries),
			Advice:  "Try again to continue from where it stopped.",
		}
	}
	return &model.Failure{Message: "The connection to " + host + " broke.", Advice: "Try again."}
}

func explainStatus(code int, host string) *model.Failure {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return &model.Failure{
			Message: fmt.Sprintf("%s says this link has expired or needs a login (%d).", host, code),
			Advice:  "Get a new link, then choose Edit and paste it in.",
		}
	case http.StatusNotFound, http.StatusGone:
		return &model.Failure{Message: fmt.Sprintf("There is no file at this link (%d).", code), Advice: "Check the link, or look for a new one on the website."}
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return &model.Failure{Message: fmt.Sprintf("%s is too busy (%d).", host, code), Advice: "Try again later, or use fewer connections."}
	}
	if code >= 500 {
		return &model.Failure{Message: fmt.Sprintf("%s has a problem (%d).", host, code), Advice: "Try again later."}
	}
	return &model.Failure{Message: fmt.Sprintf("%s refused the download (%d).", host, code), Advice: "Check the link, or look for a new one on the website."}
}

// reason is the last part of an error, without paths and function names.
func reason(err error) string {
	var path *os.PathError
	if errors.As(err, &path) {
		err = path.Err
	}
	return strings.TrimSuffix(err.Error(), ".")
}

// size counts in steps of 1024, like Windows Explorer and the interface.
func size(bytes int64) string {
	value, unit := float64(bytes), 0
	for ; value >= 1000 && unit < 4; unit++ {
		value /= 1024
	}
	return fmt.Sprintf("%.3g %s", value, []string{"bytes", "KB", "MB", "GB", "TB"}[unit])
}
