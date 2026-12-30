// Package archive gets only some of the files out of a ZIP, 7z, RAR or ISO file
// on a server. Such a file says what is in it and where, so the rest can stay there.
package archive

import (
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"golang.org/x/text/encoding/charmap"
)

// The formats, which are also the endings of their files. The empty one is a ZIP file too.
const (
	ZIP      = "zip"
	SevenZip = "7z"
	RAR      = "rar"
	ISO      = "iso"
)

const (
	// MostFiles is how many somebody can sensibly choose from.
	MostFiles = 20_000
	// largest is far more than any real file, so that sums cannot overflow.
	largest = 1 << 50
	// mostRanges keeps the notes about a download short.
	mostRanges = 200
	// mostMemory is what unpacking can take of the computer.
	mostMemory = 1 << 30
)

// A request costs time as well. For less than this it is faster to read on.
var smallGap int64 = 256 << 10

var (
	ErrPassword = errors.New("it has a password")
	ErrMethod   = errors.New("it is packed in an unusual way")
	ErrMemory   = errors.New("it needs too much memory to unpack")
	ErrSplit    = errors.New("it is only one part of several")
	ErrDamaged  = errors.New("it is damaged, or something else than its name says")
	ErrMany     = fmt.Errorf("it has more than %d files", MostFiles)
	ErrEmpty    = errors.New("it has no files")
	ErrNothing  = errors.New("no file is chosen")
)

// FormatOf goes by the ending of a name. It is empty for anything else.
func FormatOf(name string) string {
	ending := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if slices.Contains([]string{ZIP, SevenZip, RAR, ISO}, ending) {
		return ending
	}
	return ""
}

// NameOf is how people write a format.
func NameOf(format string) string {
	switch format {
	case "":
		return "ZIP"
	case SevenZip:
		return format
	}
	return strings.ToUpper(format)
}

// Listing is what is in the file.
type Listing struct {
	// Files have clean paths, with / between the parts.
	Files  []model.TorrentFile
	format string
	size   int64
	// needs are the stretches that each file needs, and always those that any choice needs.
	needs  [][]model.Range
	always []model.Range
	// count changes the numbers of the chosen files, when they are others for the one who unpacks.
	count func(*model.Plan)
	taken *names
}

// add makes the path clean first.
func (l *Listing) add(one model.TorrentFile, needs ...model.Range) error {
	if len(l.Files) == MostFiles {
		return ErrMany
	}
	if l.taken == nil {
		l.taken = &names{map[string]bool{}, map[string]int{}}
	}
	one.Path = l.taken.take(clean(readable(one.Path)))
	l.Files, l.needs = append(l.Files, one), append(l.needs, needs)
	return nil
}

// source remembers what went wrong while reading, and the first byte that was needed.
type source struct {
	io.ReaderAt
	lowest int64
	err    error
}

func (s *source) ReadAt(p []byte, at int64) (int, error) {
	s.lowest = min(s.lowest, at)
	count, err := s.ReaderAt.ReadAt(p, at)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return count, err
}

// Look reads what is in a file of this format.
func Look(format string, file io.ReaderAt, size int64) (*Listing, error) {
	from := &source{ReaderAt: file, lowest: size}
	look := lookZIP
	switch format {
	case SevenZip:
		look = lookSevenZip
	case RAR:
		look = lookRAR
	case ISO:
		look = lookISO
	}
	l, err := look(from, size)
	if from.err != nil {
		// What the server did says more than what was made of it.
		return nil, from.err
	}
	if err != nil {
		return nil, err
	}
	if len(l.Files) == 0 {
		return nil, ErrEmpty
	}
	l.format, l.size = format, size
	return l, nil
}

// readable helps names from the time before Unicode.
func readable(name string) string {
	if !utf8.ValidString(name) {
		if old, err := charmap.CodePage437.NewDecoder().String(name); err == nil {
			name = old
		}
	}
	return strings.ToValidUTF8(name, "_")
}

