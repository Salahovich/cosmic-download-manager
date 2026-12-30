// Package fetch downloads one file at a time from an HTTP server, over as many
// connections as help. It knows nothing about the queue or the interface.
package fetch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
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
