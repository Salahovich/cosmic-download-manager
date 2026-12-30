package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fake"
	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

func TestMain(m *testing.M) {
	fake.Main()
	os.Exit(m.Run())
}

func TestIsPage(t *testing.T) {
	for link, want := range map[string]bool{
		"https://www.youtube.com/watch?v=jNQXAC9IVRw": true, "https://youtu.be/x": true, "https://m.facebook.com/watch/?v=1": true,
		"https://x.com/a/status/1": true, "https://vm.tiktok.com/abc/": true, "https://WWW.Instagram.com/reel/x/": true,
		"https://notyoutube.com/watch": false, "https://youtube.com.evil.org/watch": false, "https://i.redd.it/x": false,
		"https://www.youtube.com/s/logo.png": false, "https://example.com/film.mp4": false, "": false,
		"https://www.tiktok.com/@someone.ai": true,
	} {
		if IsPage(link) != want {
			t.Errorf("%s: %v", link, !want)
		}
	}
}

func TestChoose(t *testing.T) {
	file := func(id string, width, height int, video, audio string) format {
		return format{ID: id, URL: "https://a.com/" + id, Protocol: "https", Extension: "mp4", Width: width, Height: height, Video: video, Audio: audio, Rate: 800}
	}
	split := []format{
		file("low sound", 0, 0, "none", "mp4a"), file("sound", 0, 0, "none", "mp4a"),
		file("360", 640, 360, "avc1", "none"), file("both", 640, 360, "avc1", "mp4a"),
		file("720", 1280, 720, "avc1", "none"), file("1080", 1920, 1080, "avc1", "none"), file("4K", 3840, 2160, "av01", "none"),
	}
	for name, test := range map[string]struct {
		formats []format
		want    map[string]string
		ids     string
	}{
		"picture and sound apart": {split, map[string]string{
			Best: "4K+sound", "2160": "4K+sound", "1440": "1080+sound", "720": "720+sound", "360": "both+", "144": "360+sound", Audio: "+sound",
		}, "2160 1080 720 360 audio"},
		"upright": {[]format{file("a", 720, 1280, "avc1", "mp4a"), file("b", 1080, 1920, "avc1", "mp4a")},
			map[string]string{"720": "a+", "1080": "b+", Audio: "+b"}, "1080 720 audio"},
		"HEVC only when there is nothing else": {[]format{file("a", 576, 1024, "h264", "aac"), file("b", 720, 1280, "h265", "aac")},
			map[string]string{Best: "a+"}, "576 audio"},
		"only HEVC":         {[]format{file("b", 720, 1280, "hvc1", "aac")}, map[string]string{Best: "b+"}, "720 audio"},
		"nothing is known":  {[]format{file("sd", 0, 0, "", ""), file("hd", 0, 0, "", "")}, map[string]string{"1080": "hd+", Audio: "+hd"}, "best audio"},
		"only sound":        {split[:2], map[string]string{"1080": "+sound"}, "audio"},
		"no sound anywhere": {[]format{file("a", 640, 360, "avc1", "none")}, map[string]string{Best: "a+"}, "360"},
		"sound only in another file": {[]format{file("whole", 0, 0, "", ""), file("a", 640, 360, "avc1", "none")},
			map[string]string{Best: "whole+"}, "360 audio"},
	} {
		p := &page{Formats: test.formats, Duration: 10}
		for quality, want := range test.want {
			picture, sound := p.choose(quality)
			got := "+"
			if picture != nil {
				got = picture.ID + got
			}
			if sound != nil {
				got += sound.ID
			}
			if got != want {
				t.Errorf("%s: %s gave %s, not %s", name, quality, got, want)
			}
		}
		ids := []string{}
		for _, quality := range p.qualities() {
			ids = append(ids, quality.ID)
		}
		if got := strings.Join(ids, " "); got != test.ids {
			t.Errorf("%s: qualities %s", name, got)
		}
	}
	if q := (&page{Formats: split, Duration: 10}).qualities()[0]; q.Size == nil || *q.Size != 2_000_000 {
		t.Errorf("size: %+v", q)
	}
}

