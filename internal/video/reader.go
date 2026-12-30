package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

const (
	// More at once would look like an attack to a site.
	readings = 3
	readTime = 90 * time.Second
	// The addresses of the files expire, on most sites after some hours.
	freshFor = 20 * time.Minute
	// MostEntries is how many videos of a list are taken at once.
	MostEntries = 500
)

// ErrNoTools means that the person has to install the video tools first.
var ErrNoTools = &model.Failure{
	Message: "Cosmic needs its video tools for this link.",
	Advice:  "Set them up in Settings, Video sites, then try again.",
}

// Reader asks yt-dlp about pages.
type Reader struct {
	client *fetch.Client
	tools  *tools.Tools
	asking chan struct{}
	// SignIn is where to find the cookies of the person: "", "firefox" or a file.
	SignIn func() string
	// Environment has the proxy for yt-dlp. It can be nil.
	Environment func() []string

	mu    sync.Mutex
	pages map[string]reading
}

type reading struct {
	page *page
	at   time.Time
}

func NewReader(client *fetch.Client, tools *tools.Tools, signIn func() string) *Reader {
	return &Reader{client: client, tools: tools, SignIn: signIn, asking: make(chan struct{}, readings), pages: map[string]reading{}}
}

// Ready tells whether the video tools are there.
func (r *Reader) Ready() bool {
	_, ready := r.tools.Paths()
	return ready
}

// Inspect tells what is at a link before it is downloaded. Access is how a
// browser has asked for it, or nil.
func (r *Reader) Inspect(ctx context.Context, link string, access *model.Access) (model.LinkInfo, error) {
	found, _, err := r.read(ctx, link, access, freshFor)
	if err != nil {
		return model.LinkInfo{}, err
	}
	if len(found.Entries) == 0 {
		return found.describe(link), nil
	}
	info := model.LinkInfo{URL: link, Name: found.Title, Kind: model.Video, Video: true, Entries: []model.LinkInfo{}}
	info.Total = max(found.Count, len(found.Entries))
	for index, entry := range found.Entries {
		if entry == nil {
			continue
		}
		own := withItem(link, index+1)
		if entry.isLink() {
			own = entry.URL
		}
		if parsed, err := url.Parse(own); err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" {
			continue
		}
		one := entry.describe(own)
		if !entry.isLink() && len(found.Entries) > 1 {
			one.Name = fmt.Sprintf("%s %d", one.Name, index+1)
		}
		info.Entries = append(info.Entries, one)
	}
	if len(info.Entries) == 0 {
		return model.LinkInfo{}, failure("Cosmic found no video at this link on %s.", "The list may be empty or private.", siteOf(link))
	}
	return info, nil
}

func (p *page) isLink() bool { return p.Type == "url" || p.Type == "url_transparent" }

func (p *page) describe(link string) model.LinkInfo {
	info := model.LinkInfo{
		URL: link, Name: p.name(), Kind: model.Video, Resumable: true,
		Video: true, Seconds: p.Duration, Qualities: p.qualities(),
	}
	if len(p.Formats) > 0 && len(p.pictures()) == 0 {
		info.Kind = model.Audio
	}
	return info
}

func (p *page) name() string {
	// Long posts end with dots, which would look odd before an extension.
	if title := strings.TrimRight(strings.TrimSpace(p.Title), ".… "); title != "" {
		return title
	}
	if p.ID != "" {
		return p.ID
	}
	return "video"
}

