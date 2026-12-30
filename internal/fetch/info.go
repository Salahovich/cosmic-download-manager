package fetch

import (
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Info is what a server says about a file.
type Info struct {
	Name        string
	ContentType string
	// Size is -1 when the server does not say.
	Size int64
	// Resumable is true when the server can send any part of the file.
	Resumable bool
	// ETag is only kept when it promises that every byte is the same.
	ETag         string
	LastModified string
}

// validator goes into If-Range: send the part only if the file is still this one.
func (i Info) validator() string {
	if i.ETag != "" {
		return i.ETag
	}
	return i.LastModified
}

// Provable is true when the server can tell whether the file has changed.
func (i Info) Provable() bool { return i.validator() != "" }

// contentRange reads "bytes 0-99/1000". It is not ok when the size is unknown.
func contentRange(resp *http.Response) (start, size int64, ok bool) {
	text, found := strings.CutPrefix(resp.Header.Get("Content-Range"), "bytes ")
	between, total, slash := strings.Cut(text, "/")
	from, _, dash := strings.Cut(between, "-")
	start, err1 := strconv.ParseInt(from, 10, 64)
	size, err2 := strconv.ParseInt(total, 10, 64)
	return start, size, found && slash && dash && err1 == nil && err2 == nil && size > 0
}

func strongTag(resp *http.Response) string {
	if tag := resp.Header.Get("ETag"); strings.HasPrefix(tag, `"`) {
		return tag
	}
	return ""
}

func describe(resp *http.Response, link string) Info {
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return Info{
		Name:         nameOf(resp, link, kind),
		ContentType:  kind,
		ETag:         strongTag(resp),
		LastModified: resp.Header.Get("Last-Modified"),
	}
}

// Extensions for links that end without one, such as /download or /image.
var extensionOf = map[string]string{
	"text/html":                               ".html",
	"text/plain":                              ".txt",
	"text/csv":                                ".csv",
	"application/json":                        ".json",
	"application/pdf":                         ".pdf",
	"application/zip":                         ".zip",
	"application/x-zip-compressed":            ".zip",
	"application/gzip":                        ".gz",
	"application/x-7z-compressed":             ".7z",
	"application/vnd.android.package-archive": ".apk",
	"image/jpeg":                              ".jpg",
	"image/png":                               ".png",
	"image/gif":                               ".gif",
	"image/webp":                              ".webp",
	"image/svg+xml":                           ".svg",
	"audio/mpeg":                              ".mp3",
	"audio/mp4":                               ".m4a",
	"audio/flac":                              ".flac",
	"audio/ogg":                               ".ogg",
	"video/mp4":                               ".mp4",
	"video/webm":                              ".webm",
	"video/quicktime":                         ".mov",
}

// Some servers forget the quotes around a name with spaces.
var looseName = regexp.MustCompile(`(?i)filename="?([^";]+)`)

// nameOf takes the name the server gives. Otherwise it takes one from the link,
// or from the link it was sent on to.
func nameOf(resp *http.Response, link, contentType string) string {
	disposition := resp.Header.Get("Content-Disposition")
	_, params, err := mime.ParseMediaType(disposition)
	name := params["filename"]
	if loose := looseName.FindStringSubmatch(disposition); err != nil && loose != nil {
		name = strings.TrimSpace(loose[1])
	}
	if name != "" {
		if decoded, err := new(mime.WordDecoder).DecodeHeader(name); err == nil {
			name = decoded
		}
		return name
	}
	links := []*url.URL{resp.Request.URL}
	if first, err := url.Parse(link); err == nil {
		links = append([]*url.URL{first}, links...)
	}
	for _, link := range links {
		last := path.Base(link.Path)
		if last == "." || last == "/" {
			last = ""
		}
		if path.Ext(last) != "" {
			return last
		}
		if name == "" {
			name = last
		}
	}
	if name == "" {
		name = resp.Request.URL.Hostname()
	}
	return name + extensionOf[contentType]
}
