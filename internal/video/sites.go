// Package video downloads videos from pages. yt-dlp finds out where the video
// is, Cosmic downloads it over its own connections, and FFmpeg joins picture
// and sound when a site keeps them apart.
package video

import (
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// Links to these sites open a page with a player, not the video itself. Many
// more sites work, but there a link can just as well be a file.
var hosts = strings.Fields(`youtube.com youtu.be youtube-nocookie.com x.com twitter.com instagram.com facebook.com
	fb.watch tiktok.com vimeo.com dailymotion.com dai.ly twitch.tv reddit.com redd.it soundcloud.com pinterest.com
	pin.it bilibili.com b23.tv rumble.com ted.com tumblr.com bsky.app kick.com streamable.com linkedin.com
	bandcamp.com mixcloud.com vk.com vkvideo.ru snapchat.com 9gag.com threads.com threads.net odysee.com likee.video`)

// These serve files on a host whose other links are pages.
var fileHosts = strings.Fields(`i.redd.it preview.redd.it media.tumblr.com media.licdn.com`)

// IsPage tells whether a link opens a page of a known video site.
func IsPage(link string) bool {
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	for _, file := range fileHosts {
		if on(host, file) {
			return false
		}
	}
	// Such as the logo of a site. A page can also end like this, but not in a known
	// type, except for people such as @someone.ai.
	last := path.Base(parsed.Path)
	if model.KindOf(last) != model.Other && !strings.HasPrefix(last, "@") && !on(host, "soundcloud.com") {
		return false
	}
	for _, site := range hosts {
		if on(host, site) {
			return true
		}
	}
	return false
}

func on(host, site string) bool { return host == site || strings.HasSuffix(host, "."+site) }

// A post can hold several videos that have no links of their own. Their links
// get this ending, which a browser ignores.
const itemMark = "cosmic-video="

func withItem(link string, number int) string {
	link, _, _ = strings.Cut(link, "#")
	return link + "#" + itemMark + strconv.Itoa(number)
}

func splitItem(link string) (page string, number int) {
	page, mark, found := strings.Cut(link, "#"+itemMark)
	if !found {
		return link, 0
	}
	number, err := strconv.Atoi(mark)
	if err != nil || number < 1 {
		return page, 0
	}
	return page, number
}
