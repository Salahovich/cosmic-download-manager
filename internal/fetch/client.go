// Package fetch downloads one file at a time from an HTTP server, over as many
// connections as help. It knows nothing about the queue or the interface.
package fetch

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	userAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Cosmic/0.1"
	longestText = 32 << 20
)

var (
	ErrInsecure = errors.New("a protected link leads to an unprotected one")
	ErrStalled  = errors.New("the server stopped sending")
	// ErrChanging means that the file on the server is not the one we started with.
	ErrChanging = errors.New("the file on the server has changed")
)

// StatusError is an answer that is not a file.
type StatusError struct {
	Code int
	// RetryAfter is how long the server asks to wait, or 0.
	RetryAfter time.Duration
}

func (e *StatusError) Error() string { return "the server answered " + strconv.Itoa(e.Code) }

func (e *StatusError) busy() bool {
	return e.Code == http.StatusTooManyRequests || e.Code == http.StatusServiceUnavailable
}

// lasting tells that asking again gives the same answer.
func (e *StatusError) lasting() bool {
	return e.Code < 500 && e.Code != http.StatusTooManyRequests && e.Code != http.StatusRequestTimeout
}

// ProxyError is an answer from the proxy instead of the server.
type ProxyError struct{ Code int }

func (e *ProxyError) Error() string { return "the proxy answered " + strconv.Itoa(e.Code) }

// ErrUnreachable is for other packages that could not reach a server.
var ErrUnreachable = errors.New("the server could not be reached")

// Unreachable tells whether an error can come from a missing connection to the
// internet, and not from the server, the disk or the person.
func Unreachable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrUnreachable) {
		return true
	}
	var status *StatusError
	var proxy *ProxyError
	var write *WriteError
	var certificate *tls.CertificateVerificationError
	var failure *model.Failure
	return !errors.As(err, &status) && !errors.As(err, &proxy) && !errors.As(err, &write) && !errors.As(err, &certificate) &&
		!errors.As(err, &failure) && !errors.Is(err, ErrInsecure) && !errors.Is(err, ErrChanging)
}

// IsAnswer tells whether an error is about the server or the way to it.
func IsAnswer(err error) bool {
	var status *StatusError
	var proxy *ProxyError
	var network net.Error
	return errors.As(err, &status) || errors.As(err, &proxy) || errors.As(err, &network) || errors.Is(err, ErrChanging) || errors.Is(err, ErrStalled)
}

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

type Client struct {
	http *http.Client
	// stall is how long a connection may send nothing.
	stall time.Duration
	// header goes with every request.
	header http.Header
	way    *way
}

// way is how to reach the internet. All clients that come from one share it.
type way struct {
	proxy   atomic.Pointer[func(*http.Request) (*url.URL, error)]
	offline atomic.Pointer[func() bool]
}

// SetProxy changes the way for all connections from now on.
func (c *Client) SetProxy(choose func(*http.Request) (*url.URL, error)) {
	c.way.proxy.Store(&choose)
	c.http.CloseIdleConnections()
}

// SetOffline tells how to find out that there is no internet. More tries are
// then a waste, and a download gives up at once.
func (c *Client) SetOffline(offline func() bool) { c.way.offline.Store(&offline) }

func (c *Client) hopeless(err error) bool {
	offline := c.way.offline.Load()
	return offline != nil && Unreachable(err) && (*offline)()
}

func NewClient() *Client {
	// HTTP/2 would put all parts on one connection, and they would share its speed.
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	cookies, _ := cookiejar.New(nil)
	way := &way{}
	return &Client{stall: stallTime, way: way, http: &http.Client{
		Jar: cookies,
		Transport: &http.Transport{
			Proxy: func(request *http.Request) (*url.URL, error) {
				if choose := way.proxy.Load(); choose != nil {
					return (*choose)(request)
				}
				return http.ProxyFromEnvironment(request)
			},
			OnProxyConnectResponse: func(_ context.Context, _ *url.URL, _ *http.Request, answer *http.Response) error {
				if answer.StatusCode != http.StatusOK {
					return &ProxyError{answer.StatusCode}
				}
				return nil
			},
			Protocols:             protocols,
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: stallTime,
			// Compressed answers have other sizes and offsets than the file.
			DisableCompression:  true,
			MaxIdleConnsPerHost: MaxConnections,
			IdleConnTimeout:     30 * time.Second,
			ReadBufferSize:      64 << 10,
		},
		CheckRedirect: func(next *http.Request, before []*http.Request) error {
			if len(before) >= 10 {
				return errors.New("too many redirects")
			}
			if next.URL.Scheme != "https" && before[len(before)-1].URL.Scheme == "https" {
				return ErrInsecure
			}
			return nil
		},
	}}
}

