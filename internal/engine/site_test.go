package engine

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

func TestFilesOfAPageAreAskedForLikeABrowserDoes(t *testing.T) {
	f := setup(t, serve(t, 1000, 0))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/photos":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<title>Photos</title><img src="/a.jpg"><a href="`+f.site.URL+`/2.bin" download>b</a>`)
		case r.Header.Get("Referer") == server.URL+"/photos" && r.UserAgent() == "Mine":
			_, _ = w.Write([]byte("picture"))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(server.Close)
	link := server.URL + "/photos"
	info, err := f.Inspect(context.Background(), link)
	f.check(err)
	if !info.Page {
		t.Errorf("got %+v", info)
	}
	f.Remember(link, &model.Access{Agent: "Mine"})
	found, err := f.FindFiles(context.Background(), link, "page", func(int, int) {})
	f.check(err)
	if len(found.Files) != 2 || found.Title != "Photos" {
		t.Fatalf("got %+v", found)
	}
	id, err := f.AddOne(model.NewDownload{URL: found.Files[0].URL})
	f.check(err)
	f.is(id, model.Finished)
	if got := f.accessTo(found.Files[1].URL).Referrer; got != server.URL+"/" {
		t.Errorf("another website gets %q", got)
	}
	if got := referrer("http://a.com/x.zip", "https://a.com/secret"); got != "" {
		t.Errorf("an unprotected one gets %q", got)
	}
}