func TestCookies(t *testing.T) {
	got := cookiesOf(`tt="a=b; c"; Domain=.tiktok.com; Path=/; Secure; Expires=99; ttwid=1%7C2; Domain=.tiktok.com; Path=/`)
	if got != `tt="a=b; c"; ttwid=1%7C2` && got != `tt="a=b; ttwid=1%7C2` {
		t.Errorf("got %q", got)
	}
	if got := cookiesOf(`a="1"; Domain=.x.com; Path=/; b=2; Domain=.x.com`); got != "a=1; b=2" {
		t.Errorf("got %q", got)
	}
}

func TestProblemsInWords(t *testing.T) {
	for said, want := range map[string]string{
		"ERROR: [youtube] x: Private video. Sign in if you've been granted access":                              "private",
		"ERROR: [youtube] x: Sign in to confirm you’re not a bot. Use --cookies-from-browser":                   "robot",
		"ERROR: [youtube] x: Sign in to confirm your age. This video may be inappropriate for some users.":      "adults",
		"ERROR: [Reddit] x: Account authentication is required. Use --cookies":                                  "signed in",
		"ERROR: [Instagram] x: Instagram sent an empty media response. use --cookies":                           "signed in",
		"ERROR: [TikTok] x: Your IP address is blocked from accessing this post":                                "internet connection",
		"ERROR: [twitter] x: No video could be found in this tweet":                                             "no video",
		"ERROR: Unsupported URL: https://x.com/home":                                                            "no video",
		"ERROR: [youtube] x: Video unavailable. This video has been removed by the uploader":                    "no longer",
		"ERROR: [youtube] x: Video unavailable. The uploader has not made this video available in your country": "country",
		"WARNING: use --cookies\nERROR: [x] This video is DRM protected":                                        "copying",
		"ERROR: [x] Unable to download webpage: The read operation timed out":                                   "does not answer",
		"ERROR: [youtube] x: Premieres in 3 hours":                                                              "not started",
		"ERROR: something new": "could not read",
	} {
		var failure *model.Failure
		err := explain(&tools.RunError{Err: errors.New("exit 1"), Output: said}, "YouTube")
		if !errors.As(err, &failure) || !strings.Contains(failure.Message, want) || strings.Contains(failure.Message, "%s") || failure.Advice == "" {
			t.Errorf("%q gave %v", said, err)
		}
	}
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

func TestDownloadsAndJoins(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed = streamed
		folder := filepath.Join(t.TempDir(), "x.cosmic")
		os.Mkdir(folder, 0o755)
		a := s.start(t, folder, "1080")
		a.right(t, s.picture, s.sound)
		if a.name != "A film: part 1.mp4" {
			t.Errorf("name %q", a.name)
		}
		whole := int64(len(s.picture) + len(s.sound))
		if p := a.Progress(); p.Received != whole || p.Info.Size != whole {
			t.Errorf("progress: %d of %d, not %d", p.Received, p.Info.Size, whole)
		}
		a = s.start(t, folder, Audio)
		a.right(t, s.sound)
		if a.name != "A film: part 1.m4a" {
			t.Errorf("name %q", a.name)
		}
		if err := Clean(folder); err != nil {
			t.Error(err)
		}
	}
}