// read asks yt-dlp, unless it answered the same question a moment ago. It also
// tells when the answer was given.
func (r *Reader) read(ctx context.Context, link string, access *model.Access, notOlder time.Duration) (*page, time.Time, error) {
	r.mu.Lock()
	known, ok := r.pages[link]
	r.mu.Unlock()
	if ok && time.Since(known.at) < notOlder {
		return known.page, known.at, nil
	}
	paths, ready := r.tools.Paths()
	if !ready {
		return nil, time.Time{}, ErrNoTools
	}
	select {
	case r.asking <- struct{}{}:
		defer func() { <-r.asking }()
	case <-ctx.Done():
		return nil, time.Time{}, context.Cause(ctx)
	}
	found, err := r.ask(ctx, paths, link, access)
	if err != nil {
		return nil, time.Time{}, err
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for old, reading := range r.pages {
		if now.Sub(reading.at) > freshFor {
			delete(r.pages, old)
		}
	}
	r.pages[link] = reading{found, now}
	return found, now, nil
}

func (r *Reader) ask(ctx context.Context, paths tools.Paths, link string, access *model.Access) (*page, error) {
	ctx, cancel := context.WithTimeout(ctx, readTime)
	defer cancel()
	address, item := splitItem(link)
	for range 3 {
		arguments := []string{
			"--ignore-config", "--no-warnings", "--no-progress", "--encoding", "utf-8", "--socket-timeout", "20",
			"--no-playlist", "--flat-playlist", "--playlist-items", "1:" + strconv.Itoa(MostEntries),
			"--format-sort", order, "--dump-single-json",
		}
		if item > 0 {
			arguments = append(arguments, "--playlist-items", strconv.Itoa(item))
		}
		if paths.Deno != "" {
			arguments = append(arguments, "--js-runtimes", "deno:"+paths.Deno)
		}
		if paths.Cache != "" {
			arguments = append(arguments, "--cache-dir", paths.Cache)
		}
		signedIn, forget := r.signedIn(link, access)
		arguments = append(arguments, signedIn...)
		var environment []string
		if r.Environment != nil {
			environment = r.Environment()
		}
		text, err := tools.RunWith(ctx, environment, paths.YtDlp, append(arguments, "--", address)...)
		forget()
		if err != nil {
			return nil, explain(err, siteOf(link))
		}
		found := &page{}
		if err := json.Unmarshal(text, found); err != nil {
			log.Println("could not understand yt-dlp:", err)
			return nil, failure("Cosmic could not read this page on %s.", "Update the video tools in Settings, Video sites, then try again.", siteOf(link))
		}
		if len(found.Entries) != 1 || found.Entries[0] == nil {
			return found, found.check(link)
		}
		// A list of one is just a video.
		found = found.Entries[0]
		if !found.isLink() {
			return found, found.check(link)
		}
		address, item = found.URL, 0
	}
	return nil, errors.New("this page only leads to other pages")
}

// check refuses what cannot be downloaded.
func (p *page) check(link string) error {
	switch {
	case len(p.Entries) > 0:
		return nil
	case p.IsLive || p.LiveStatus == "is_live" || p.LiveStatus == "is_upcoming":
		return failure("This is a live stream on %s.", "Cosmic can download it when it is over.", siteOf(link))
	}
	if picture, sound := p.choose(Best); picture == nil && sound == nil {
		for _, f := range p.Formats {
			if f.DRM == true {
				return failure("%s protects this video against copying.", "Cosmic cannot download it, and no update will change that.", siteOf(link))
			}
		}
		return failure("Cosmic found no video at this link on %s.", "Open the video itself, then copy its link.", siteOf(link))
	}
	return nil
}

// signedIn makes yt-dlp ask like the browser that sent the link. The known sites
// have their own setting for that, because some block accounts that download.
func (r *Reader) signedIn(link string, access *model.Access) (arguments []string, forget func()) {
	nothing := func() {}
	var text []byte
	if access != nil && !access.Empty() && !IsPage(link) {
		arguments = headersOf(link, access)
		if len(access.Cookies) == 0 {
			return arguments, nothing
		}
		text = cookieFile(access.Cookies)
	} else {
		switch from := r.SignIn(); from {
		case "":
			return nil, nothing
		case "firefox":
			return []string{"--cookies-from-browser", "firefox"}, nothing
		default:
			var err error
			if text, err = os.ReadFile(from); err != nil {
				log.Println("could not read the file with cookies:", err)
				return nil, nothing
			}
		}
	}
	file, forget, err := lend(text)
	if err != nil {
		log.Println("could not copy the cookies:", err)
		return arguments, nothing
	}
	return append(arguments, "--cookies", file), forget
}

func hostOf(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}
	return strings.ToLower(parsed.Hostname())
}
