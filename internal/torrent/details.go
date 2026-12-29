package torrent

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

// Details is what a .torrent file says.
type Details struct {
	Hash string
	// Name is a clean name for the file, or for the folder with the files.
	Name string
	// Many is true for a folder.
	Many  bool
	Files []model.TorrentFile
}

// Size counts the files that are not skipped.
func (d Details) Size(skip []int) int64 {
	var size int64
	for _, file := range d.wanted(skip) {
		size += file.Size
	}
	return size
}

// Kind is what most of the bytes are.
func (d Details) Kind(skip []int) model.Kind {
	sizes := map[model.Kind]int64{}
	best := model.Other
	for _, file := range d.wanted(skip) {
		kind := model.KindOf(file.Path)
		sizes[kind] += file.Size
		if sizes[kind] > sizes[best] {
			best = kind
		}
	}
	return best
}

func (d Details) wanted(skip []int) []model.TorrentFile {
	files := []model.TorrentFile{}
	skipped := setOf(skip)
	for _, file := range d.Files {
		if !skipped[file.Index] {
			files = append(files, file)
		}
	}
	return files
}

func setOf(numbers []int) map[int]bool {
	set := map[int]bool{}
	for _, number := range numbers {
		set[number] = true
	}
	return set
}

// IsLink tells whether a link is a magnet link.
func IsLink(link string) bool {
	return len(link) > 7 && strings.EqualFold(link[:7], "magnet:")
}

var errLink = errors.New("this is no magnet link for a torrent")

func parse(link string) (spec *torrent.TorrentSpec, hash string, err error) {
	if !IsLink(link) {
		return nil, "", errLink
	}
	spec, err = torrent.TorrentSpecFromMagnetUri(link)
	if err != nil {
		return nil, "", errLink
	}
	// These would make Cosmic ask any address that somebody put in a link.
	spec.Sources = nil
	return spec, hashOf(spec), nil
}

func hashOf(spec *torrent.TorrentSpec) string {
	if spec.InfoHash.IsZero() && spec.InfoHashV2.Ok {
		return spec.InfoHashV2.Value.ToShort().HexString()
	}
	return spec.InfoHash.HexString()
}

func isHash(text string) bool {
	raw, err := hex.DecodeString(text)
	return err == nil && len(raw) == 20
}

// Parse returns the hash and the name in a magnet link.
func Parse(link string) (hash, name string, err error) {
	spec, hash, err := parse(link)
	if err != nil {
		return "", "", err
	}
	return hash, disk.CleanName(cmp.Or(strings.TrimSpace(spec.DisplayName), "Torrent "+hash[:8])), nil
}

// Read takes the content of a .torrent file, keeps it, and returns a magnet link for it.
func (c *Client) Read(content []byte) (string, Details, error) {
	info, err := metainfo.Load(bytes.NewReader(content))
	if err != nil {
		return "", Details{}, errors.New("this is no .torrent file")
	}
	tidy(info)
	details, err := detailsOf(info)
	if err != nil {
		return "", Details{}, err
	}
	if err := c.save(details.Hash, info); err != nil {
		return "", Details{}, err
	}
	spec, _ := torrent.TorrentSpecFromMetaInfoErr(info)
	link := metainfo.MagnetV2{DisplayName: details.Name}
	if !spec.InfoHash.IsZero() {
		link.InfoHash.Set(spec.InfoHash)
	}
	link.V2InfoHash = spec.InfoHashV2
	return link.String(), details, nil
}

func detailsOf(info *metainfo.MetaInfo) (Details, error) {
	spec, err := torrent.TorrentSpecFromMetaInfoErr(info)
	if err != nil {
		return Details{}, errors.New("this .torrent file is damaged")
	}
	content, err := info.UnmarshalInfo()
	if err != nil || content.PieceLength <= 0 || content.NumPieces() == 0 && content.TotalLength() > 0 {
		return Details{}, errors.New("this .torrent file is damaged")
	}
	l := layoutOf(&content, nil)
	details := Details{Hash: hashOf(spec), Many: content.IsDir(), Files: []model.TorrentFile{}}
	name := content.BestName()
	if name == metainfo.NoName {
		name = "Torrent " + details.Hash[:8]
	}
	details.Name = disk.CleanName(name)
	for index, file := range l.files {
		if l.names[index] != "" {
			details.Files = append(details.Files, model.TorrentFile{Index: index, Path: filepath.ToSlash(l.names[index]), Size: file.Length})
		}
	}
	if len(details.Files) == 0 {
		return Details{}, errors.New("this torrent has no files")
	}
	return details, nil
}

// layout knows where on the disk the files of a torrent are.
type layout struct {
	info  *metainfo.Info
	files []metainfo.FileInfo
	// names are clean paths inside the folder. They are empty for files that only fill gaps.
	names []string
	skip  map[int]bool
	// starts are the first bytes of the files, counted over the whole torrent.
	starts []int64
	byPath map[string]int
}

func layoutOf(info *metainfo.Info, skip []int) *layout {
	l := &layout{info: info, files: info.UpvertedFiles(), skip: setOf(skip), byPath: map[string]int{}}
	taken := map[string]bool{}
	var start int64
	for index, file := range l.files {
		l.starts = append(l.starts, start)
		start += file.Length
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

// The folders inside the folder of an unfinished torrent. A piece can have bytes
// of a file that nobody wants, and those go into the second.
const (
	filesFolder = "files"
	restFolder  = "rest"
	piecesFile  = "pieces"
)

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
