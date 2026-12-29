package update

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// start leaves the installer alone, so that it goes on when Cosmic is gone.
func start(program string, arguments []string) error {
	command := exec.Command(program, arguments...)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}
