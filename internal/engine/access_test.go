package engine

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// members only sends the file to a browser that is signed in and comes from its own page.
func members(t *testing.T) *httptest.Server {
	data := content('7', 12*megabyte)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value != "abc" || r.Referer() != "https://shop.example/" || r.UserAgent() != "Browser/1" {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("ETag", data.tag)
		http.ServeContent(slowly{w, 4 * megabyte}, r, "", time.Time{}, bytes.NewReader(data.data))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestDownloadsAsTheBrowserWould(t *testing.T) {
	t.Parallel()
	private := members(t)
	f := setup(t, serve(t, megabyte, 0))
	link := private.URL + "/7.bin"
	if _, err := f.Fits(context.Background(), link, "", 0, 0); err == nil {
		t.Error("it fits without a login")
	}
	f.Remember(link, &model.Access{Referrer: "https://shop.example/", Agent: "Browser/1", Cookies: []model.Cookie{
		{Name: "session", Value: "abc", Domain: "127.0.0.1", Path: "/", HostOnly: true},
		{Name: "other", Value: "secret", Domain: ".elsewhere.example", Path: "/"},
	}})
	info, err := f.Fits(context.Background(), link, "application/zip", 12*megabyte, megabyte)
	f.check(err)
	if info == nil || info.Name != "7.bin" || info.Size == nil || *info.Size != 12*megabyte {
		t.Errorf("it found %+v", info)
	}
	if _, err := f.Fits(context.Background(), link, "application/zip", 5, 0); err == nil {
		t.Error("a file of another size fits")
	}
	if _, err := f.Fits(context.Background(), link, "", 0, 13*megabyte); err == nil {
		t.Error("a small file fits")
	}
	f.check(f.Add([]model.NewDownload{{URL: link}}, ""))
	id := f.State().Downloads[0].ID
	f.partly(id)

	// It also goes on after a restart, and the database does not give the login away.
	f.check(f.Close())
	for _, name := range []string{f.database(), f.database() + "-wal"} {
		if text, err := os.ReadFile(name); err == nil && (bytes.Contains(text, []byte("shop.example")) || bytes.Contains(text, []byte("elsewhere"))) {
			t.Error("the cookies can be read in", name)
		}
	}
	f.open()
	f.is(id, model.Finished)
	if f.find(id).Access != nil {
		t.Error("the login is kept longer than needed")
	}
}

func TestCookiesStayWithTheirWebsite(t *testing.T) {
	t.Parallel()
	seen := make(chan string, 10)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("Cookie")
		w.Write([]byte("file"))
	}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Get("Cookie")
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1)+"/x.bin", http.StatusFound)
	}))
	defer first.Close()
	f := setup(t, serve(t, megabyte, 0))
	f.Remember(first.URL+"/x.bin", &model.Access{Cookies: []model.Cookie{{Name: "session", Value: "abc", Domain: "127.0.0.1", Path: "/", HostOnly: true}}})
	_, err := f.Fits(context.Background(), first.URL+"/x.bin", "", 0, 0)
	f.check(err)
	if a, b := <-seen, <-seen; a != "session=abc" || b != "" {
		t.Errorf("the first got %q, the other one %q", a, b)
	}
}

// A stream on a website that yt-dlp does not know, as the extension finds it.
func TestStreamFromTheBrowser(t *testing.T) {
	t.Parallel()
	c := newChannel(t, 0)
	told := make(chan string, 10)
	player := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arguments := r.Header.Get("Arguments")
		if arguments == "" {
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Write([]byte("#EXTM3U"))
			return
		}
		told <- arguments
		http.Redirect(w, r, c.URL+"/watch", http.StatusFound)
	}))
	t.Cleanup(player.Close)
	f := setupVideos(t, c)
	link := player.URL + "/list?id=1"
	f.Remember(link, &model.Access{Referrer: "https://films.example/one"})
	if _, err := f.Fits(t.Context(), link, "", 0, 0); err == nil {
		t.Error("the list is taken for the video")
	}
	info, err := f.Inspect(t.Context(), link)
	f.check(err)
	if !info.Video || len(info.Qualities) == 0 {
		t.Errorf("found %+v", info)
	}
	if arguments := <-told; !strings.Contains(arguments, "Referer:https://films.example/one") {
		t.Errorf("asked with %s", arguments)
	}
	f.check(f.Add([]model.NewDownload{{URL: link, Name: "The film", Quality: "480"}}, ""))
	d := f.State().Downloads[0]
	f.is(d.ID, model.Finished)
	if d = f.get(d.ID); d.Name != "The film.mp4" {
		t.Errorf("it is called %s", d.Name)
	}
	f.film(d.ID, 2, 3)
}
