package video

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fake"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
)

func TestMain(m *testing.M) {
	fake.Main()
	os.Exit(m.Run())
}

func content(seed byte, size int) []byte {
	data := make([]byte, size)
	rand.NewChaCha8([32]byte{seed}).Read(data)
	return data
}

// site is a video site. Its pages answer the fake yt-dlp, and its files need the
// token that the page gave out last.
type site struct {
	*httptest.Server
	picture, sound []byte
	streamed       bool
	speed          int
	token          atomic.Int32
	reads          atomic.Int32
	sent           atomic.Int64
	arguments      atomic.Value
	change         func(page map[string]any)
	// opens is from when the files are sent, in milliseconds. Refused counts who came before.
	opens, refused atomic.Int64
}

func newSite(t *testing.T) *site {
	s := &site{picture: content(1, 3<<20), sound: content(2, 500_000)}
	s.Server = httptest.NewServer(s)
	t.Cleanup(s.Close)
	return s
}

const pieceSize = 200_000

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.Trim(r.URL.Path, "/")
	if strings.HasPrefix(name, "watch") {
		s.reads.Add(1)
		s.arguments.Store(r.Header.Get("Arguments"))
		s.page(w)
		return
	}
	if r.URL.Query().Get("token") != fmt.Sprint(s.token.Load()) || r.Header.Get("Cookie") != "key=1" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if time.Now().UnixMilli() < s.opens.Load() {
		s.refused.Add(1)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	data, isPiece := s.picture, false
	if name == "sound" {
		data = s.sound
	}
	if name == "list" {
		fmt.Fprintln(w, "#EXTM3U")
		for index := 0; index*pieceSize < len(s.picture); index++ {
			fmt.Fprintf(w, "#EXTINF:2,\npiece/%d?token=%d\n", index, s.token.Load())
		}
		fmt.Fprintln(w, "#EXT-X-ENDLIST")
		return
	}
	var index int
	if _, err := fmt.Sscanf(name, "piece/%d", &index); err == nil {
		data, isPiece = s.picture[index*pieceSize:min((index+1)*pieceSize, len(s.picture))], true
	}
	if s.speed > 0 {
		w = &slowly{w, s}
	}
	if isPiece {
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.Write(data)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

type slowly struct {
	http.ResponseWriter
	site *site
}

func (s *slowly) Write(data []byte) (sent int, err error) {
	for len(data) > 0 {
		n, err := s.ResponseWriter.Write(data[:min(s.site.speed/50, len(data))])
		sent += n
		s.site.sent.Add(int64(n))
		if err != nil {
			return sent, err
		}
		s.ResponseWriter.(http.Flusher).Flush()
		data = data[n:]
		time.Sleep(time.Second / 50)
	}
	return sent, nil
}

func (s *site) page(w http.ResponseWriter) {
	file := func(id string, more map[string]any) map[string]any {
		all := map[string]any{
			"format_id": id, "url": fmt.Sprintf("%s/%s?token=%d", s.URL, id, s.token.Load()), "protocol": "https", "ext": "mp4",
			"cookies": "key=1; Domain=127.0.0.1; Path=/", "http_headers": map[string]string{"Accept-Encoding": "gzip"},
		}
		for key, value := range more {
			all[key] = value
		}
		return all
	}
	picture := file("picture", map[string]any{"width": 1920, "height": 1080, "vcodec": "avc1", "acodec": "none", "filesize": len(s.picture)})
	if s.streamed {
		picture["url"] = fmt.Sprintf("%s/list?token=%d", s.URL, s.token.Load())
		picture["protocol"] = "m3u8_native"
		delete(picture, "filesize")
	}
	page := map[string]any{"title": "A film: part 1 ...", "id": "x", "duration": 32, "formats": []any{
		file("sound", map[string]any{"vcodec": "none", "acodec": "mp4a", "ext": "m4a", "filesize": len(s.sound)}), picture,
	}}
	if s.change != nil {
		s.change(page)
	}
	json.NewEncoder(w).Encode(page)
}

type attempt struct {
	*Download
	name string
}

func (s *site) start(t *testing.T, folder, quality string) *attempt {
	client := fetch.NewClient()
	reader := NewReader(client, fake.Tools(t.TempDir()), func() string { return "" })
	a := &attempt{}
	a.Download = New(reader, Options{
		Link: s.URL + "/watch", Quality: quality, Folder: folder, Tries: 2, Limiter: fetch.NewLimiter(0),
		Named: func(title, extension string) { a.name = title + extension },
	})
	return a
}

func (a *attempt) right(t *testing.T, want ...[]byte) {
	t.Helper()
	path, err := a.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, bytes.Join(want, nil)) {
		t.Error("wrong bytes")
	}
}

func (s *site) reader(t *testing.T, signIn string) *Reader {
	return NewReader(fetch.NewClient(), fake.Tools(t.TempDir()), func() string { return signIn })
}
