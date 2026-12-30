package archive

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"slices"
	"unicode/utf16"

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

// numbers reads the fields of a header. After its end there are only zeros, and short is true.
type numbers struct {
	rest  []byte
	short bool
}

func (n *numbers) take(count uint64) []byte {
	if count > uint64(len(n.rest)) {
		n.short = true
		n.rest = nil
		return nil
	}
	taken := n.rest[:count]
	n.rest = n.rest[count:]
	return taken
}

func (n *numbers) fixed(count uint64) uint64 {
	var all [8]byte
	copy(all[:], n.take(count))
	return binary.LittleEndian.Uint64(all[:])
}

func (n *numbers) next() uint64 {
	value, count := binary.Uvarint(n.rest)
	if count <= 0 {
		n.short = true
		n.rest = nil
		return 0
	}
	n.rest = n.rest[count:]
	return value
}

// The header types and flags of version 5.
const (
	newMain, newFile, newService, newPassword, newEnd = 1, 2, 3, 4, 5

	newHasExtra, newHasData, newSplit              = 0x01, 0x02, 0x08 | 0x10
	newVolume                                      = 0x01
	newLocator, newQuick                           = 1, 0x01
	newIsFolder, newHasTime, newHasSum, newNoSize  = 0x01, 0x02, 0x04, 0x08
	newExtraPassword, newExtraLink, newWindowsLink = 1, 5, 3
	newFollows                                     = 0x40
)

// newHeader is a header of version 5, without its extra fields.
type newHeader struct {
	kind   uint64
	flags  uint64
	fields numbers
	extra  map[uint64]numbers
	// size is that of the header, and data that of what follows it.
	size, data int64
}

func parseNew(all []byte, prefix int) (*newHeader, error) {
	if crc32.ChecksumIEEE(all[4:]) != binary.LittleEndian.Uint32(all) {
		return nil, ErrDamaged
	}
	from := numbers{rest: all[prefix:]}
	h := &newHeader{size: int64(len(all)), extra: map[uint64]numbers{}}
	h.kind, h.flags = from.next(), from.next()
	var extra uint64
	if h.flags&newHasExtra != 0 {
		extra = from.next()
	}
	if h.flags&newHasData != 0 {
		h.data = int64(from.next())
	}
	if from.short || h.data < 0 || h.data > largest || extra > uint64(len(from.rest)) {
		return nil, ErrDamaged
	}
	h.fields = numbers{rest: from.take(uint64(len(from.rest)) - extra)}
	for len(from.rest) > 0 && !from.short {
		record := numbers{rest: from.take(from.next())}
		kind := record.next()
		h.extra[kind] = record
	}
	return h, nil
}

// headerAt reads a header of version 5.
func headerAt(file io.ReaderAt, at, size int64) (*newHeader, error) {
	// Four bytes of checksum, and its length in at most three.
	short := make([]byte, 7)
	if at < 0 || at+int64(len(short)) > size {
		return nil, ErrDamaged
	}
	if _, err := file.ReadAt(short, at); err != nil {
		return nil, err
	}
	length, count := binary.Uvarint(short[4:])
	if count <= 0 || length == 0 || length > longestHeader || at+4+int64(count)+int64(length) > size {
		return nil, ErrDamaged
	}
	all := make([]byte, 4+count+int(length))
	if _, err := file.ReadAt(all, at); err != nil {
		return nil, err
	}
	return parseNew(all, 4+count)
}

