package grab

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestReadsAPage(t *testing.T) {
	from, _ := url.Parse("https://a.com/trip/index.html?x=1")
	p := read([]byte(`<html><head><title> My
	 trip </title><meta property="og:image" content="/cover.jpg"></head><body style="background: url('bg.png')">
	<a href="full.JPG?w=1#top"><img src="small.jpg"></a> <img src="/a.png"> <img src="data:image/png;base64,AA"> <img src="count.gif" width=1>
	<img src="low.jpg" srcset="mid.jpg 480w, high,1.jpg 1200w"> <img data-src="lazy.webp" src="data:,"> <img src="/image?id=3&amp;b=2">
	<picture><source srcset="best.avif 2x, less.avif"><source srcset="other.webp"><img src="old.jpg"></picture> <picture><img src="alone.jpg"></picture>
	<video poster="p.jpg"><source src="film.mp4"><source src="film?type=webm"></video> <audio src="//b.org/song"></audio>
	<a href="report.pdf">x</a> <a href="/get/7" download="My notes.txt">y</a> <a href="next.html">n</a> <a href="/about/">z</a> <a href="style.css">s</a>
	<a href="/wiki/File:Moon.jpg">k</a> <a href="mailto:a@b.c">m</a> <a href="javascript:1">j</a> <a href="#end">e</a> <a href="http://[bad">b</a> <embed src="flash.swf"><embed src="book.pdf"></body>`), "text/html; charset=utf-8", from)
	if p.title != "My trip" {
		t.Errorf("got %q", p.title)
	}
	got := []string{}
	for _, file := range p.files {
		got = append(got, string(file.kind)+" "+strings.TrimPrefix(file.link, "https://a.com/")+file.name)
	}
	want := strings.Split("image cover.jpg|image trip/bg.png|image trip/full.JPG?w=1|image a.png|image trip/high,1.jpg|image trip/lazy.webp|image image?id=3&b=2|"+
		"image trip/best.avif|image trip/alone.jpg|video trip/film.mp4|video trip/film?type=webm|audio https://b.org/song|document trip/report.pdf|other get/7My notes.txt|document trip/book.pdf", "|")
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(p.links, []string{"https://a.com/trip/next.html", "https://a.com/about/", "https://a.com/wiki/File:Moon.jpg"}) {
		t.Errorf("got %v", p.links)
	}
}

func TestLargest(t *testing.T) {
	for set, want := range map[string]string{
		"": "", "a.jpg": "a.jpg", "a.jpg, b.jpg 2x": "b.jpg", "a.jpg 800w, b.jpg 400w,": "a.jpg", " a,b.jpg 1x , c 3x": "c", ",,": "", "a x, b 2x": "b",
	} {
		if got := largest(set); got != want {
			t.Errorf("%q: got %q, want %q", set, got, want)
		}
	}
}

func TestRobots(t *testing.T) {
	r := parseRobots([]byte("User-agent: Other\nDisallow: /\n\nUser-Agent: Bot\nuser-agent: *\nDisallow: /private # no\nAllow: /private/open\nDisallow: /*.php$\nDisallow:\n\nUser-agent: Last\nDisallow: /z"))
	for link, want := range map[string]bool{"/": true, "/private/a": false, "/private/open/a": true, "/a.php": false, "/a.php?x": true, "/z": true} {
		if r.allow("https://a.com"+link) != want {
			t.Errorf("%s: want %v", link, want)
		}
	}
}

// website has pages 0 to 40. Each leads to the next two, and has one file.
func website(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		var number int
		switch {
		case r.URL.Path == "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /secret")
		case r.URL.Path == "/away":
			http.Redirect(w, r, "http://localhost"+r.Host[strings.LastIndex(r.Host, ":"):]+"/elsewhere", http.StatusFound)
		case r.URL.Path == "/elsewhere":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<a href="/wrong.zip">f</a>`)
		case r.URL.Path == "/doc":
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `attachment; filename="Paper.pdf"`)
			fmt.Fprint(w, "%PDF")
		case r.URL.Path == "/broken":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			if _, err := fmt.Sscanf(r.URL.Path, "/%d", &number); err != nil || number > 40 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<title>Page %d</title><a href="/%d.zip">f</a><a href="/shared.zip">s</a><a href="/%d">a</a><a href="/%d#x">b</a>
				<a href="/logout">o</a><a href="/away">w</a><a href="/secret/1">p</a><a href="/doc">d</a><a href="/broken">q</a><a href="https://other.example/">r</a>`, number, number, number+1, number+2)
		}
	}))
	t.Cleanup(server.Close)
	return server, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(asked) }
}

func TestDepths(t *testing.T) {
	for depth, want := range map[string]struct{ pages, files int }{ThisPage: {1, 2}, LinkedPages: {3, 5}, WholeWebsite: {41, 43}} {
		server, asked := website(t)
		steps := 0
		result, err := Find(context.Background(), fetch.NewClient(), Options{
			Link: server.URL + "/0", Depth: depth, Progress: func(int, int) { steps++ }, Found: func(string, string) {},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.Pages != want.pages || len(result.Files) != want.files || result.Title != "Page 0" || result.More || steps == 0 {
			t.Errorf("%s: got %d pages, %d files: %+v", depth, result.Pages, len(result.Files), result)
		}
		paths := asked()
		slices.Sort(paths)
		if again := slices.Compact(slices.Clone(paths)); len(again) != len(paths) || slices.Contains(paths, "/logout") || slices.Contains(paths, "/secret/1") {
			t.Errorf("%s asked for %v", depth, paths)
		}
		paper := slices.ContainsFunc(result.Files, func(f model.SiteFile) bool { return f.Name == "Paper.pdf" && f.Kind == "document" })
		if depth != ThisPage && (result.Private != 1 || !paper) {
			t.Errorf("%s: got %+v", depth, result)
		}
	}
}

func TestStopsAndFails(t *testing.T) {
	server, _ := website(t)
	ctx, stop := context.WithCancel(context.Background())
	result, err := Find(ctx, fetch.NewClient(), Options{Link: server.URL + "/0", Depth: WholeWebsite, Found: func(string, string) {}, Progress: func(pages, _ int) {
		if pages > 5 {
			stop()
		}
	}})
	if err != nil || result.Pages < 5 || result.Pages > 20 {
		t.Errorf("got %d pages: %v", result.Pages, err)
	}
	if _, err := Find(context.Background(), fetch.NewClient(), Options{Link: server.URL + "/broken", Depth: ThisPage}); err == nil {
		t.Error("a broken page has files")
	}
}
