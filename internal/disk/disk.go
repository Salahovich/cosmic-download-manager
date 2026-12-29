package disk

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Suffix marks a file that is not complete yet.
const Suffix = ".cosmic"

// NoSpaceError says that the file does not fit.
type NoSpaceError struct{ Need, Free int64 }

func (e *NoSpaceError) Error() string {
	return fmt.Sprintf("needs %d bytes, %d are free", e.Need, e.Free)
}

// Create opens a new unfinished file in the folder, under a name nobody uses.
func Create(folder, name string) (*os.File, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	file, err := reserve(folder, CleanName(name)+Suffix)
	if err != nil {
		return nil, err
	}
	// Not every drive can do this. Then the first write far into the file is slow.
	_ = makeSparse(file)
	return file, nil
}

// CreateFolder makes a folder for the parts of an unfinished file, under a name
// nobody uses.
func CreateFolder(folder, name string) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	return free(folder, CleanName(name)+Suffix, func(path string) error { return os.Mkdir(path, 0o755) })
}

// Open continues an unfinished file.
func Open(path string) (*os.File, error) { return os.OpenFile(path, os.O_RDWR, 0) }

// Fit sets the size of the file, after checking that the drive has room for it.
func Fit(file *os.File, size int64) error {
	if err := Room(filepath.Dir(file.Name()), size); err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	return file.Truncate(size)
}

// Room checks that a drive has space for so many bytes.
func Room(folder string, size int64) error {
	if free, err := freeSpace(folder); err == nil && free < size {
		return &NoSpaceError{Need: size, Free: free}
	}
	return nil
}

// Place moves a file to a folder and a name. It never replaces another file:
// if the name is taken, it adds a number. It returns the new path.
func Place(from, folder, name string) (string, error) {
	name = CleanName(name)
	target := filepath.Join(folder, name)
	if from == target {
		return from, nil
	}
	source, err := os.Stat(from)
	if err != nil {
		return "", err
	}
	// Only capital letters change, and the drive sees both names as one file.
	if same, err := os.Stat(target); err == nil && os.SameFile(source, same) {
		return target, rename(from, target)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	// The empty file keeps the name ours until the real one takes its place.
	holder, err := reserve(folder, name)
	if err != nil {
		return "", err
	}
	target = holder.Name()
	holder.Close()
	err = rename(from, target)
	if errors.Is(err, otherDrive) {
		err = copyAcross(from, target)
	}
	if err != nil {
		os.Remove(target)
		return "", err
	}
	return target, nil
}

// rename waits a moment for programs that look into the file, such as a virus
// scanner, which often does so just after the last byte is written.
func rename(from, to string) error {
	err := os.Rename(from, to)
	for wait := 25 * time.Millisecond; errors.Is(err, inUse) && wait < time.Second; wait *= 2 {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

func reserve(folder, name string) (file *os.File, err error) {
	_, err = free(folder, name, func(path string) (err error) {
		file, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		return err
	})
	return file, err
}

// free adds a number to the name until nothing with this name exists.
func free(folder, name string, create func(path string) error) (string, error) {
	stem, extension := split(name)
	for number := 0; ; number++ {
		path := filepath.Join(folder, name)
		if number > 0 {
			path = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", stem, number, extension))
		}
		if err := create(path); !errors.Is(err, os.ErrExist) {
			return path, err
		}
	}
}

// split finds where a number can go: before .zip, but also before .tar.gz.
func split(name string) (stem, extension string) {
	stem = name
	for _, last := range []string{Suffix, filepath.Ext(strings.TrimSuffix(name, Suffix)), ".tar"} {
		if before, found := strings.CutSuffix(stem, last); found && before != "" {
			stem, extension = before, last+extension
		}
	}
	return stem, extension
}

// copyAcross moves a file to another drive. The old one goes only after the
// new one is complete and really on the disk.
func copyAcross(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	err = errors.Join(err, target.Sync(), target.Close())
	if err != nil {
		return err
	}
	MarkFromInternet(to)
	source.Close()
	return os.Remove(from)
}
