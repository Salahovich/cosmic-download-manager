package app

import (
	"net/url"
	"strconv"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/engine"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	// The page has the same heights, in frontend/src/small/window.ts. It is tall while there are files to choose from.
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

// small is the window of one download that came from a browser, or from an AI agent. It first asks,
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

type smallChange struct {
	Key      string         `json:"key"`
	Download model.Download `json:"download"`
}

// openSmall returns false when there are too many windows already. Id is empty
// when the person has to be asked first.
func (s *Service) openSmall(link BrowserLink, id string) bool {
	s.mu.Lock()
	places := map[int]bool{}
	for key, other := range s.smalls {
		if id == "" && other.download == "" && other.link.URL == link.URL && other.link.Asked == nil && link.Asked == nil {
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
			if w := s.small(key); w.key != "" && w.download == "" {
				s.decline(w.link)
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

// AddFromSmall downloads what a small window has asked about.
func (s *Service) AddFromSmall(key string, entry model.NewDownload) error {
	w := s.small(key)
	if w.key == "" || w.download != "" {
		return nil
	}
	if w.link.Asked != nil {
		entry.Question = w.link.Asked.Question
	}
	entries := []model.NewDownload{entry}
	s.agents.questions.sign(entries)
	ids, err := s.engine.AddAll(entries, "")
	if err != nil {
		return err
	}
	s.agents.questions.answered(entries, ids)
	s.mu.Lock()
	if w := s.smalls[key]; w != nil {
		w.download = ids[0]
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
