package app

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	// The page has the same heights, in SmallWindow.tsx. It is tall while there are files to choose from.
	smallWidth, smallHeight, tallHeight = 640, 250, 480
	// The page moves for as long, see motion.ts.
	sizeTime = 280 * time.Millisecond
	// More links than this at the same time go to the window of Cosmic.
	mostSmall = 8
	// A new window appears this much to the right of and below the last one.
	step = 30
	// It shows itself when its page is ready, or after this time.
	readyTime = 2 * time.Second
	// A window that was hidden can be seen when its page has drawn itself, or after this time.
	paintTime = 400 * time.Millisecond
)

// small is the window of one download that came from a browser. It first asks,
// then shows the progress, and says when the file is there.
type small struct {
	key    string
	window *application.WebviewWindow
	link   BrowserLink
	// download is its id, once it was added.
	download string
	shown    bool
	// height is what it has, or what it is moving to. Sizing counts the moves, so that a new one ends the last.
	height, sizing int
}

// SmallState is what the page of a small window has to know.
type SmallState struct {
	Link     BrowserLink     `json:"link"`
	Download *model.Download `json:"download,omitempty"`
	Settings model.Settings  `json:"settings"`
}

type smallChange struct {
	Key      string         `json:"key"`
	Download model.Download `json:"download"`
}

type smallVisible struct {
	Key     string `json:"key"`
	Visible bool   `json:"visible"`
}

// openSmall returns false when there are too many windows already. Id is empty
// when the person has to be asked first.
func (s *Service) openSmall(link BrowserLink, id string) bool {
	s.mu.Lock()
	places := map[int]bool{}
	for key, other := range s.smalls {
		if id == "" && other.download == "" && other.link.URL == link.URL {
			s.mu.Unlock()
			go s.SmallReady(key)
			return true
		}
		place, _ := strconv.Atoi(key)
		places[place%mostSmall] = true
	}
	if len(places) >= mostSmall {
		s.mu.Unlock()
		return false
	}
	place := 0
	for places[place] {
		place++
	}
	s.opened++
	key := strconv.Itoa(s.opened*mostSmall + place)
	w := &small{key: key, link: link, download: id, height: smallHeight}
	s.smalls[key] = w
	s.mu.Unlock()

	go func() {
		area := application.Rect{Width: 1280, Height: 720}
		if screen := application.Get().Screen.GetPrimary(); screen != nil {
			area = screen.WorkArea
		}
		window := application.Get().Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "small-" + key, Title: "Cosmic", URL: "/?small=" + url.QueryEscape(key),
			Width: smallWidth, Height: smallHeight, DisableResize: true, Frameless: true, Hidden: true,
			MaximiseButtonState: application.ButtonDisabled,
			InitialPosition:     application.WindowXY,
			X:                   area.X + (area.Width-smallWidth)/2 + place*step,
			Y:                   area.Y + (area.Height-smallHeight)/2 + place*step,
			BackgroundColour:    s.surface(),
		})
		window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
			// It comes back when the download has ended.
			if s.goesOn(key) {
				window.Hide()
				application.Get().Event.Emit("smallVisible", smallVisible{Key: key})
				event.Cancel()
				return
			}
			s.forgetSmall(key)
		})
		s.mu.Lock()
		w.window = window
		s.mu.Unlock()
		time.AfterFunc(readyTime, func() {
			s.mu.Lock()
			late := !w.shown && s.smalls[key] == w
			s.mu.Unlock()
			if late {
				s.SmallReady(key)
			}
		})
	}()
	return true
}

// surface is the colour that the page of a small window begins with, so that it does not flash.
func (s *Service) surface() application.RGBA {
	theme := s.engine.Settings().Theme
	if theme == "light" || theme == "system" && !application.Get().Env.IsDarkMode() {
		return application.NewRGB(255, 255, 255)
	}
	return application.NewRGB(17, 17, 17)
}

func (s *Service) goesOn(key string) bool {
	w := s.small(key)
	if w.download == "" {
		return false
	}
	d, ok := s.engine.Download(w.download)
	return ok && (d.Status == model.Active || d.Status == model.Queued || d.Step != "")
}

// small returns a copy, which is empty when there is none.
func (s *Service) small(key string) small {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.smalls[key]; w != nil {
		return *w
	}
	return small{}
}

func (s *Service) forgetSmall(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.smalls, key)
}

// closeSmall ends a window for good.
func (s *Service) closeSmall(key string) {
	w := s.small(key)
	s.forgetSmall(key)
	if w.window != nil {
		w.window.Close()
	}
}