// clean makes a path that stays in its folder and that Windows can write.
func clean(name string) string {
	parts := []string{}
	for part := range strings.SplitSeq(strings.ReplaceAll(name, `\`, "/"), "/") {
		if part = strings.TrimSpace(part); part != "" && part != "." && part != ".." {
			parts = append(parts, disk.CleanName(part))
		}
	}
	if len(parts) == 0 {
		return disk.CleanName("")
	}
	return strings.Join(parts, "/")
}

// names gives every file a path of its own.
type names struct {
	// files has the value false for a folder. It has small letters, because
	// Windows does not tell them apart.
	files map[string]bool
	// numbers are the last ones that were added to a name.
	numbers map[string]int
}

func (n *names) take(name string) string {
	parts := strings.Split(name, "/")
	folder, found := "", ""
	for at, part := range parts {
		last := at == len(parts)-1
		wanted := folder + part
		key, number := strings.ToLower(wanted), 0
		if last {
			number = n.numbers[key]
		}
		// A folder cannot have the name of a file, so all that is in it moves.
		for found = wanted; n.taken(found, last); found = numbered(wanted, number) {
			number++
		}
		if last {
			n.numbers[key] = number
		}
		n.files[strings.ToLower(found)] = last
		folder = found + "/"
	}
	return found
}

func (n *names) taken(name string, asFile bool) bool {
	file, used := n.files[strings.ToLower(name)]
	return used && (file || asFile)
}

func numbered(name string, number int) string {
	extension := path.Ext(name)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, extension), number, extension)
}

// Plan notes what has to be downloaded for the files that are not skipped. The
// title is the name of the archive without its ending.
func (l *Listing) Plan(skip []int, title string) (*model.Inside, error) {
	skipped := map[int]bool{}
	for _, index := range skip {
		skipped[index] = true
	}
	plan := model.Plan{Total: l.size}
	ranges := slices.Clone(l.always)
	sizes := map[model.Kind]int64{}
	kind := model.Other
	for at, file := range l.Files {
		if skipped[file.Index] {
			continue
		}
		plan.Pick = append(plan.Pick, file.Index)
		plan.Paths = append(plan.Paths, file.Path)
		plan.Unpacked += file.Size
		ranges = append(ranges, l.needs[at]...)
		if l.format == ISO {
			plan.Places = append(plan.Places, l.needs[at])
		}
		one := model.KindOf(file.Path)
		if sizes[one] += file.Size; sizes[one] > sizes[kind] {
			kind = one
		}
	}
	if len(plan.Pick) == 0 {
		return nil, ErrNothing
	}
	if len(ranges) == 0 {
		// Only empty files. There has to be something to download.
		ranges = append(ranges, model.Range{End: min(l.size, 1)})
	}
	plan.Ranges = join(ranges)
	if l.count != nil {
		l.count(&plan)
	}
	if len(plan.Paths) == 1 {
		plan.Paths[0] = path.Base(plan.Paths[0])
	} else {
		plan.Paths = below(plan.Paths, title)
	}
	return &model.Inside{Files: len(plan.Pick), All: len(l.Files), Many: len(plan.Pick) > 1, Kind: kind, Format: l.format, Plan: plan}, nil
}

// below drops the outer folder when it has the same name as the folder that all goes into.
func below(paths []string, title string) []string {
	shorter := []string{}
	for _, one := range paths {
		first, rest, inside := strings.Cut(one, "/")
		if !inside || !strings.EqualFold(first, title) {
			return paths
		}
		shorter = append(shorter, rest)
	}
	return shorter
}

// join puts stretches together that are close to each other.
func join(ranges []model.Range) []model.Range {
	slices.SortFunc(ranges, func(a, b model.Range) int { return int(min(max(a.Start-b.Start, -1), 1)) })
	gaps := []int64{}
	end := ranges[0].End
	for _, r := range ranges[1:] {
		gaps = append(gaps, r.Start-end)
		end = max(end, r.End)
	}
	slices.Sort(gaps)
	gap := smallGap
	if extra := len(ranges) - mostRanges; extra > 0 {
		gap = max(gap, gaps[extra-1])
	}
	joined := ranges[:1]
	for _, r := range ranges[1:] {
		if last := &joined[len(joined)-1]; r.Start-last.End <= gap {
			last.End = max(last.End, r.End)
		} else {
			joined = append(joined, r)
		}
	}
	return slices.Clone(joined)
}
