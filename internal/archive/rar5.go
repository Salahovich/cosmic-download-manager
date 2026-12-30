package archive

import (
	"encoding/binary"
	"hash/crc32"
	"io"
)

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
