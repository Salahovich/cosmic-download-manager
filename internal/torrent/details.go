package torrent

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"errors"
	"path/filepath"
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

// The folders inside the folder of an unfinished torrent. A piece can have bytes
// of a file that nobody wants, and those go into the second.
const (
	filesFolder = "files"
	restFolder  = "rest"
	piecesFile  = "pieces"
)