func TestContinuesWithNewAddresses(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed, s.speed = streamed, 1_000_000
		folder := t.TempDir()
		a := s.start(t, folder, Best)
		stopped := errors.New("stopped")
		ctx, cancel := context.WithCancelCause(t.Context())
		var watching sync.WaitGroup
		watching.Go(func() {
			// Pieces that are on their way are lost, so some must have arrived before.
			for a.Progress().Received < 5<<19 {
				time.Sleep(5 * time.Millisecond)
			}
			cancel(stopped)
		})
		if _, err := a.Run(ctx); !errors.Is(err, stopped) {
			t.Fatal(err)
		}
		watching.Wait()
		s.token.Add(1) // what the page said before is worth nothing now
		s.sent.Store(0)
		a = s.start(t, folder, Best)
		a.right(t, s.picture, s.sound)
		if sent, whole := s.sent.Load(), int64(len(s.picture)+len(s.sound)); sent > whole-600_000 {
			t.Errorf("streamed %v: %d of %d bytes were sent again", streamed, sent, whole)
		}
	}
}

func TestAddressesThatExpireWhileItRuns(t *testing.T) {
	t.Parallel()
	for _, streamed := range []bool{false, true} {
		s := newSite(t)
		s.streamed, s.speed = streamed, 700_000
		a := s.start(t, t.TempDir(), Best)
		go func() {
			for a.Progress().Received < 1<<20 {
				time.Sleep(5 * time.Millisecond)
			}
			s.token.Add(1)
		}()
		a.right(t, s.picture, s.sound)
		if s.reads.Load() != 2 {
			t.Errorf("read the page %d times", s.reads.Load())
		}
	}
}

func TestAnotherVideoInTheSameFolderStartsAgain(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	folder := t.TempDir()
	s.start(t, folder, Best).right(t, s.picture, s.sound)
	s.picture, s.sound = content(3, 3<<20), content(4, 500_000)
	a := s.start(t, folder, Best)
	a.options.Link += "?v=2"
	a.right(t, s.picture, s.sound)
}

// YouTube does not offer the same formats every time.
func TestStaysWithTheFormatsItBegan(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	folder := t.TempDir()
	first := s.start(t, folder, Best)
	first.right(t, s.picture, s.sound)
	s.change = func(page map[string]any) {
		page["formats"] = append(page["formats"].([]any), map[string]any{
			"format_id": "better", "url": s.URL + "/better", "protocol": "https", "height": 2160, "vcodec": "avc1", "acodec": "none",
		})
	}
	s.sent.Store(0)
	s.speed = 1 << 30
	s.start(t, folder, Best).right(t, s.picture, s.sound)
	if s.sent.Load() != 0 {
		t.Errorf("downloaded %d bytes again", s.sent.Load())
	}
	if picture, _ := (record{}).keep(&page{Formats: []format{{ID: "a", URL: "x", Protocol: "https"}}}, Best); picture == nil {
		t.Error("chose nothing without an earlier run")
	}
}

func TestWaitsUntilTheSiteSendsTheVideo(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.change = func(page map[string]any) {
		s.opens.Store(time.Now().UnixMilli() + 700)
		for _, f := range page["formats"].([]any) {
			f.(map[string]any)["available_at"] = float64(s.opens.Load()) / 1000
		}
	}
	if _, err := s.start(t, t.TempDir(), Best).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.refused.Load() > 0 || s.reads.Load() != 1 {
		t.Errorf("came too early %d times and read the page %d times", s.refused.Load(), s.reads.Load())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	later := &format{AvailableAt: float64(time.Now().Unix() + 30)}
	if err := waitFor(ctx, []*stream{{format: later}}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a pause while waiting gave %v", err)
	}
}

func TestNeverSendsTheVideo(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.change = func(page map[string]any) { s.token.Add(1) }
	var failure *model.Failure
	if _, err := s.start(t, t.TempDir(), Best).Run(t.Context()); !errors.As(err, &failure) || !strings.Contains(failure.Message, "refused") {
		t.Errorf("gave %v", err)
	}
	if s.reads.Load() > 4 {
		t.Errorf("read the page %d times", s.reads.Load())
	}
}

func TestCleanKeepsOtherFiles(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "x.cosmic")
	os.MkdirAll(folder, 0o755)
	for _, name := range []string{pictureFile, recordFile, "diary.txt"} {
		os.WriteFile(filepath.Join(folder, name), nil, 0o644)
	}
	if Clean(folder) == nil {
		t.Error("said nothing about the folder that is still there")
	}
	left, _ := os.ReadDir(folder)
	if len(left) != 1 || left[0].Name() != "diary.txt" {
		t.Errorf("left %v", left)
	}
}

