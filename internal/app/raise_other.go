//go:build !windows

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// cloak does nothing here, because only Windows shows a window before its page is drawn.
func cloak(*application.WebviewWindow, bool) {}

func raise(window *application.WebviewWindow) {
	window.Show()
	window.UnMinimise()
}
