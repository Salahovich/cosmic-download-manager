// Package grab finds the files on the pages of a website.
package grab

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// found is one file on a page.
type found struct {
	link string
	kind model.Kind
	// name is what the page calls it, or empty.
	name string
}

// page is what there is on one page.
type page struct {
	title string
	files []found
	// links lead to what is probably another page.
	links []string
}

// Endings of pages that are made when somebody asks for them. The lists of
// model.KindOf only have files.
var pageEnding = regexp.MustCompile(`(?i)^\.(x?html?|php\d?|phtml|aspx?|jspx?|cgi|do|cfm)$`)

// about is a page about a file, as Wikipedia has them: /wiki/File:Moon.jpg.
var about = regexp.MustCompile(`/[^/?:]+:[^/?]+\.\w+$`)

// background is a picture in a style.
var background = regexp.MustCompile(`url\(\s*(?:"([^"]+)"|'([^']+)'|([^"')\s]+))\s*\)`)

// Pages load many pictures only when they come into view, and note them in one of these until then.
var later = []string{"data-src", "data-original", "data-lazy-src", "data-full", "data-large"}

func read(text []byte, contentType string, from *url.URL) page {
	var p page
	reader, err := charset.NewReader(bytes.NewReader(text), contentType)
	if err != nil {
		return p
	}
	base := from
	resolve := func(link string) string {
		target, err := base.Parse(strings.TrimSpace(link))
		if link = strings.TrimSpace(link); link == "" || strings.HasPrefix(link, "#") || err != nil || target.Host == "" || target.Scheme != "http" && target.Scheme != "https" {
			return ""
		}
		target.Fragment, target.RawFragment = "", ""
		target.Host = strings.ToLower(target.Host)
		if target.Path == "" {
			target.Path = "/"
		}
		return target.String()
	}
	take := func(link string, kind model.Kind, name string) {
		if link = resolve(link); link == "" {
			return
		}
		if own := kindOf(link); own != model.Other {
			kind = own
		}
		p.files = append(p.files, found{link, kind, name})
	}
	pictures := func(tag html.Token) {
		if tiny(tag) {
			return
		}
		link := largest(attribute(tag, "srcset"))
		if link == "" {
			link = largest(attribute(tag, "data-srcset"))
		}
		for _, name := range later {
			if link == "" {
				link = attribute(tag, name)
			}
		}
		if link == "" {
			link = attribute(tag, "src")
		}
		take(link, "image", "")
	}

	tokens := html.NewTokenizer(reader)
	// full is true inside of a link to a picture, which then only shows a small one.
	full, inTitle, based := false, false, false
	// media is what the sources belong to.
	media := model.Other
	// drawn is true when a picture with several sources has given one.
	drawn := false
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			return p
		}
		tag := tokens.Token()
		switch kind {
		case html.TextToken:
			if inTitle && p.title == "" {
				p.title = strings.Join(strings.Fields(tag.Data), " ")
			}
			continue
		case html.EndTagToken:
			switch tag.DataAtom {
			case atom.A:
				full = false
			case atom.Title:
				inTitle = false
			case atom.Video, atom.Audio, atom.Picture:
				media = model.Other
			}
			continue
		case html.StartTagToken, html.SelfClosingTagToken:
		default:
			continue
		}

		if style := attribute(tag, "style"); strings.Contains(style, "url(") {
			for _, match := range background.FindAllStringSubmatch(style, -1) {
				take(match[1]+match[2]+match[3], "image", "")
			}
		}
		switch tag.DataAtom {
		case atom.Base:
			if target, err := from.Parse(attribute(tag, "href")); !based && err == nil && target.Host != "" {
				base, based = target, true
			}
		case atom.Title:
			inTitle = kind == html.StartTagToken
		case atom.A, atom.Area:
			link := resolve(attribute(tag, "href"))
			if link == "" {
				break
			}
			name, forced := lookUp(tag, "download")
			if about.MatchString(link) {
				p.links = append(p.links, link)
			} else if own := kindOf(link); own != model.Other || forced {
				full = own == "image"
				p.files = append(p.files, found{link, own, name})
			} else if leadsOn(link) {
				p.links = append(p.links, link)
			}
		case atom.Img:
			if !full && !(media == "image" && drawn) {
				pictures(tag)
			}
		case atom.Picture:
			media, drawn = "image", false
		case atom.Video, atom.Audio:
			media = model.Kind(tag.Data)
			take(attribute(tag, "src"), media, "")
			if kind == html.SelfClosingTagToken {
				media = model.Other
			}
		case atom.Source:
			switch media {
			case model.Video, model.Audio:
				take(attribute(tag, "src"), media, "")
			case "image":
				// The first one is the best, and the rest are for other screens.
				if !full && !drawn {
					pictures(tag)
				}
				drawn = true
			}
		case atom.Embed:
			if link := attribute(tag, "src"); kindOf(resolve(link)) != model.Other {
				take(link, model.Other, "")
			}
		case atom.Object:
			if link := attribute(tag, "data"); kindOf(resolve(link)) != model.Other {
				take(link, model.Other, "")
			}
		case atom.Meta:
			switch attribute(tag, "property") {
			case "og:image", "og:image:url", "og:image:secure_url":
				take(attribute(tag, "content"), "image", "")
			case "og:audio":
				take(attribute(tag, "content"), model.Audio, "")
			}
		}
	}
}

// kindOf goes by the ending, and is Other for a page.
func kindOf(link string) model.Kind {
	parsed, err := url.Parse(link)
	if err != nil {
		return model.Other
	}
	return model.KindOf(path.Base(parsed.Path))
}

// leadsOn is true for what can be a page. Another ending belongs to some other file.
func leadsOn(link string) bool {
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	ending := path.Ext(parsed.Path)
	return ending == "" || len(ending) > 6 || pageEnding.MatchString(ending)
}

func lookUp(tag html.Token, name string) (string, bool) {
	at := slices.IndexFunc(tag.Attr, func(a html.Attribute) bool { return a.Key == name })
	if at < 0 {
		return "", false
	}
	return tag.Attr[at].Val, true
}

func attribute(tag html.Token, name string) string {
	value, _ := lookUp(tag, name)
	return value
}

// tiny pictures count visitors.
func tiny(tag html.Token) bool {
	for _, side := range []string{"width", "height"} {
		if size, err := strconv.Atoi(attribute(tag, side)); err == nil && size <= 2 {
			return true
		}
	}
	return false
}

// largest reads "small.jpg 480w, large.jpg 2x".
func largest(set string) string {
	best, most := "", -1.0
	for set != "" {
		set = strings.TrimLeft(set, " \t\r\n\f,")
		end := strings.IndexAny(set, " \t\r\n\f")
		if end < 0 {
			end = len(set)
		}
		link := set[:end]
		set = set[end:]
		size := 1.0
		// A comma at the end of the address means that nothing else follows it.
		if bare := strings.TrimRight(link, ","); bare != link {
			link = bare
		} else {
			var about string
			about, set, _ = strings.Cut(set, ",")
			if about = strings.TrimSpace(about); about != "" {
				if number, err := strconv.ParseFloat(strings.TrimRight(about, "wxh"), 64); err == nil {
					size = number
				}
			}
		}
		if link != "" && size > most {
			best, most = link, size
		}
	}
	return best
}
