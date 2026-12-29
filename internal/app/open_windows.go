package app

import (
	"errors"
	"runtime"

	"golang.org/x/sys/windows"
)

// openFile opens a file with the program Windows knows for it, and lets the
// person choose one when there is none. Wails starts rundll32 for this, which
// does nothing for names with letters outside the code page of the computer.
func openFile(path string) error {
	// The programs behind it may need COM, which belongs to one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	err := execute("open", path)
	if errors.Is(err, windows.ERROR_NO_ASSOCIATION) {
		err = execute("openas", path)
	}
	// Windows has shown its own message, or the person said no to it.
	if err == nil || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_CANCELLED) {
		return nil
	}
	return errors.New("Windows could not open this file. Try Show in folder.")
}

func execute(verb, path string) error {
	action, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, action, file, nil, nil, windows.SW_SHOWNORMAL)
}
