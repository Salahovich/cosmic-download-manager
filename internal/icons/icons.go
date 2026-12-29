// Package icons gets the small icons of websites, and keeps them on disk.
package icons

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/publicsuffix"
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

// fetch also tells whether any server answered.
func (s *Store) fetch(ctx context.Context, link *url.URL) (icon []byte, answered bool) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, siteTime)
	defer cancel()
	for _, site := range sitesOf(link) {
		icon, there := s.fromSite(ctx, site)
		answered = answered || there
		if icon != nil {
			return icon, true
		}
	}
	return nil, answered
}

// sitesOf begins with the server of the link. Servers that only hold files
// often have no icon, but the website they belong to does.
func sitesOf(link *url.URL) []string {
	sites := []string{link.Scheme + "://" + link.Host + "/"}
	main, err := publicsuffix.EffectiveTLDPlusOne(link.Hostname())
	if err == nil && main != link.Hostname() {
		sites = append(sites, "https://"+main+"/")
	}
	return sites
}

func (s *Store) fromSite(ctx context.Context, site string) (icon []byte, answered bool) {
	page, from, err := s.get(ctx, site, largestPage)
	var links []string
	if err == nil {
		links = iconsIn(page, from)
	} else {
		var refused refusal
		if !errors.As(err, &refused) {
			return nil, false
		}
		if from, err = url.Parse(site); err != nil {
			return nil, false
		}
	}
	links = append(links[:min(len(links), tries)], from.ResolveReference(&url.URL{Path: "/favicon.ico"}).String())
	for _, link := range links {
		if icon, _, err := s.get(ctx, link, largestIcon+1); err == nil && len(icon) <= largestIcon && kindOf(icon) != "" {
			return icon, true
		}
	}
	return nil, true
}

// refusal is an answer that is not a page.
type refusal int

func (r refusal) Error() string { return "the server answered " + strconv.Itoa(int(r)) }

// get reads at most so many bytes, and tells where they came from in the end.
func (s *Store) get(ctx context.Context, link string, most int64) ([]byte, *url.URL, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("User-Agent", userAgent)
	answer, err := s.http.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, nil, refusal(answer.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(answer.Body, most))
	return body, answer.Request.URL, err
}

// iconsIn finds the icons that a page names, the most fitting one first.
func iconsIn(page []byte, from *url.URL) []string {
	type icon struct {
		link  string
		worse int
	}
	var icons []icon
	reader := html.NewTokenizer(bytes.NewReader(page))
	for {
		kind := reader.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := reader.Token()
		if tag.DataAtom == atom.Body {
			break
		}
		if tag.DataAtom != atom.Link {
			continue
		}
		about := map[string]string{}
		for _, attribute := range tag.Attr {
			about[attribute.Key] = attribute.Val
		}
		rel := strings.Fields(strings.ToLower(about["rel"]))
		apple := slices.Contains(rel, "apple-touch-icon")
		if !apple && !slices.Contains(rel, "icon") {
			continue
		}
		link, err := from.Parse(strings.TrimSpace(about["href"]))
		if err != nil || (link.Scheme != "https" && link.Scheme != from.Scheme) {
			continue
		}
		worse := misfit(about["sizes"], strings.Contains(about["type"], "svg") || strings.HasSuffix(link.Path, ".svg"))
		if apple {
			// These are made for a phone, with a background of their own.
			worse += 1000
		}
		icons = append(icons, icon{link.String(), worse})
	}
	slices.SortStableFunc(icons, func(a, b icon) int { return cmp.Compare(a.worse, b.worse) })
	links := make([]string, len(icons))
	for i, icon := range icons {
		links[i] = icon.link
	}
	return links
}

// misfit is 0 for an icon of the best size, and grows faster for smaller ones, which look blurred.
func misfit(sizes string, vector bool) int {
	if vector || strings.EqualFold(sizes, "any") {
		return 1
	}
	best := 500
	for _, size := range strings.Fields(strings.ToLower(sizes)) {
		width, _, _ := strings.Cut(size, "x")
		pixels, err := strconv.Atoi(width)
		if err != nil {
			continue
		}
		off := pixels - bestSize
		if off < 0 {
			off *= -20
		}
		best = min(best, off)
	}
	return best
}
