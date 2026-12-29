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
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const inspectTime = 15 * time.Second

// Inspect asks the server about a link before anything is downloaded.
func (e *Engine) Inspect(ctx context.Context, link string) (model.LinkInfo, error) {
	if err := checkLink(link); err != nil {
		return model.LinkInfo{}, err
	}
	select {
	case e.asking <- struct{}{}:
		defer func() { <-e.asking }()
	case <-ctx.Done():
		return model.LinkInfo{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, inspectTime)
	defer cancel()
	info, err := e.client.Inspect(ctx, link)
	if err != nil {
		return model.LinkInfo{}, explain(err, link, 1)
	}
	if page := pageOf(link, info); page != nil {
		return model.LinkInfo{}, page
	}
	name := disk.CleanName(info.Name)
	result := model.LinkInfo{URL: link, Name: name, Kind: model.KindOf(name), Resumable: info.Resumable}
	if info.Size >= 0 {
		result.Size = new(info.Size)
	}
	return result, nil
}

// Links to these sites open a page with a player, not the video itself.
var players = strings.Fields(`youtube.com youtu.be x.com twitter.com instagram.com facebook.com fb.watch tiktok.com
	vimeo.com dailymotion.com twitch.tv reddit.com soundcloud.com pinterest.com`)

// pageOf stops the download of a web page that the person took for a video.
func pageOf(link string, info fetch.Info) *model.Failure {
	host := hostOf(link)
	for _, player := range players {
		if info.ContentType == "text/html" && (host == player || strings.HasSuffix(host, "."+player)) {
			return &model.Failure{
				Message: "This link opens a page on " + player + ", not a file.",
				Advice:  "Cosmic cannot take videos out of pages yet.",
			}
		}
	}
	return nil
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
	var timeout net.Error
	switch {
	case errors.As(err, &failure):
		return failure
	case errors.As(err, &status):
		return explainStatus(status.Code, host)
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
	case errors.Is(err, syscall.ECONNREFUSED):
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
