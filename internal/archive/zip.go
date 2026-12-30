package archive

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"golang.org/x/sync/errgroup"
)

const (
	// headerSize is the fixed part before each file. Its name and more follow.
	headerSize = 30
	most16     = 1<<16 - 1
	// A few numbers can follow a file.
	afterSize = 24
	encrypted = 1
	// zipWorkers is how many files are unpacked at the same time.
	zipWorkers = 4
)

// headers answers for the header of a file, which is not worth a request.
type headers struct {
	io.ReaderAt
	// at is where it was looked for.
	at     int64
	asking bool
}

func (h *headers) ReadAt(p []byte, at int64) (int, error) {
	if h.asking {
		// The package zip keeps this number to itself, but it comes here to read
		// the header. An empty one is enough for it.
		h.at = at
		clear(p)
		if len(p) >= 4 {
			binary.LittleEndian.PutUint32(p, 0x04034b50)
		}
		return len(p), nil
	}
	return h.ReaderAt.ReadAt(p, at)
}

// lookZIP reads the list at the end, which says what is in the file and where.
func lookZIP(file *source, size int64) (*Listing, error) {
	from := &headers{ReaderAt: file}
	content, err := zip.NewReader(from, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	contents := min(file.lowest, size)
	from.asking = true
	l := &Listing{always: []model.Range{{Start: contents, End: size}}}
	for index, f := range content.File {
		if !f.Mode().IsRegular() || strings.HasSuffix(f.Name, "/") {
			continue
		}
		switch {
		case f.Flags&encrypted != 0:
			return nil, ErrPassword
		case f.Method != zip.Store && f.Method != zip.Deflate:
			return nil, ErrMethod
		case f.UncompressedSize64 > largest || f.CompressedSize64 > largest:
			return nil, zip.ErrFormat
		}
		if _, err := f.DataOffset(); err != nil {
			return nil, err
		}
		end := from.at + headerSize + 2*most16 + int64(f.CompressedSize64) + afterSize
		if from.at < 0 || from.at+headerSize+int64(f.CompressedSize64) > size {
			return nil, zip.ErrFormat
		}
		one := model.TorrentFile{Index: index, Path: f.Name, Size: int64(f.UncompressedSize64), Packed: int64(f.CompressedSize64)}
		if err := l.add(one, model.Range{Start: from.at, End: min(end, size)}); err != nil {
			return nil, err
		}
	}
	// A file ends at the latest where the next one begins.
	starts := []int64{contents}
	for _, needs := range l.needs {
		starts = append(starts, needs[0].Start)
	}
	slices.Sort(starts)
	for _, needs := range l.needs {
		if next, _ := slices.BinarySearch(starts, needs[0].Start+1); next < len(starts) {
			needs[0].End = min(needs[0].End, starts[next])
		}
	}
	return l, nil
}

func unpackZIP(ctx context.Context, from *os.File, plan model.Plan, folder string) error {
	content, err := zip.NewReader(file{plan.Ranges, from}, plan.Total)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return damaged{err}
	}
	group, working := errgroup.WithContext(ctx)
	group.SetLimit(zipWorkers)
	for at, index := range plan.Pick {
		if working.Err() != nil {
			break
		}
		if index >= len(content.File) {
			return errors.Join(damaged{zip.ErrFormat}, group.Wait())
		}
		group.Go(func() error {
			one := content.File[index]
			reader, err := one.Open()
			if err != nil {
				return damaged{err}
			}
			defer reader.Close()
			return save(working, reader, inFolder(folder, plan.Paths[at]), int64(one.UncompressedSize64), one.Modified)
		})
	}
	return group.Wait()
}
