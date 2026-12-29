package disk

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// Open continues an unfinished file.
func Open(path string) (*os.File, error) { return os.OpenFile(path, os.O_RDWR, 0) }

// Fit sets the size of the file, after checking that the drive has room for it.
func Fit(file *os.File, size int64) error {
	free, err := freeSpace(filepath.Dir(file.Name()))
	if err == nil && free < size {
		return &NoSpaceError{Need: size, Free: free}
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	return file.Truncate(size)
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
		return target, os.Rename(from, target)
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
	err = os.Rename(from, target)
	if errors.Is(err, otherDrive) {
		err = copyAcross(from, target)
	}
	if err != nil {
		os.Remove(target)
		return "", err
	}
	return target, nil
}

func reserve(folder, name string) (*os.File, error) {
	stem, extension := split(name)
	for number := 0; ; number++ {
		path := filepath.Join(folder, name)
		if number > 0 {
			path = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", stem, number, extension))
		}
		file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, os.ErrExist) {
			return file, err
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
