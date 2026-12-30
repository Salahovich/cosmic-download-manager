package app

import (
	"github.com/Salahovich/cosmic-download-manager/internal/lang"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// say translates a text into the language of the person.
func (s *Service) say(text string) string { return lang.Say(s.engine.Settings().Language, text) }

// Tray puts Cosmic next to the clock of Windows.
func Tray(s *Service, cosmic *application.App, icon []byte, show func()) {
	menu := cosmic.NewMenu()
	open := menu.Add("Open Cosmic").OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	quit := menu.Add("Quit").OnClick(func(*application.Context) { Quit(s) })

	tray := cosmic.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Cosmic")
	tray.SetMenu(menu)
	tray.OnClick(show)

	s.relabel = func() {
		open.SetLabel(s.say("Open Cosmic"))
		quit.SetLabel(s.say("Quit"))
	}
}
