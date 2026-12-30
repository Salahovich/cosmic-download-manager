package archive

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// record is one line in the list of a folder.
type record struct {
	name   string
	place  model.Range
	flags  byte
	system []byte
}

const (
	isFolder, isAssociated, goesOn = 0x02, 0x04, 0x80
	// rootAt is where the first folder is described, in this many bytes.
	rootAt, rootSize = 156, 34
	shortestRecord   = 33
)

// tree reads the folders in one of the three ways an ISO 9660 disc can have.
type tree struct {
	*disc
	block  int64
	joliet bool
	// long is true when the names are in the fields for Unix, which begin after so many bytes.
	long bool
	skip int
}

func (d *disc) readISO(plain, joliet []byte) error {
	t := &tree{disc: d, block: int64(binary.LittleEndian.Uint16(plain[128:]))}
	if t.block < 512 || t.block > sector {
		return ErrDamaged
	}
	root := t.parse(plain[rootAt : rootAt+rootSize])
	first, err := t.list(root.place)
	if err != nil {
		return err
	}
	// The first line is the folder itself, and says whether there are fields for Unix.
	if len(first) > 0 && len(first[0].system) >= 7 && string(first[0].system[:2]) == "SP" && first[0].system[4] == 0xbe {
		t.long, t.skip = true, int(first[0].system[6])
	}
	if !t.long && joliet != nil {
		t.joliet = true
		root = t.parse(joliet[rootAt : rootAt+rootSize])
	}
	return t.walk(root.place, "", 0)
}

func (t *tree) parse(line []byte) record {
	start := (int64(binary.LittleEndian.Uint32(line[2:])) + int64(line[1])) * t.block
	r := record{place: model.Range{Start: start, End: start + int64(binary.LittleEndian.Uint32(line[10:]))}, flags: line[25]}
	length := int(line[32])
	if shortestRecord+length > len(line) {
		return r
	}
	name := line[shortestRecord : shortestRecord+length]
	r.name = string(name)
	if t.joliet && length > 1 {
		r.name = wide(name)
	}
	if after := shortestRecord + length + (length+1)%2; after < len(line) {
		r.system = line[after:]
	}
	return r
}

// wide reads text with two bytes for each letter, the high one first.
func wide(text []byte) string {
	letters := []uint16{}
	for ; len(text) >= 2; text = text[2:] {
		letters = append(letters, binary.BigEndian.Uint16(text))
	}
	return string(utf16.Decode(letters))
}

func (t *tree) list(place model.Range) ([]record, error) {
	all, err := t.read(place.Start, place.End-place.Start)
	if err != nil {
		return nil, err
	}
	lines := []record{}
	for at := 0; at < len(all); {
		length := int(all[at])
		if length == 0 {
			// A line does not go over the end of a sector.
			at = (at/sector + 1) * sector
			continue
		}
		if length < shortestRecord || at+length > len(all) {
			return nil, ErrDamaged
		}
		lines = append(lines, t.parse(all[at:at+length]))
		at += length
	}
	return lines, nil
}

func (t *tree) walk(place model.Range, folder string, depth int) error {
	if err := t.enter(depth); err != nil {
		return err
	}
	lines, err := t.list(place)
	if err != nil {
		return err
	}
	var pieces []model.Range
	for _, line := range lines {
		if line.name == "\x00" || line.name == "\x01" || line.flags&isAssociated != 0 {
			continue
		}
		unix, err := t.unix(line.system)
		if err != nil {
			return err
		}
		if unix.hidden {
			continue
		}
		name := unix.name
		if name == "" {
			name, _, _ = strings.Cut(line.name, ";")
			name = strings.TrimSuffix(name, ".")
		}
		switch {
		case unix.moved > 0:
			// It is too deep, and lies somewhere else.
			at := unix.moved * t.block
			first, err := t.read(at, rootSize)
			if err != nil {
				return err
			}
			if err := t.walk(t.parse(first).place, folder+name+"/", depth+1); err != nil {
				return err
			}
		case line.flags&isFolder != 0:
			if err := t.walk(line.place, folder+name+"/", depth+1); err != nil {
				return err
			}
		default:
			// A file of more than 4 GB has several lines.
			if line.place.End > line.place.Start {
				pieces = append(pieces, line.place)
			}
			if line.flags&goesOn != 0 {
				continue
			}
			if err := t.add(folder+name, pieces); err != nil {
				return err
			}
			pieces = nil
		}
	}
	return nil
}

// forUnix is what the fields for Unix say about a line.
type forUnix struct {
	name string
	// hidden is true for a link, and for a folder that is only here because it was too deep elsewhere.
	hidden bool
	// moved is where such a folder is.
	moved int64
}

func (t *tree) unix(fields []byte) (found forUnix, err error) {
	if !t.long || len(fields) < t.skip {
		return found, nil
	}
	fields = fields[t.skip:]
	// The fields can go on somewhere else a few times.
	for range deepest {
		var more []byte
		for len(fields) >= 4 {
			length := int(fields[2])
			if length < 4 || length > len(fields) {
				break
			}
			field := fields[:length]
			fields = fields[length:]
			switch string(field[:2]) {
			case "NM":
				if length > 5 && field[4]&^1 == 0 {
					found.name += string(field[5:])
				}
			case "SL", "RE":
				found.hidden = true
			case "ZF":
				return found, ErrMethod
			case "CL":
				if length >= 12 {
					found.moved = int64(binary.LittleEndian.Uint32(field[4:]))
				}
			case "CE":
				if length >= 28 {
					at := int64(binary.LittleEndian.Uint32(field[4:]))*t.block + int64(binary.LittleEndian.Uint32(field[12:]))
					if more, err = t.read(at, int64(binary.LittleEndian.Uint32(field[20:]))); err != nil {
						return found, err
					}
				}
			}
		}
		if more == nil {
			break
		}
		fields = more
	}
	return found, nil
}