// As returns a client that asks like a browser would. It has cookies of its own,
// and each goes only to the website it belongs to, also after a redirect.
func (c *Client) As(access *model.Access) *Client {
	if access == nil {
		return c
	}
	jar, _ := cookiejar.New(nil)
	for _, cookie := range access.Cookies {
		domain := strings.TrimPrefix(cookie.Domain, ".")
		from := &url.URL{Scheme: "https", Host: domain, Path: cmp.Or(cookie.Path, "/")}
		set := &http.Cookie{Name: cookie.Name, Value: cookie.Value, Path: from.Path, Secure: cookie.Secure}
		if !cookie.HostOnly {
			set.Domain = domain
		}
		jar.SetCookies(from, []*http.Cookie{set})
	}
	own := *c.http
	own.Jar = jar
	header := http.Header{}
	if access.Referrer != "" {
		header.Set("Referer", access.Referrer)
	}
	if access.Agent != "" {
		header.Set("User-Agent", access.Agent)
	}
	return &Client{http: &own, stall: c.stall, header: header, way: c.way}
}

// source is where a file comes from.
type source struct {
	link string
	// header goes with every request, for servers that only answer their own page.
	header http.Header
	// most is the largest range to ask for at once. 0 means any.
	most int64
}

// Inspect asks about a link without downloading it.
func (c *Client) Inspect(ctx context.Context, link string) (Info, error) {
	resp, info, err := c.open(ctx, source{link: link}, true)
	if err == nil {
		resp.Body.Close()
	}
	return info, err
}

// Get reads a small text, such as a playlist, and the address it finally came from.
func (c *Client) Get(ctx context.Context, link string, header http.Header) (text []byte, from string, err error) {
	resp, err := c.get(ctx, source{link: link, header: header}, "", "")
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", statusError(resp)
	}
	stall := time.AfterFunc(c.stall, func() { resp.Body.Close() })
	defer stall.Stop()
	text, err = io.ReadAll(io.LimitReader(resp.Body, longestText+1))
	if len(text) > longestText {
		err = errors.New("this text is too long")
	}
	return text, resp.Request.URL.String(), err
}

// open starts at the first byte. HEAD would be cheaper, but many servers answer it wrongly.
func (c *Client) open(ctx context.Context, from source, ranges bool) (*http.Response, Info, error) {
	if ranges {
		wanted := "bytes=0-"
		if from.most > 0 {
			wanted += strconv.FormatInt(from.most-1, 10)
		}
		resp, err := c.get(ctx, from, wanted, "")
		if err != nil {
			return nil, Info{}, err
		}
		start, size, ok := contentRange(resp)
		if resp.StatusCode == http.StatusPartialContent && ok && start == 0 {
			info := describe(resp, from.link)
			info.Size, info.Resumable = size, true
			return resp, info, nil
		}
		odd := resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable
		if !odd {
			return whole(resp, from.link)
		}
		// An empty file, or a server that does not say how large it is.
		resp.Body.Close()
	}
	resp, err := c.get(ctx, from, "", "")
	if err != nil {
		return nil, Info{}, err
	}
	return whole(resp, from.link)
}

func whole(resp *http.Response, link string) (*http.Response, Info, error) {
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, Info{}, statusError(resp)
	}
	info := describe(resp, link)
	info.Size = resp.ContentLength
	return resp, info, nil
}

// part asks for the bytes from start up to end, and refuses anything else.
func (c *Client) part(ctx context.Context, from source, info Info, start, end int64) (*http.Response, error) {
	resp, err := c.get(ctx, from, fmt.Sprintf("bytes=%d-%d", start, end-1), info.validator())
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusPartialContent {
		first, size, ok := contentRange(resp)
		tag := strongTag(resp)
		if ok && first == start && size == info.Size && (tag == "" || info.ETag == "" || tag == info.ETag) {
			return resp, nil
		}
		err = ErrChanging
	} else if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		err = ErrChanging
	} else {
		err = statusError(resp)
	}
	resp.Body.Close()
	return nil, err
}

func (c *Client) get(ctx context.Context, from source, bytes, ifRange string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from.link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	for _, header := range []http.Header{c.header, from.header} {
		for key, values := range header {
			req.Header[http.CanonicalHeaderKey(key)] = values
		}
	}
	req.Header.Set("Accept-Encoding", "identity")
	if bytes != "" {
		req.Header.Set("Range", bytes)
	}
	if ifRange != "" {
		req.Header.Set("If-Range", ifRange)
	}
	return c.http.Do(req)
}

func statusError(resp *http.Response) error {
	e := &StatusError{Code: resp.StatusCode}
	after := resp.Header.Get("Retry-After")
	if seconds, err := strconv.Atoi(after); err == nil {
		e.RetryAfter = time.Duration(max(0, seconds)) * time.Second
	} else if when, err := http.ParseTime(after); err == nil {
		e.RetryAfter = max(0, time.Until(when))
	}
	return e
}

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
