package icons

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/publicsuffix"
)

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
