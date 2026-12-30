package archive

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

const (
	sector = 2048
	// firstSector is where the description of the disc begins.
	firstSector = 16
	// mostSectors is far more than any disc needs to describe itself.
	mostSectors = 64
	// longestFolder is the size of the list of one folder.
	longestFolder = 16 << 20
	mostFolders   = 50_000
	// mostFolderBytes is for all of them together.
	mostFolderBytes = 256 << 20
	deepest         = 100
)

// disc is an ISO file. The files on it are not packed, and each lies in one piece or a few.
type disc struct {
	io.ReaderAt
	size    int64
	found   []onDisc
	folders int
	// taken is how much was read so far.
	taken int64
}

type onDisc struct {
	path   string
	places []model.Range
}

func (d *disc) add(path string, places []model.Range) error {
	for _, r := range places {
		if r.Start < 0 || r.End < r.Start || r.End > d.size {
			return ErrDamaged
		}
	}
	if d.found = append(d.found, onDisc{path, places}); len(d.found) > MostFiles {
		return ErrMany
	}
	return nil
}

// enter is called for each folder, so that a damaged disc cannot lead in circles.
func (d *disc) enter(depth int) error {
	if d.folders++; d.folders > mostFolders || depth > deepest {
		return ErrDamaged
	}
	return nil
}

func (d *disc) read(at, size int64) ([]byte, error) {
	if at < 0 || size < 0 || size > longestFolder || at+size > d.size {
		return nil, ErrDamaged
	}
	if d.taken += size; d.taken > mostFolderBytes {
		return nil, ErrDamaged
	}
	all := make([]byte, size)
	_, err := d.ReadAt(all, at)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return all, err
}

// lookISO reads the folders. A disc can have them in several ways: the newest
// has names of any length and files of any size, so that one comes first.
func lookISO(file *source, size int64) (*Listing, error) {
	d := &disc{ReaderAt: file, size: size}
	hasUDF, hasISO := false, false
	var plain, joliet []byte
	for number := int64(firstSector); number < firstSector+mostSectors; number++ {
		all, err := d.read(number*sector, sector)
		if err != nil {
			break
		}
		kind := string(all[1:6])
		switch {
		case kind == "NSR02" || kind == "NSR03":
			hasUDF = true
		case kind == "CD001" && all[0] == 1:
			hasISO, plain = true, all
		case kind == "CD001" && all[0] == 2 && all[88] == '%' && all[89] == '/' && strings.IndexByte("@CE", all[90]) >= 0:
			joliet = all
		case kind != "CD001" && kind != "BEA01" && kind != "TEA01" && kind != "BOOT2":
			number = firstSector + mostSectors
		}
	}
	var err error
	switch {
	case hasUDF:
		err = d.readUDF()
	case hasISO:
		err = d.readISO(plain, joliet)
	default:
		err = ErrDamaged
	}
	if err != nil {
		return nil, err
	}
	l := &Listing{}
	for index, one := range d.found {
		var length int64
		for _, r := range one.places {
			length += r.End - r.Start
		}
		if err := l.add(model.TorrentFile{Index: index, Path: one.path, Size: length, Packed: length}, one.places...); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func unpackISO(ctx context.Context, from *os.File, plan model.Plan, folder string) error {
	for at := range plan.Pick {
		pieces := []io.Reader{}
		var size int64
		for _, r := range plan.Places[at] {
			pieces = append(pieces, io.NewSectionReader(file{plan.Ranges, from}, r.Start, r.End-r.Start))
			size += r.End - r.Start
		}
		if err := save(ctx, io.MultiReader(pieces...), inFolder(folder, plan.Paths[at]), size, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}