func walkNew(file io.ReaderAt, size int64) (first int64, files []packedFile, err error) {
	at := int64(len(newRAR))
	begin, err := headerAt(file, at, size)
	if err != nil {
		return 0, nil, err
	}
	if begin.kind == newPassword {
		return 0, nil, ErrPassword
	}
	if begin.kind != newMain {
		return 0, nil, ErrDamaged
	}
	if begin.fields.next()&newVolume != 0 {
		return 0, nil, ErrSplit
	}
	var quick map[int64]*newHeader
	if locator, ok := begin.extra[newLocator]; ok && locator.next()&newQuick != 0 {
		if distance := int64(locator.next()); distance > 0 && distance < size {
			quick = quickHeaders(file, at+distance, size)
		}
	}
	at += begin.size + begin.data
	first = at
	for at < size {
		h := quick[at]
		if h == nil {
			if h, err = headerAt(file, at, size); err != nil {
				return 0, nil, err
			}
		}
		end := at + h.size + h.data
		if end > size {
			return 0, nil, ErrDamaged
		}
		switch h.kind {
		case newEnd:
			return first, files, nil
		case newPassword:
			return 0, nil, ErrPassword
		case newFile:
			one, err := fileOfNew(h)
			if err != nil {
				return 0, nil, err
			}
			one.head, one.end = at, end
			if files = append(files, one); len(files) > MostFiles {
				return 0, nil, ErrMany
			}
		}
		at = end
	}
	return first, files, nil
}

func fileOfNew(h *newHeader) (packedFile, error) {
	if h.flags&newSplit != 0 {
		return packedFile{}, ErrSplit
	}
	if _, ok := h.extra[newExtraPassword]; ok {
		return packedFile{}, ErrPassword
	}
	from := h.fields
	flags, size := from.next(), from.next()
	from.next()
	if flags&newHasTime != 0 {
		from.fixed(4)
	}
	if flags&newHasSum != 0 {
		from.fixed(4)
	}
	method := from.next()
	from.next()
	name := from.take(from.next())
	points, link := h.extra[newExtraLink]
	if link && points.next() > newWindowsLink {
		// It stands for another file in here, and has nothing itself.
		return packedFile{}, ErrMethod
	}
	version := method & 0x3f
	one := packedFile{
		name: string(name), size: int64(size), follows: method&newFollows != 0, stored: method>>7&7 == 0,
		folder: flags&newIsFolder != 0 || link, memory: 0x20000 << (method >> 10 & 0x1f),
	}
	if version == 1 {
		one.memory += one.memory / 32 * int64(method>>15&0x1f)
	}
	switch {
	case from.short || size > largest:
		return one, ErrDamaged
	case !one.folder && (version > 1 || flags&newNoSize != 0):
		return one, ErrMethod
	}
	// A folder has no bytes, so it needs nothing.
	one.stored = one.stored || one.folder || h.data == 0
	return one, nil
}

// quickHeaders reads the copies of headers at the end. When they make no sense, there are none.
func quickHeaders(file io.ReaderAt, at, size int64) map[int64]*newHeader {
	begin, err := headerAt(file, at, size)
	if err != nil || begin.kind != newService || begin.data > mostQuick || at+begin.size+begin.data > size {
		return nil
	}
	all := make([]byte, begin.data)
	if _, err := file.ReadAt(all, at+begin.size); err != nil {
		return nil
	}
	found := map[int64]*newHeader{}
	from := numbers{rest: all}
	for len(from.rest) > 7 {
		sum := uint32(from.fixed(4))
		before := from.rest
		length := from.next()
		record := numbers{rest: from.take(length)}
		if from.short || crc32.ChecksumIEEE(before[:len(before)-len(from.rest)]) != sum {
			break
		}
		record.next()
		distance := int64(record.next())
		copied := record.take(record.next())
		if record.short || len(copied) < 7 {
			break
		}
		_, count := binary.Uvarint(copied[4:])
		if count <= 0 {
			break
		}
		if h, err := parseNew(copied, 4+count); err == nil {
			found[at-distance] = h
		}
	}
	return found
}

// The header types and flags of the versions before.
const (
	oldMain, oldFile, oldEnd = 0x73, 0x74, 0x7b

	oldHasData                                      = 0x8000
	oldVolume, oldPassword                          = 0x0001, 0x0080
	oldSplit, oldFilePassword, oldFollows, oldLarge = 0x0001 | 0x0002, 0x0004, 0x0010, 0x0100
	oldUnicode, oldFolder                           = 0x0200, 0x00e0
	oldStored, oldLink, oldUnix                     = 0x30, 0xa000, 3
)

