package browser

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// startHidden runs Cosmic on its own. Firefox ends all programs that belong to
// the one it started, unless they leave its job.
func startHidden() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	for _, flags := range []uint32{windows.CREATE_BREAKAWAY_FROM_JOB, 0} {
		cmd := exec.Command(path, "--hidden")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
		if err = cmd.Start(); err == nil {
			return cmd.Process.Release()
		}
	}
	return err
}

var allow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets the window of Cosmic come to the front. Windows gives
// that right to a program the browser started, and it can hand it on.
func allowForeground() {
	const anyProcess = 0xFFFFFFFF
	_, _, _ = allow.Call(anyProcess)
}
