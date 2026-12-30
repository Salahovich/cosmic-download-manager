package video

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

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
