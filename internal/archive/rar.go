package archive

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/nwaples/rardecode/v2"
)

const (
	oldRAR = "Rar!\x1a\x07\x00"
	newRAR = "Rar!\x1a\x07\x01\x00"
	// longestHeader is what version 5 allows.
	longestHeader = 2 << 20
	// mostQuick is far more than the copies of all headers need.
	mostQuick = 32 << 20
)

// packedFile is what the header of a file in a RAR file says.
type packedFile struct {
	name string
	size int64
	// head is where its header begins, and end where its bytes end.
	head, end int64
	// follows is true when the files before it are needed to unpack it.
	follows bool
	// stored is true when it is not packed.
	stored bool
	// folder is also true for links, which have nothing of their own.
	folder bool
	memory int64
}

// lookRAR jumps from the header of one file to the next. There is no list, but
// version 5 can have copies of the headers at its end.
func lookRAR(file *source, size int64) (*Listing, error) {
	start := make([]byte, len(newRAR))
	if _, err := file.ReadAt(start, 0); err != nil {
		return nil, errors.Join(ErrDamaged, err)
	}
	var first int64
	var files []packedFile
	var err error
	switch {
	case string(start) == newRAR:
		first, files, err = walkNew(file, size)
	case string(start[:len(oldRAR)]) == oldRAR:
		first, files, err = walkOld(file, size)
	default:
		err = ErrDamaged
	}
	if err != nil {
		return nil, err
	}
	l := &Listing{always: []model.Range{{End: first}}}
	// Files that follow each other are a block. It begins with the last file that needs nothing before it.
	block, begin := 0, first
	for index, one := range files {
		if one.memory > mostMemory && (one.follows || one.size > mostMemory) {
			return nil, ErrMemory
		}
		if !one.follows && !one.stored {
			block, begin = block+1, one.head
		}
		if one.folder {
			continue
		}
		found := model.TorrentFile{Index: index, Path: one.name, Size: one.size, Packed: one.end - one.head}
		needs := model.Range{Start: one.head, End: one.end}
		if one.follows || !one.stored {
			needs.Start = begin
			found.Block, found.Packed = block, one.end-begin
		}
		if err := l.add(found, needs); err != nil {
			return nil, err
		}
	}
	alone := map[int]int{}
	for _, one := range l.Files {
		alone[one.Block]++
	}
	for at := range l.Files {
		if alone[l.Files[at].Block] == 1 {
			l.Files[at].Block = 0
		}
	}
	// The stretches one after another are a RAR file themselves, with fewer files. So they are counted in that one.
	l.count = func(plan *model.Plan) {
		numbers, number := map[int]int{}, 0
		for index, one := range files {
			if _, _, ok := layout(plan.Ranges).inner(one.head); ok {
				numbers[index] = number
				number++
			}
		}
		for at, index := range plan.Pick {
			plan.Pick[at] = numbers[index]
		}
	}
	return l, nil
}

func unpackRAR(ctx context.Context, from *os.File, plan model.Plan, folder string) error {
	content, err := rardecode.NewReader(io.NewSectionReader(stoppingAt{ctx, from}, 0, Size(plan)), rardecode.MaxDictionarySize(mostMemory))
	if err != nil {
		return failed(ctx, err)
	}
	places := map[int]int{}
	for at, number := range plan.Pick {
		places[number] = at
	}
	for number := range slices.Max(plan.Pick) + 1 {
		one, err := content.Next()
		if err != nil {
			return failed(ctx, err)
		}
		at, wanted := places[number]
		if !wanted {
			continue
		}
		// It compares the checksum itself.
		if err := save(ctx, content, inFolder(folder, plan.Paths[at]), one.UnPackedSize, one.ModificationTime); err != nil {
			return err
		}
	}
	return nil
}
