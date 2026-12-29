//go:build !windows

package disk

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	otherDrive = unix.EXDEV
	inUse      = unix.EBUSY
)

// Files are sparse by themselves here.
func makeSparse(*os.File) error { return nil }

func freeSpace(folder string) (int64, error) {
	var info unix.Statfs_t
	err := unix.Statfs(folder, &info)
	return int64(info.Bavail) * int64(info.Bsize), err
}

func MarkFromInternet(string) {}

func DownloadsFolder() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}