// changedSmall tells the small windows what is new.
func (s *Service) changedSmall(change engine.Change) {
	s.mu.Lock()
	keys := map[string]string{}
	for key, w := range s.smalls {
		if w.download != "" {
			keys[w.download] = key
		}
	}
	s.mu.Unlock()
	if len(keys) == 0 {
		return
	}
	for _, d := range change.Downloads {
		if key, ok := keys[d.ID]; ok {
			application.Get().Event.Emit("small", smallChange{Key: key, Download: d})
		}
	}
	for _, id := range change.Removed {
		if key, ok := keys[id]; ok {
			go s.closeSmall(key)
		}
	}
}

// endedSmall brings the window of a download back, which says more than a
// notification. It returns false when there is none.
func (s *Service) endedSmall(d model.Download) bool {
	s.mu.Lock()
	var key string
	var window *application.WebviewWindow
	for _, w := range s.smalls {
		if w.download == d.ID {
			key, window = w.key, w.window
		}
	}
	s.mu.Unlock()
	if window == nil {
		return false
	}
	go s.appear(key, window, func() { raise(window) })
	return true
}

// Small returns what the page of a small window begins with.
func (s *Service) Small(key string) (SmallState, error) {
	w := s.small(key)
	if w.key == "" {
		return SmallState{}, errors.New("This window belongs to no download.")
	}
	state := SmallState{Link: w.link, Settings: s.engine.Settings()}
	if d, ok := s.engine.Download(w.download); ok {
		state.Download = &d
	}
	return state, nil
}

// SmallReady shows a small window.
func (s *Service) SmallReady(key string) {
	s.mu.Lock()
	w := s.smalls[key]
	if w == nil || w.window == nil {
		s.mu.Unlock()
		return
	}
	w.shown = true
	window := w.window
	s.mu.Unlock()
	s.appear(key, window, func() {
		window.Show()
		window.UnMinimise()
		window.Focus()
		// Windows may refuse the keyboard, and then it would open behind the browser.
		raise(window)
	})
}

// appear shows a window. The page of a hidden one draws nothing, so the window
// would first be empty. That is why it stays invisible until its page has drawn.
func (s *Service) appear(key string, window *application.WebviewWindow, show func()) {
	if window.IsVisible() {
		show()
		return
	}
	cloak(window, true)
	show()
	application.Get().Event.Emit("smallVisible", smallVisible{Key: key, Visible: true})
	time.AfterFunc(paintTime, func() { cloak(window, false) })
}

// SmallPainted is called by the page of a small window that has drawn itself after it was shown.
func (s *Service) SmallPainted(key string) {
	if w := s.small(key); w.window != nil {
		cloak(w.window, false)
	}
}

// SizeSmall gives a small window the height that its page needs. Its lower edge moves there, unless still is true.
func (s *Service) SizeSmall(key string, height int, still bool) {
	height = min(max(height, smallHeight), tallHeight)
	s.mu.Lock()
	w := s.smalls[key]
	if w == nil || w.window == nil || w.height == height {
		s.mu.Unlock()
		return
	}
	w.height = height
	w.sizing++
	sizing, window, shown := w.sizing, w.window, w.shown
	s.mu.Unlock()

	from := window.Bounds()
	to := from
	to.Height = height
	if !shown {
		to.Y = max(from.Y-(height-from.Height)/2, 0)
		window.SetBounds(to)
		return
	}
	if screen, err := window.GetScreen(); err == nil && screen != nil && height > from.Height {
		// It goes up when there is no room below.
		area := screen.WorkArea
		to.Y = min(from.Y, max(area.Y+area.Height-height, area.Y))
	}
	if still {
		window.SetBounds(to)
		return
	}
	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()
	for start := time.Now(); ; <-ticker.C {
		part := min(float64(time.Since(start))/float64(sizeTime), 1)
		// The same curve as in the page.
		gone := 1 - math.Pow(1-part, 5)
		between := func(a, b int) int { return a + int(math.Round(float64(b-a)*gone)) }
		if s.small(key).sizing != sizing {
			return
		}
		window.SetBounds(application.Rect{X: from.X, Y: between(from.Y, to.Y), Width: from.Width, Height: between(from.Height, to.Height)})
		if part == 1 {
			return
		}
	}
}

// AddFromSmall downloads what a small window has asked about.
func (s *Service) AddFromSmall(key string, entry model.NewDownload) error {
	w := s.small(key)
	if w.key == "" || w.download != "" {
		return nil
	}
	id, err := s.engine.AddOne(entry)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if w := s.smalls[key]; w != nil {
		w.download = id
	}
	s.mu.Unlock()
	return nil
}

// OpenInCosmic goes on with what a small window shows in the window of Cosmic.
// The person may have added more links to the one it began with.
func (s *Service) OpenInCosmic(key string, links []BrowserLink) {
	w := s.small(key)
	if w.key == "" {
		return
	}
	if w.download == "" {
		if len(links) == 0 {
			links = []BrowserLink{w.link}
		}
		s.stage(links, s.show)
	} else {
		s.show()
		application.Get().Event.Emit("reveal", w.download)
	}
	s.closeSmall(key)
}
