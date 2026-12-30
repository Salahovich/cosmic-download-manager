// Package icons gets the small icons of websites, and keeps them on disk.
package icons

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Cosmic/0.1"
	// Sites change their icons rarely, and one that has none may get one.
	keepIcon    = 60 * 24 * time.Hour
	keepNothing = 7 * 24 * time.Hour
	// siteTime is for everything about one site.
	siteTime    = 15 * time.Second
	largestPage = 512 << 10
	largestIcon = 256 << 10
	// tries is how many of the icons that a page names are asked for.
	tries = 3
	// bestSize is sharp in the places where icons are shown.
	bestSize = 32
)

// Store has the icons that were asked for so far.
type Store struct {
	folder string
	http   *http.Client
	slots  chan struct{}

	mu      sync.Mutex
	running map[string]chan struct{}
}

// New keeps the icons in the folder. The proxy can be nil.
func New(folder string, proxy func(*http.Request) (*url.URL, error)) *Store {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != nil {
		transport.Proxy = proxy
	}
	return &Store{
		folder:  folder,
		slots:   make(chan struct{}, 4),
		running: map[string]chan struct{}{},
		http: &http.Client{Transport: transport, CheckRedirect: func(next *http.Request, before []*http.Request) error {
			if len(before) >= 5 {
				return errors.New("too many redirects")
			}
			if next.URL.Scheme != "https" && before[len(before)-1].URL.Scheme == "https" {
				return errors.New("a protected page leads to an unprotected one")
			}
			return nil
		}},
	}
}

// Get returns the icon of the website that a link belongs to as a data address,
// or nothing when there is none. It only asks the site itself, and only when
// ask is true and the answer is not on disk.
func (s *Store) Get(ctx context.Context, link string, ask bool) string {
	site, err := url.Parse(link)
	if err != nil || !named(site) {
		return ""
	}
	site.Host = strings.ToLower(site.Host)
	key := site.Host
	file := filepath.Join(s.folder, name(key))
	for {
		if icon, known := read(file); known || !ask {
			return address(icon)
		}
		s.mu.Lock()
		other, busy := s.running[key]
		if !busy {
			done := make(chan struct{})
			s.running[key] = done
			s.mu.Unlock()
			icon, answered := s.fetch(ctx, site)
			// Without the internet nothing was learned.
			if answered {
				write(file, icon)
			}
			s.mu.Lock()
			delete(s.running, key)
			s.mu.Unlock()
			close(done)
			return address(icon)
		}
		s.mu.Unlock()
		select {
		case <-other:
		case <-ctx.Done():
			return ""
		}
	}
}

// named is false for addresses without a name of their own, such as a router at home.
func named(site *url.URL) bool {
	host := site.Hostname()
	return (site.Scheme == "http" || site.Scheme == "https") && strings.Contains(host, ".") && net.ParseIP(host) == nil
}

func name(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

// read tells whether the answer is known. An empty file stands for a site without an icon.
func read(file string) (icon []byte, known bool) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, false
	}
	keep := keepIcon
	if info.Size() == 0 {
		keep = keepNothing
	}
	if time.Since(info.ModTime()) > keep {
		return nil, false
	}
	icon, err = os.ReadFile(file)
	return icon, err == nil
}

// write may fail, because then the icon is only asked for again.
func write(file string, icon []byte) {
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	fresh, err := os.CreateTemp(filepath.Dir(file), "new-*")
	if err != nil {
		return
	}
	_, err = fresh.Write(icon)
	if errors.Join(err, fresh.Close()) != nil || os.Rename(fresh.Name(), file) != nil {
		os.Remove(fresh.Name())
	}
}

func address(icon []byte) string {
	kind := kindOf(icon)
	if kind == "" {
		return ""
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(icon)
}

// kindOf looks at the bytes, because many servers send a page instead of an icon.
func kindOf(icon []byte) string {
	kind := http.DetectContentType(icon)
	if strings.HasPrefix(kind, "image/") {
		return kind
	}
	start := icon[:min(len(icon), 1024)]
	if bytes.Contains(start, []byte("<svg")) && !bytes.Contains(bytes.ToLower(start), []byte("<html")) {
		return "image/svg+xml"
	}
	return ""
}
