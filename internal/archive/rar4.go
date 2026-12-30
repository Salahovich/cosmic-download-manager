package archive

import (
	"bytes"
	"io"
	"unicode/utf16"
)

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
