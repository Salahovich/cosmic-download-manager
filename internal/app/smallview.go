package app

import (
	"errors"
	"math"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// SmallState is what the page of a small window has to know.
type SmallState struct {
	Link     BrowserLink     `json:"link"`
	Download *model.Download `json:"download,omitempty"`
	Settings model.Settings  `json:"settings"`
}

type smallVisible struct {
	Key     string `json:"key"`
	Visible bool   `json:"visible"`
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
