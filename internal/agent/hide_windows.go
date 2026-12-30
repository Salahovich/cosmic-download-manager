package agent

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hide keeps the black window of a command away.
func hide(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
