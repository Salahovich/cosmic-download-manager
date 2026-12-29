//go:build !windows

package tools

import (
	"os"
	"os/exec"
	"syscall"
)

func quiet(command *exec.Cmd) { command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func tie(process *os.Process) (kill, release func()) {
	return func() { syscall.Kill(-process.Pid, syscall.SIGKILL) }, func() {}
}
