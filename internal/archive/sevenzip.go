package archive

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"reflect"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/bodgit/sevenzip"
	"golang.org/x/sync/errgroup"
)

const (
	// startSize is what a 7z file begins with. It says where the list at the end is.
	startSize = 32
	// A block can need much memory, so only a few are unpacked at the same time.
	blockWorkers = 2
)

// The ways to pack that the package sevenzip knows, except for those with a password.
var known = []string{
	"\x00", "\x03", "\x04", "\x05", "\x07", "\x08", "\x09", "\x0a", "\x21", "\x03\x01\x01", "\x03\x03\x01\x03", "\x03\x03\x01\x1b",
	"\x03\x03\x02\x05", "\x03\x03\x05\x01", "\x03\x03\x07\x01", "\x03\x03\x08\x05", "\x03\x04\x01", "\x04\x01\x08", "\x04\x02\x02",
	"\x04\xf7\x11\x01", "\x04\xf7\x11\x02", "\x04\xf7\x11\x04",
}

const (
	methodAES   = "\x06\xf1\x07\x01"
	methodLZMA  = "\x03\x01\x01"
	methodLZMA2 = "\x21"
)

// lookSevenZip reads the list at the end. The files are packed together in
// blocks, and nobody can tell where in its block a file is. So a file needs all of it.
func lookSevenZip(file *source, size int64) (*Listing, error) {
	start := make([]byte, startSize)
	if _, err := file.ReadAt(start, 0); err != nil || string(start[:6]) != "7z\xbc\xaf\x27\x1c" {
		return nil, errors.Join(ErrDamaged, err)
	}
	file.lowest = size
	content, err := sevenzip.NewReader(outsideOf{file, startSize}, size)
	if err != nil {
		var read *sevenzip.ReadError
		if errors.As(err, &read) && read.Encrypted {
			return nil, ErrPassword
		}
		return nil, errors.Join(ErrDamaged, err)
	}
	blocks, err := blocksOf(content)
	if err != nil {
		return nil, err
	}
	contents := min(file.lowest, size)
	if len(blocks) > 0 {
		contents = min(contents, blocks[len(blocks)-1].End)
	}
	l := &Listing{always: []model.Range{{End: startSize}, {Start: contents, End: size}}}
	together := map[int]int{}
	for _, f := range content.File {
		if f.UncompressedSize > 0 {
			together[f.Stream]++
		}
	}
	for index, f := range content.File {
		if !f.FileInfo().Mode().IsRegular() {
			continue
		}
		if f.UncompressedSize > largest {
			return nil, ErrDamaged
		}
		one := model.TorrentFile{Index: index, Path: f.Name, Size: int64(f.UncompressedSize)}
		needs := []model.Range{}
		if one.Size > 0 {
			if f.Stream < 0 || f.Stream >= len(blocks) || blocks[f.Stream].End > contents {
				return nil, ErrDamaged
			}
			block := blocks[f.Stream]
			one.Packed, needs = block.End-block.Start, append(needs, block)
			if together[f.Stream] > 1 {
				one.Block = f.Stream + 1
			}
		}
		if err := l.add(one, needs...); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// outsideOf notes only what is read after the start.
type outsideOf struct {
	*source
	start int64
}

func (o outsideOf) ReadAt(p []byte, at int64) (int, error) {
	if at < o.start {
		return o.source.ReaderAt.ReadAt(p, at)
	}
	return o.source.ReadAt(p, at)
}

// blocksOf finds where each block is, and whether it can be unpacked. The package
// sevenzip has read all of that, but keeps it to itself. A test notices when a new
// version of it has other names.
func blocksOf(content *sevenzip.Reader) (blocks []model.Range, err error) {
	defer func() {
		if recover() != nil {
			blocks, err = nil, ErrMethod
		}
	}()
	streams := reflect.ValueOf(content).Elem().FieldByName("si")
	if streams.IsNil() || streams.Elem().FieldByName("packInfo").IsNil() {
		return nil, nil
	}
	packs := streams.Elem().FieldByName("packInfo").Elem()
	sizes, at := packs.FieldByName("size"), int64(startSize+packs.FieldByName("position").Uint())
	folders := streams.Elem().FieldByName("unpackInfo").Elem().FieldByName("folder")
	next := 0
	for index := range folders.Len() {
		folder := folders.Index(index).Elem()
		coders := folder.FieldByName("coder")
		for one := range coders.Len() {
			coder := coders.Index(one).Elem()
			method, properties := string(coder.FieldByName("id").Bytes()), coder.FieldByName("properties").Bytes()
			if method == methodAES {
				return nil, ErrPassword
			}
			if !slices.Contains(known, method) {
				return nil, ErrMethod
			}
			if memoryOf(method, properties) > mostMemory {
				return nil, ErrMemory
			}
		}
		block := model.Range{Start: at, End: at}
		for range folder.FieldByName("packedStreams").Uint() {
			size := sizes.Index(next).Uint()
			if size > largest {
				return nil, ErrDamaged
			}
			block.End += int64(size)
			next++
		}
		at = block.End
		blocks = append(blocks, block)
	}
	return blocks, nil
}

// memoryOf is how much of the last bytes have to be kept to unpack the next ones.
func memoryOf(method string, properties []byte) int64 {
	switch {
	case method == methodLZMA && len(properties) >= 5:
		return int64(binary.LittleEndian.Uint32(properties[1:]))
	case method == methodLZMA2 && len(properties) >= 1:
		return int64(2|properties[0]&1) << (properties[0]/2 + 11)
	}
	return 0
}

func unpackSevenZip(ctx context.Context, from *os.File, plan model.Plan, folder string) error {
	content, err := sevenzip.NewReader(stoppingAt{ctx, file{plan.Ranges, from}}, plan.Total)
	if err != nil {
		return failed(ctx, err)
	}
	// Those in the same block follow each other, so that nothing is unpacked twice.
	blocks := map[int][]int{}
	for at, index := range plan.Pick {
		if index >= len(content.File) {
			return damaged{ErrDamaged}
		}
		stream := -1
		if one := content.File[index]; one.UncompressedSize > 0 {
			stream = one.Stream
		}
		blocks[stream] = append(blocks[stream], at)
	}
	group, working := errgroup.WithContext(ctx)
	group.SetLimit(blockWorkers)
	for _, block := range blocks {
		group.Go(func() error {
			for _, at := range block {
				if err := unpackOne(working, content.File[plan.Pick[at]], inFolder(folder, plan.Paths[at])); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return group.Wait()
}

func unpackOne(ctx context.Context, one *sevenzip.File, target string) error {
	reader, err := one.Open()
	if err != nil {
		return failed(ctx, err)
	}
	defer reader.Close()
	sum := crc32.NewIEEE()
	if err := save(ctx, io.TeeReader(reader, sum), target, int64(one.UncompressedSize), one.Modified); err != nil {
		return err
	}
	if one.CRC32 != 0 && sum.Sum32() != one.CRC32 {
		return damaged{errChecksum}
	}
	return nil
}
