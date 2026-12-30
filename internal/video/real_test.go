package video

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/tools"
)

// One public video of each popular site. Sites remove videos, so a link that
// stops working may only need to be replaced.
var realLinks = map[string]string{
	"youtube":     "https://www.youtube.com/watch?v=jNQXAC9IVRw",
	"x":           "https://twitter.com/oshtru/status/1577855540407197696",
	"instagram":   "https://www.instagram.com/reel/Chunk8-jurw/",
	"facebook":    "https://www.facebook.com/cnn/videos/10155529876156509/",
	"tiktok":      "https://www.tiktok.com/@scout2015/video/6718335390845095173",
	"dailymotion": "http://www.dailymotion.com/video/x5kesuj_office-christmas-party-review-jason-bateman-olivia-munn-t-j-miller_news",
	"soundcloud":  "http://soundcloud.com/ethmusic/lostin-powers-she-so-heavy",
	"pinterest":   "https://www.pinterest.com/pin/664281013778109217/",
	"bluesky":     "https://bsky.app/profile/bsky.app/post/3l3vgf77uco2g",
	"bilibili":    "https://www.bilibili.com/video/BV13x41117TL",
	"ted":         "https://www.ted.com/talks/candace_parker_how_to_break_down_barriers_and_not_accept_limits",
	"streamable":  "https://streamable.com/dnd1",
	"linkedin":    "https://www.linkedin.com/posts/mishalkhawaja_sendinblueviews-toronto-digitalmarketing-ugcPost-6850898786781339649-mM20",
	"kick":        "https://kick.com/spreen/clips/clip_01J8RGZRKHXHXXKJEHGRM932A5",
}

// TestRealSites downloads from the internet. It only runs with the folder of
// installed tools in COSMIC_TOOLS, and needs ffprobe.
func TestRealSites(t *testing.T) {
	folder := os.Getenv("COSMIC_TOOLS")
	if folder == "" {
		t.Skip("COSMIC_TOOLS is not set")
	}
	client := fetch.NewClient()
	box := tools.Open(folder, client, func() {})
	defer box.Close()
	reader := NewReader(client, box, func() string { return "" })
	t.Run("sites", func(t *testing.T) {
		for site, link := range realLinks {
			t.Run(site, func(t *testing.T) {
				t.Parallel()
				started := time.Now()
				info, err := reader.Inspect(t.Context(), link, nil)
				if err != nil {
					t.Fatal(err)
				}
				read := time.Since(started)
				work := t.TempDir()
				quality, name := "360", ""
				if len(info.Qualities) == 1 {
					quality = info.Qualities[0].ID
				}
				d := New(reader, Options{Link: link, Quality: quality, Folder: work, Tries: 3, Limiter: fetch.NewLimiter(0), Named: func(title, extension string) { name = title + extension }})
				path, err := d.Run(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				text, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,height:format=duration,format_name,size", "-of", "json", path).Output()
				if err != nil {
					t.Fatal(err)
				}
				var probe struct {
					Streams []struct {
						Codec  string `json:"codec_name"`
						Height int
					}
					Format struct{ Duration, Size string }
				}
				if err := json.Unmarshal(text, &probe); err != nil || len(probe.Streams) == 0 {
					t.Fatalf("not a video: %s", text)
				}
				ids := []string{}
				for _, quality := range info.Qualities {
					ids = append(ids, quality.ID)
				}
				t.Logf("%s | %s | read %.1fs, all %.1fs | %+v | page says %.1fs | %s", name, strings.Join(ids, " "), read.Seconds(), time.Since(started).Seconds(), probe, info.Seconds, filepath.Base(path))
			})
		}
	})
}
