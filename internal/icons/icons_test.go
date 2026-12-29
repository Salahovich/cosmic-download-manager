package icons

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	png = "\x89PNG\x0D\x0A\x1A\x0A and so on"
	svg = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`
)

// web answers instead of the internet, and notes what was asked for.
type web struct {
	pages map[string]string
	mu    sync.Mutex
	asked []string
	off   bool
}

func (w *web) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	w.asked = append(w.asked, r.URL.String())
	w.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	if w.off {
		return nil, errors.New("no internet")
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	answer := &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: http.NoBody, Request: r}
	page, there := w.pages[r.URL.String()]
	if to, moved := strings.CutPrefix(page, "-> "); moved {
		answer.StatusCode = http.StatusFound
		answer.Header.Set("Location", to)
	} else if there {
		answer.StatusCode, answer.Body = http.StatusOK, io.NopCloser(strings.NewReader(page))
	}
	return answer, nil
}

func open(t *testing.T, pages map[string]string) (*Store, *web) {
	w := &web{pages: pages}
	s := New(t.TempDir(), nil)
	s.http.Transport = w
	return s, w
}

func TestGet(t *testing.T) {
	for name, test := range map[string]struct {
		pages map[string]string
		link  string
		kind  string
	}{
		"named by the page": {map[string]string{
			"https://a.example.com/":            `<head><link rel="shortcut icon" href="small.ico" sizes="16x16"><LINK REL=icon sizes="32x32" href="/i/mid.png"></head>`,
			"https://a.example.com/i/mid.png":   png,
			"https://a.example.com/favicon.ico": svg,
		}, "https://a.example.com/x/file.zip", "image/png"},
		"favicon.ico": {map[string]string{
			"https://a.example.com/":            "<p>Files",
			"https://a.example.com/favicon.ico": "\x00\x00\x01\x00 icon",
		}, "https://a.example.com/file.zip", "image/x-icon"},
		"the main site": {map[string]string{
			"https://example.co.uk/":                "-> https://www.example.co.uk/en/",
			"https://www.example.co.uk/en/":         `<link rel="icon" href="logo.svg">`,
			"https://www.example.co.uk/en/logo.svg": svg,
		}, "https://cdn7.files.example.co.uk/file.zip", "image/svg+xml"},
		"a page instead of an icon": {map[string]string{
			"https://a.example.com/":            "",
			"https://a.example.com/favicon.ico": "<html><svg></svg></html>",
		}, "https://a.example.com/file.zip", ""},
		"too large": {map[string]string{
			"https://a.example.com/favicon.ico": png + strings.Repeat("x", largestIcon),
		}, "https://a.example.com/file.zip", ""},
		"not to an unprotected page": {map[string]string{
			"https://a.example.com/favicon.ico": "-> http://a.example.com/favicon.ico",
			"http://a.example.com/favicon.ico":  png,
		}, "https://a.example.com/file.zip", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := open(t, test.pages)
			got := s.Get(context.Background(), test.link, true)
			if test.kind == "" && got != "" || test.kind != "" && !strings.HasPrefix(got, "data:"+test.kind+";base64,") {
				t.Errorf("got %.60q, want %q", got, test.kind)
			}
		})
	}
}

func TestAsksOnce(t *testing.T) {
	s, w := open(t, map[string]string{"https://a.example.com/favicon.ico": png})
	ctx := context.Background()
	if got := s.Get(ctx, "https://a.example.com/1", false); got != "" || len(w.asked) != 0 {
		t.Fatalf("asked without permission: %q, %v", got, w.asked)
	}
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if s.Get(ctx, "https://A.example.com/1", true) == "" {
				t.Error("no icon")
			}
		})
	}
	group.Wait()
	if len(w.asked) != 2 {
		t.Errorf("asked %v", w.asked)
	}
	// What is on disk is there after a restart, also for a site without an icon.
	s.Get(ctx, "https://none.example.org/1", true)
	asked := len(w.asked)
	again := New(s.folder, nil)
	again.http.Transport = w
	if again.Get(ctx, "https://a.example.com/2", false) == "" || again.Get(ctx, "https://none.example.org/2", true) != "" {
		t.Error("forgot what it knew")
	}
	if len(w.asked) != asked {
		t.Errorf("asked again: %v", w.asked[asked:])
	}
	// After some time it asks again.
	old := time.Now().Add(-keepNothing - time.Hour)
	if err := os.Chtimes(filepath.Join(s.folder, name("none.example.org")), old, old); err != nil {
		t.Fatal(err)
	}
	again.Get(ctx, "https://none.example.org/2", true)
	if len(w.asked) == asked {
		t.Error("never asks again")
	}
}

func TestOnlyNamedSites(t *testing.T) {
	s, w := open(t, nil)
	for _, link := range []string{"http://192.168.1.1/a", "http://[::1]:80/a", "http://localhost:8080/a", "file:///C:/a.b", "ftp://a.example.com/", "%"} {
		s.Get(context.Background(), link, true)
	}
	if len(w.asked) != 0 {
		t.Errorf("asked %v", w.asked)
	}
}

func TestWithoutInternetNothingIsKept(t *testing.T) {
	s, w := open(t, map[string]string{"https://a.example.com/favicon.ico": png})
	w.off = true
	s.Get(context.Background(), "https://a.example.com/1", true)
	w.off = false
	if got := s.Get(context.Background(), "https://a.example.com/1", true); got == "" {
		t.Errorf("kept the empty answer, asked %v", w.asked)
	}
}

func TestCancelledIsNotKept(t *testing.T) {
	s, w := open(t, map[string]string{"https://a.example.com/favicon.ico": png})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.Get(ctx, "https://a.example.com/1", true)
	if got := s.Get(context.Background(), "https://a.example.com/1", true); got == "" {
		t.Errorf("kept the empty answer, asked %v", w.asked)
	}
}

func TestIconsIn(t *testing.T) {
	from, _ := url.Parse("https://a.example.com/en/")
	page := `<link rel="apple-touch-icon" href="/apple.png" sizes="180x180"><link rel="icon" href="16.png" sizes="16x16">
		<link rel="icon" href="//cdn.example.com/192.png" sizes="192x192"><link rel="icon" href="none.png"><link rel="mask-icon" href="mask.svg">
		<link rel="icon" href="http://a.example.com/open.png"><link rel="icon" href="48.png" sizes="16x16 48x48"><body><link rel="icon" href="late.png">`
	want := []string{"https://a.example.com/en/48.png", "https://cdn.example.com/192.png", "https://a.example.com/en/16.png",
		"https://a.example.com/en/none.png", "https://a.example.com/apple.png"}
	if got := iconsIn([]byte(page), from); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
