package app

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var (
	user32       = windows.NewLazySystemDLL("user32.dll")
	showWindow   = user32.NewProc("ShowWindow")
	setWindowPos = user32.NewProc("SetWindowPos")
)

// raise shows a window on top of the others, but leaves the keyboard where it is.
func raise(window *application.WebviewWindow) {
	const (
		showNoActivate = 4
		sizeMoveActive = 0x1 | 0x2 | 0x10 // SWP_NOSIZE, SWP_NOMOVE and SWP_NOACTIVATE
	)
	if !window.IsVisible() {
		window.Show()
	}
	application.InvokeSync(func() {
		handle := uintptr(window.NativeWindow())
		if handle == 0 {
			return
		}
		_, _, _ = showWindow.Call(handle, showNoActivate)
		// Topmost for a moment, because Windows does not let programs in the background go in front.
		for _, place := range []uintptr{^uintptr(0), ^uintptr(1)} {
			_, _, _ = setWindowPos.Call(handle, place, 0, 0, 0, 0, sizeMoveActive)
		}
	})
}

// cloak makes a window invisible, although it is shown and draws itself.
func cloak(window *application.WebviewWindow, on bool) {
	application.InvokeSync(func() {
		handle := uintptr(window.NativeWindow())
		if handle == 0 {
			return
		}
		var value int32
		if on {
			value = 1
		}
		_ = windows.DwmSetWindowAttribute(windows.HWND(handle), windows.DWMWA_CLOAK, unsafe.Pointer(&value), uint32(unsafe.Sizeof(value)))
	})
}