func (s *site) reader(t *testing.T, signIn string) *Reader {
	return NewReader(fetch.NewClient(), fake.Tools(t.TempDir()), func() string { return signIn })
}

func TestInspect(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	secret := filepath.Join(t.TempDir(), "cookies.txt")
	os.WriteFile(secret, []byte("secret"), 0o600)
	r := s.reader(t, secret)
	for range 2 {
		info, err := r.Inspect(t.Context(), s.URL+"/watch", nil)
		if err != nil {
			t.Fatal(err)
		}
		if info.Name != "A film: part 1" || !info.Video || info.Kind != model.Video || len(info.Qualities) != 2 || *info.Qualities[0].Size != 3<<20+500_000 {
			t.Errorf("%+v", info)
		}
	}
	if s.reads.Load() != 1 {
		t.Error("asked twice")
	}
	arguments := s.arguments.Load().(string)
	if !strings.Contains(arguments, "--cookies ") || strings.Contains(arguments, secret) || !strings.Contains(arguments, "-- "+s.URL) {
		t.Errorf("arguments: %s", arguments)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "cosmic-*", "cookies.txt")); len(left) > 0 {
		t.Errorf("left copies of the cookies: %v", left)
	}
}

func TestInspectLists(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	video := map[string]any{"title": "Post", "formats": []any{map[string]any{"format_id": "a", "url": "https://a.com/a", "protocol": "https", "height": 720}}}
	s.change = func(page map[string]any) {
		page["playlist_count"] = 900
		page["entries"] = []any{
			map[string]any{"_type": "url", "url": "https://www.youtube.com/watch?v=1", "title": "One"}, nil, video,
			map[string]any{"_type": "url", "url": "file:///C:/x", "title": "Bad"},
		}
	}
	info, err := s.reader(t, "").Inspect(t.Context(), s.URL+"/watch#t=5", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Entries) != 2 || info.Total != 900 || info.Entries[0].URL != "https://www.youtube.com/watch?v=1" || info.Entries[0].Name != "One" {
		t.Fatalf("%+v", info)
	}
	item := info.Entries[1]
	if item.URL != s.URL+"/watch#cosmic-video=3" || item.Name != "Post 3" || item.Qualities[0].ID != "720" {
		t.Errorf("%+v", item)
	}
	s.change = func(page map[string]any) { page["entries"] = []any{video} }
	one, err := s.reader(t, "").Inspect(t.Context(), item.URL, nil)
	if err != nil || one.Name != "Post" || len(one.Entries) != 0 {
		t.Errorf("%+v, %v", one, err)
	}
	if arguments := s.arguments.Load().(string); !strings.Contains(arguments, "--playlist-items 3 ") || !strings.HasSuffix(arguments, "/watch") {
		t.Errorf("arguments: %s", arguments)
	}
}

func TestInspectRefuses(t *testing.T) {
	t.Parallel()
	for want, change := range map[string]func(map[string]any){
		"live stream": func(page map[string]any) { page["is_live"] = true },
		"found no":    func(page map[string]any) { page["formats"] = []any{} },
		"copying": func(page map[string]any) {
			page["formats"] = []any{map[string]any{"protocol": "https", "url": "x", "has_drm": true}}
		},
		"could not read": func(page map[string]any) { page["formats"] = "?" },
	} {
		s := newSite(t)
		s.change = change
		var failure *model.Failure
		if _, err := s.reader(t, "").Inspect(t.Context(), s.URL+"/watch", nil); !errors.As(err, &failure) || !strings.Contains(failure.Message, want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}
