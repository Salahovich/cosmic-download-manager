package video

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// Best and Audio are the qualities that are not a number of lines.
const (
	Best  = "best"
	Audio = "audio"
)

// CleanQuality makes sure that a quality is one Cosmic knows.
func CleanQuality(quality string) string {
	if lines, err := strconv.Atoi(quality); err == nil && lines > 0 || quality == Audio {
		return quality
	}
	return Best
}

// order is how yt-dlp sorts the formats, worst to best. Picture comes first,
// then files before streams, and then what every player on Windows can open.
const order = "lang,res,fps,hdr:sdr,proto,vcodec:h264,acodec:aac"

// page is what yt-dlp says about a link. Only what Cosmic uses.
type page struct {
	Type       string   `json:"_type"`
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	URL        string   `json:"url"`
	Duration   float64  `json:"duration"`
	LiveStatus string   `json:"live_status"`
	IsLive     bool     `json:"is_live"`
	Formats    []format `json:"formats"`
	Entries    []*page  `json:"entries"`
	Count      int      `json:"playlist_count"`
}

type format struct {
	ID        string            `json:"format_id"`
	URL       string            `json:"url"`
	Extension string            `json:"ext"`
	Protocol  string            `json:"protocol"`
	Width     int               `json:"width"`
	Height    int               `json:"height"`
	Video     string            `json:"vcodec"`
	Audio     string            `json:"acodec"`
	Rate      float64           `json:"tbr"`
	Size      float64           `json:"filesize"`
	AboutSize float64           `json:"filesize_approx"`
	DRM       any               `json:"has_drm"`
	Header    map[string]string `json:"http_headers"`
	Cookies   string            `json:"cookies"`
	Base      string            `json:"fragment_base_url"`
	Fragments []fragment        `json:"fragments"`
	// AvailableAt is from when the site sends the file, in seconds since 1970.
	// YouTube refuses for about as long as an advertisement would take.
	AvailableAt float64 `json:"available_at"`
	Options     struct {
		Most int64 `json:"http_chunk_size"`
	} `json:"downloader_options"`
}

type fragment struct {
	URL      string  `json:"url"`
	Path     string  `json:"path"`
	Duration float64 `json:"duration"`
}

func (f *format) usable() bool {
	switch f.Protocol {
	case "http", "https", "m3u8", "m3u8_native":
		return f.URL != "" && f.DRM != true
	case "http_dash_segments":
		return len(f.Fragments) > 0 && f.DRM != true
	}
	return false
}

// A site does not always say what is inside. Then it is most likely both.
func (f *format) hasVideo() bool { return f.Video != "none" }
func (f *format) hasAudio() bool { return f.Audio != "none" }

// lines is what people call the quality, also for a video that stands upright.
func (f *format) lines() int {
	if f.Width > 0 && f.Height > 0 {
		return min(f.Width, f.Height)
	}
	return f.Height
}

// Windows only plays HEVC after buying an extension.
func (f *format) isHEVC() bool {
	for _, name := range []string{"hev", "hvc", "h265", "bytevc"} {
		if strings.HasPrefix(f.Video, name) {
			return true
		}
	}
	return false
}

// about guesses the size in bytes, or gives 0.
func (f *format) about(seconds float64) int64 {
	if f.Size == 0 && f.Rate > 0 && seconds > 0 {
		return int64(f.Rate * 1000 / 8 * seconds)
	}
	return int64(cmp.Or(f.Size, f.AboutSize))
}

// header is what the server wants to see before it sends the file.
func (f *format) header() http.Header {
	header := http.Header{}
	for key, value := range f.Header {
		// Cosmic asks for uncompressed files, whatever a browser would do.
		if !strings.EqualFold(key, "Accept-Encoding") {
			header.Set(key, value)
		}
	}
	if cookies := cookiesOf(f.Cookies); cookies != "" {
		header.Set("Cookie", cookies)
	}
	return header
}

// cookiesOf turns "a=1; Domain=.x.com; Path=/; b=2" into "a=1; b=2".
func cookiesOf(text string) string {
	kept := []string{}
	for part := range strings.SplitSeq(text, "; ") {
		name, value, found := strings.Cut(part, "=")
		if !found || slices.Contains([]string{"Domain", "Path", "Expires", "Version", "Port"}, name) {
			continue
		}
		if quoted, err := strconv.Unquote(value); err == nil {
			value = quoted
		}
		kept = append(kept, name+"="+value)
	}
	return strings.Join(kept, "; ")
}

// pictures are the formats with video, worst to best.
func (p *page) pictures() []*format {
	all, plain := []*format{}, []*format{}
	for index := range p.Formats {
		f := &p.Formats[index]
		if !f.usable() || !f.hasVideo() {
			continue
		}
		all = append(all, f)
		if !f.isHEVC() {
			plain = append(plain, f)
		}
	}
	if len(plain) > 0 {
		return plain
	}
	return all
}

func (p *page) last(test func(*format) bool) *format {
	for index := range slices.Backward(p.Formats) {
		if f := &p.Formats[index]; f.usable() && test(f) {
			return f
		}
	}
	return nil
}

func (p *page) sound() *format {
	return p.last(func(f *format) bool { return !f.hasVideo() && f.hasAudio() })
}

func (p *page) both() *format {
	return p.last(func(f *format) bool { return f.hasVideo() && f.hasAudio() })
}

// choose finds what to download for a quality. Sound is nil when it is in the
// same file as the picture, and picture is nil when only the sound is wanted.
func (p *page) choose(quality string) (picture, sound *format) {
	if quality == Audio {
		if sound = p.sound(); sound == nil {
			sound = p.both()
		}
		return nil, sound
	}
	most, err := strconv.Atoi(quality)
	if err != nil {
		most = 1 << 30
	}
	list := p.pictures()
	for _, f := range list {
		lines := f.lines()
		if lines == 0 {
			continue
		}
		// The best that is not more than asked for, or else the smallest one.
		if picture == nil || lines <= most || lines < picture.lines() {
			picture = f
		}
	}
	if picture == nil && len(list) > 0 {
		picture = list[len(list)-1]
	}
	if picture == nil {
		// There is only sound, such as on SoundCloud.
		return nil, p.sound()
	}
	if picture.hasAudio() {
		return picture, nil
	}
	if sound = p.sound(); sound == nil {
		if whole := p.both(); whole != nil {
			return whole, nil
		}
	}
	return picture, sound
}

// qualities lists what the person can choose from, best first.
func (p *page) qualities() []model.Quality {
	list := []model.Quality{}
	add := func(id string) {
		picture, sound := p.choose(id)
		size := int64(0)
		for _, f := range []*format{picture, sound} {
			if f == nil {
				continue
			}
			about := f.about(p.Duration)
			if about == 0 {
				size = 0
				break
			}
			size += about
		}
		quality := model.Quality{ID: id}
		if size > 0 {
			quality.Size = &size
		}
		list = append(list, quality)
	}
	known := map[int]bool{}
	for _, f := range p.pictures() {
		if lines := f.lines(); lines > 0 {
			known[lines] = true
		}
	}
	for lines := range known {
		add(strconv.Itoa(lines))
	}
	slices.SortFunc(list, func(a, b model.Quality) int {
		x, _ := strconv.Atoi(a.ID)
		y, _ := strconv.Atoi(b.ID)
		return y - x
	})
	if len(list) == 0 && len(p.pictures()) > 0 {
		add(Best)
	}
	if p.sound() != nil || p.both() != nil {
		add(Audio)
	}
	return list
}
