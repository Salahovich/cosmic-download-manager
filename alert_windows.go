package main

import "golang.org/x/sys/windows"

// alert shows a message without the app, because the app is what failed.
func alert(text string) {
	message, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("Cosmic")
	_, _ = windows.MessageBox(0, message, title, windows.MB_ICONERROR)
}