func walkOld(file io.ReaderAt, size int64) (first int64, files []packedFile, err error) {
	for at := int64(len(oldRAR)); at+7 <= size; {
		short := make([]byte, 7)
		if _, err := file.ReadAt(short, at); err != nil {
			return 0, nil, err
		}
		from := numbers{rest: short[2:]}
		kind, flags, length := from.fixed(1), from.fixed(2), from.fixed(2)
		if length < 7 || at+int64(length) > size || (first == 0) != (kind == oldMain) {
			return 0, nil, ErrDamaged
		}
		if kind == oldEnd {
			break
		}
		all := make([]byte, length)
		if _, err := file.ReadAt(all, at); err != nil {
			return 0, nil, err
		}
		end := at + int64(length)
		switch {
		case kind == oldMain && flags&oldPassword != 0:
			return 0, nil, ErrPassword
		case kind == oldMain && flags&oldVolume != 0:
			return 0, nil, ErrSplit
		case kind == oldMain:
			first = end
		case kind == oldFile:
			one, data, err := fileOfOld(flags, all)
			if err != nil {
				return 0, nil, err
			}
			end += data
			one.head, one.end = at, end
			if files = append(files, one); len(files) > MostFiles {
				return 0, nil, ErrMany
			}
		case flags&oldHasData != 0:
			from = numbers{rest: all[7:]}
			end += int64(from.fixed(4))
		}
		if end > size {
			return 0, nil, ErrDamaged
		}
		at = end
	}
	if first == 0 {
		return 0, nil, ErrDamaged
	}
	return first, files, nil
}

func fileOfOld(flags uint64, all []byte) (one packedFile, data int64, err error) {
	switch {
	case flags&oldFilePassword != 0:
		return one, 0, ErrPassword
	case flags&oldSplit != 0:
		return one, 0, ErrSplit
	}
	from := numbers{rest: all[7:]}
	packed, size, system := from.fixed(4), from.fixed(4), from.fixed(1)
	from.fixed(8)
	version, method, length, attributes := from.fixed(1), from.fixed(1), from.fixed(2), from.fixed(4)
	if flags&oldLarge != 0 {
		packed |= from.fixed(4) << 32
		size |= from.fixed(4) << 32
	} else if size == 1<<32-1 {
		return one, 0, ErrMethod
	}
	name := from.take(length)
	if from.short || packed > largest || size > largest {
		return one, 0, ErrDamaged
	}
	one = packedFile{name: string(name), size: int64(size), follows: flags&oldFollows != 0, stored: method == oldStored}
	if flags&oldUnicode != 0 {
		one.name = unicodeName(name)
	}
	one.folder = flags&oldFolder == oldFolder || system == oldUnix && attributes&0xf000 == oldLink
	if !one.folder && !one.stored && version != 20 && version != 26 && version != 29 {
		return one, 0, ErrMethod
	}
	one.stored = one.stored || one.folder || packed == 0
	return one, int64(packed), nil
}

// unicodeName reads a name that is there twice: in the letters of an old
// computer, and after that how the real one differs from it.
func unicodeName(name []byte) string {
	plain, coded, both := bytes.Cut(name, []byte{0})
	if !both {
		return string(name)
	}
	from := numbers{rest: coded}
	high := uint16(from.fixed(1)) << 8
	found := []uint16{}
	for flags, left := byte(0), 0; len(found) < len(plain) && len(from.rest) > 0; flags, left = flags<<2, left-1 {
		if left == 0 {
			flags, left = byte(from.fixed(1)), 4
		}
		switch flags >> 6 {
		case 0:
			found = append(found, uint16(from.fixed(1)))
		case 1:
			found = append(found, uint16(from.fixed(1))|high)
		case 2:
			found = append(found, uint16(from.fixed(2)))
		case 3:
			count := from.fixed(1)
			same := plain[len(found):]
			same = same[:min(len(same), int(count&0x7f)+2)]
			var add byte
			var above uint16
			if count&0x80 != 0 {
				add, above = byte(from.fixed(1)), high
			}
			for _, letter := range same {
				found = append(found, uint16(letter+add)|above)
			}
		}
	}
	return string(utf16.Decode(found))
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
