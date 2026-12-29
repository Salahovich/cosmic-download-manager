//go:build !windows

package browser

import (
	"os"
	"os/exec"
)

func startHidden() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "--hidden")
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func allowForeground() {}
