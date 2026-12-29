package grab

import (
	"bufio"
	"bytes"
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	// MostFiles is how many somebody can sensibly choose from.
	MostFiles = 5000
	// together is how many pages are read at the same time. A website is not a download server.
	together    = 6
	largestPage = 16 << 20
	pageTime    = 30 * time.Second
	// mostPages is for each depth.
	mostLinked = 300
	mostWhole  = 2000
)

// How far to look.
const (
	ThisPage     = "page"
	LinkedPages  = "linked"
	WholeWebsite = "site"
)

// A page can offer these as links, and to follow them would change something.
var risky = regexp.MustCompile(`(?i)(log|sign)[-_]?(out|off)|unsubscribe|[/?&=_-](delete|remove)\b`)

// Options say where to look.
type Options struct {
	Link  string
	Depth string
	// Progress tells how many pages were read, and how many files are known.
	Progress func(pages, files int)
	// Found is called for every file with the page it is on.
	Found func(link, page string)
}

type answer struct {
	page
	from *url.URL
	// file is set when it was no page after all.
	file *fetch.Info
	err  error
}

// Find looks for files, page by page. When the context ends, it returns what it
// has. It only fails when the first page does.
func Find(ctx context.Context, client *fetch.Client, options Options) (model.SiteFiles, error) {
	result := model.SiteFiles{Files: []model.SiteFile{}}
	most := 1
	switch options.Depth {
	case LinkedPages:
		most = mostLinked
	case WholeWebsite:
		most = mostWhole
	}
	first := ask(ctx, client, options.Link)
	if ctx.Err() != nil {
		return result, nil
	}
	if first.err != nil {
		return result, first.err
	}
	result.Title = first.title
	home := first.from
	var rules robots
	if most > 1 {
		rules = readRobots(ctx, client, home)
	}

	seen := map[string]bool{options.Link: true, home.String(): true}
	known := map[string]bool{}
	next := []string{}
	add := func(link string, kind model.Kind, name, from string) {
		if known[link] {
			return
		}
		if len(result.Files) == MostFiles {
			result.More = true
			return
		}
		known[link] = true
		if name == "" {
			name = model.NameFromLink(link)
		}
		result.Files = append(result.Files, model.SiteFile{URL: link, Name: name, Kind: kind})
		options.Found(link, from)
	}
	digest := func(link string, a answer) {
		if a.err != nil {
			return
		}
		if a.file != nil {
			add(link, model.KindOf(a.file.Name), a.file.Name, home.String())
			return
		}
		result.Pages++
		for _, file := range a.files {
			add(file.link, file.kind, file.name, a.from.String())
		}
		for _, link := range a.links {
			if seen[link] || !sameSite(link, home) || risky.MatchString(link) {
				continue
			}
			seen[link] = true
			if !rules.allow(link) {
				result.Private++
				continue
			}
			next = append(next, link)
		}
	}
	digest(options.Link, first)
	options.Progress(result.Pages, len(result.Files))

	asked := 1
	for depth := 1; len(next) > 0 && most > 1 && (options.Depth == WholeWebsite || depth == 1); depth++ {
		level := next
		next = nil
		for len(level) > 0 && ctx.Err() == nil && len(result.Files) < MostFiles {
			if asked >= most {
				result.More = true
				return result, nil
			}
			batch := level[:min(len(level), together, most-asked)]
			level = level[len(batch):]
			asked += len(batch)
			answers := make([]answer, len(batch))
			var reading sync.WaitGroup
			for at, link := range batch {
				reading.Go(func() { answers[at] = ask(ctx, client, link) })
			}
			reading.Wait()
			for at, a := range answers {
				if a.from != nil && a.file == nil && !sameSite(a.from.String(), home) {
					// It was sent on to another website.
					continue
				}
				digest(batch[at], a)
			}
			options.Progress(result.Pages, len(result.Files))
		}
	}
	return result, nil
}

func ask(ctx context.Context, client *fetch.Client, link string) answer {
	ctx, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	text, from, info, err := client.Page(ctx, link, largestPage)
	if err != nil {
		return answer{err: err}
	}
	parsed, err := url.Parse(from)
	if err != nil {
		return answer{err: err}
	}
	if text == nil {
		return answer{file: &info, from: parsed}
	}
	return answer{page: read(text, info.ContentType, parsed), from: parsed}
}

func sameSite(link string, home *url.URL) bool {
	parsed, err := url.Parse(link)
	bare := func(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }
	return err == nil && bare(parsed.Host) == bare(home.Host)
}

// robots are the parts of a website that programs should leave alone.
type robots struct{ rules []rule }

type rule struct {
	path  *regexp.Regexp
	size  int
	allow bool
}

func readRobots(ctx context.Context, client *fetch.Client, home *url.URL) robots {
	ctx, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	text, _, err := client.Get(ctx, home.Scheme+"://"+home.Host+"/robots.txt", nil)
	if err != nil {
		// Most websites have none.
		return robots{}
	}
	return parseRobots(text)
}

func parseRobots(text []byte) robots {
	var r robots
	// Several names can stand above the same rules.
	ours, names := false, false
	lines := bufio.NewScanner(bytes.NewReader(text))
	for lines.Scan() {
		line, _, _ := strings.Cut(lines.Text(), "#")
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch key = strings.ToLower(strings.TrimSpace(key)); key {
		case "user-agent":
			if !names {
				ours = false
			}
			names = true
			ours = ours || value == "*" || strings.EqualFold(value, "cosmic")
		case "allow", "disallow":
			names = false
			if !ours || value == "" {
				continue
			}
			pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(value), `\*`, ".*")
			if strings.HasSuffix(value, "$") {
				pattern = strings.TrimSuffix(pattern, `\$`) + "$"
			}
			if compiled, err := regexp.Compile(pattern); err == nil {
				r.rules = append(r.rules, rule{compiled, len(value), key == "allow"})
			}
		}
	}
	return r
}

// allow goes by the longest rule that fits.
func (r robots) allow(link string) bool {
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	longest, allowed := -1, true
	for _, one := range r.rules {
		if (one.size > longest || one.size == longest && one.allow) && one.path.MatchString(parsed.RequestURI()) {
			longest, allowed = one.size, one.allow
		}
	}
	return allowed
}
