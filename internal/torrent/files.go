package torrent

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/anacrolix/torrent/metainfo"
)

// layout knows where on the disk the files of a torrent are.
type layout struct {
	info  *metainfo.Info
	files []metainfo.FileInfo
	// names are clean paths inside the folder. They are empty for files that only fill gaps.
	names []string
	skip  map[int]bool
	// starts are the first bytes of the files, counted over the whole torrent.
	// In newer torrents each file begins with a piece, so there are gaps before them.
	starts []int64
	byPath map[string]int
}

func layoutOf(info *metainfo.Info, skip []int) *layout {
	l := &layout{info: info, files: info.UpvertedFiles(), skip: setOf(skip), byPath: map[string]int{}}
	taken := map[string]bool{}
	for index, file := range l.files {
		l.starts = append(l.starts, file.TorrentOffset)
		l.byPath[key(&file)] = index
		if strings.Contains(file.Attr, "p") {
			l.names = append(l.names, "")
			continue
		}
		name := disk.CleanName(info.BestName())
		if info.IsDir() {
			parts := []string{}
			for _, part := range file.BestPath() {
				parts = append(parts, disk.CleanName(part))
			}
			name = filepath.Join(parts...)
		}
		// Windows does not tell capital letters apart, and two dirty names can become the same clean one.
		extension := filepath.Ext(name)
		stem := strings.TrimSuffix(name, extension)
		for number := 1; taken[strings.ToLower(name)]; number++ {
			name = stem + " (" + strconv.Itoa(number) + ")" + extension
		}
		taken[strings.ToLower(name)] = true
		l.names = append(l.names, name)
	}
	return l
}

func key(file *metainfo.FileInfo) string { return strings.Join(file.BestPath(), "\x00") }

// wanted is also true for empty files, which cost nothing.
func (l *layout) wanted(index int) bool {
	return l.names[index] != "" && (!l.skip[index] || l.files[index].Length == 0)
}

// pieces returns the first piece of a file and the one after its last.
func (l *layout) pieces(index int) (from, to int) {
	if l.files[index].Length == 0 {
		return 0, 0
	}
	length := l.info.PieceLength
	return int(l.starts[index] / length), int((l.starts[index]+l.files[index].Length-1)/length) + 1
}

// end is the byte after the last one, with the gaps.
func (l *layout) end() int64 {
	last := len(l.files) - 1
	if last < 0 {
		return 0
	}
	return l.starts[last] + l.files[last].Length
}

// needed tells for each piece whether it has something of a wanted file.
func (l *layout) needed() []bool {
	needed := make([]bool, l.info.NumPieces())
	for index := range l.files {
		if l.wanted(index) {
			for piece, to := l.pieces(index); piece < to; piece++ {
				needed[piece] = true
			}
		}
	}
	return needed
}

// inside is where a file is while the torrent is not finished.
func (l *layout) inside(index int) string {
	switch {
	case l.names[index] == "":
		return filepath.Join(restFolder, ".gap", strconv.Itoa(index))
	case l.wanted(index):
		return filepath.Join(filesFolder, l.names[index])
	}
	return filepath.Join(restFolder, l.names[index])
}

// Clean removes the folder of an unfinished torrent, and nothing that Cosmic did
// not put there.
func Clean(folder string) error {
	problem := errors.Join(os.RemoveAll(filepath.Join(folder, filesFolder)), os.RemoveAll(filepath.Join(folder, restFolder)))
	for _, name := range []string{piecesFile, piecesFile + ".new"} {
		if err := os.Remove(filepath.Join(folder, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
	}
	if err := os.Remove(folder); err != nil && !errors.Is(err, os.ErrNotExist) {
		problem = errors.Join(problem, err)
	}
	return problem
}

// IsFolder tells whether a folder has an unfinished torrent.
func IsFolder(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, piecesFile))
	return err == nil
}

// Remove deletes a finished torrent. Other files that are in its folder by now stay.
func Remove(path string, details Details) error {
	if !details.Many {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	folders := map[string]bool{path: true}
	var problem error
	for _, file := range details.Files {
		name := filepath.FromSlash(file.Path)
		if err := os.Remove(filepath.Join(path, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			problem = errors.Join(problem, err)
		}
		for up := filepath.Dir(name); up != "."; up = filepath.Dir(up) {
			folders[filepath.Join(path, up)] = true
		}
	}
	for len(folders) > 0 {
		// The deepest one first. One that is not empty stays.
		deepest := ""
		for folder := range folders {
			if len(folder) > len(deepest) {
				deepest = folder
			}
		}
		_ = os.Remove(deepest)
		delete(folders, deepest)
	}
	return problem
}

// replace writes a file completely or not at all.
func replace(path string, write func(io.Writer) error) error {
	file, err := os.Create(path + ".new")
	if err != nil {
		return err
	}
	if err := errors.Join(write(file), file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
