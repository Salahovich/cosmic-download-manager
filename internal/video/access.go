package video

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// These are the lists of pieces that players of websites read, HLS and DASH.
var (
	streamTypes = []string{
		"application/vnd.apple.mpegurl", "application/x-mpegurl", "audio/mpegurl", "audio/x-mpegurl", "application/dash+xml",
	}
	streamEndings = []string{".m3u8", ".mpd"}
)

// IsStream tells whether a file is only the list of the pieces of a video. An
// .m3u file is a list of songs, although servers give it the same type.
func IsStream(name, contentType string) bool {
	ending := strings.ToLower(path.Ext(name))
	return slices.Contains(streamEndings, ending) || ending != ".m3u" && slices.Contains(streamTypes, strings.ToLower(contentType))
}

// headersOf are the arguments that make yt-dlp ask like the browser did. It also
// passes these headers on to the pieces of the video.
func headersOf(link string, access *model.Access) []string {
	arguments := []string{}
	add := func(name, value string) {
		if value != "" && !strings.ContainsAny(value, "\r\n") {
			arguments = append(arguments, "--add-headers", name+":"+value)
		}
	}
	add("Referer", access.Referrer)
	add("Origin", originOf(link, access.Referrer))
	add("User-Agent", access.Agent)
	return arguments
}

// originOf is what a browser adds when a player reads a stream from another server.
func originOf(link, page string) string {
	to, err := url.Parse(link)
	if err != nil {
		return ""
	}
	from, err := url.Parse(page)
	if err != nil || from.Host == "" || from.Scheme == to.Scheme && from.Host == to.Host {
		return ""
	}
	return from.Scheme + "://" + from.Host
}

// cookieFile writes cookies in the format that yt-dlp reads.
func cookieFile(cookies []model.Cookie) []byte {
	word := map[bool]string{true: "TRUE", false: "FALSE"}
	text := &strings.Builder{}
	text.WriteString("# Netscape HTTP Cookie File\n")
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie.Name+cookie.Value+cookie.Domain+cookie.Path, "\t\r\n") {
			continue
		}
		domain := strings.TrimPrefix(cookie.Domain, ".")
		if !cookie.HostOnly {
			domain = "." + domain
		}
		folder := cookie.Path
		if folder == "" {
			folder = "/"
		}
		// The 0 makes it a cookie that ends with the browser.
		text.WriteString(strings.Join([]string{domain, word[!cookie.HostOnly], folder, word[cookie.Secure], "0", cookie.Name, cookie.Value}, "\t") + "\n")
	}
	return []byte(text.String())
}

// lend writes cookies to a file of their own, because yt-dlp writes to the file
// that it gets. Forget deletes it.
func lend(text []byte) (file string, forget func(), err error) {
	folder, err := os.MkdirTemp("", "cosmic-*")
	if err != nil {
		return "", nil, err
	}
	forget = func() { os.RemoveAll(folder) }
	file = filepath.Join(folder, "cookies.txt")
	if err := os.WriteFile(file, text, 0o600); err != nil {
		forget()
		return "", nil, err
	}
	return file, forget, nil
}
