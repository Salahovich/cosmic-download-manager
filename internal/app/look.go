package app

import "github.com/wailsapp/wails/v3/pkg/application"

// surfaces has the surface of a theme for light and for dark, the same as in
// frontend/src/styles. A small window has it before its page is there.
type surfaces struct{ light, dark application.RGBA }

var looks = map[string]surfaces{
	"cosmic":  {application.NewRGB(0xff, 0xff, 0xff), application.NewRGB(0x11, 0x11, 0x11)},
	"nebula":  {application.NewRGB(0xff, 0xfe, 0xfe), application.NewRGB(0x1b, 0x10, 0x16)},
	"aurora":  {application.NewRGB(0xfc, 0xff, 0xfe), application.NewRGB(0x0a, 0x17, 0x11)},
	"neptune": {application.NewRGB(0xfd, 0xfe, 0xfe), application.NewRGB(0x07, 0x16, 0x1a)},
	"pulsar":  {application.NewRGB(0xfe, 0xfe, 0xff), application.NewRGB(0x15, 0x11, 0x1e)},
	"solar":   {application.NewRGB(0xff, 0xfe, 0xfd), application.NewRGB(0x1c, 0x11, 0x0a)},
}

// surface is the colour that the page of a small window begins with, so that it does not flash.
func (s *Service) surface() application.RGBA {
	settings := s.engine.Settings()
	colors, ok := looks[settings.Palette]
	if !ok {
		colors = looks["cosmic"]
	}
	if settings.Theme == "light" || settings.Theme == "system" && !application.Get().Env.IsDarkMode() {
		return colors.light
	}
	return colors.dark
}
