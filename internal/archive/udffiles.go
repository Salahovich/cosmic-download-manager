package archive

import (
	"encoding/binary"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// file reads where the bytes of a file or folder are.
func (u *udf) file(part int, block int64) (places []model.Range, folder bool, err error) {
	all, at, err := u.blockAt(part, block)
	if err != nil {
		return nil, false, err
	}
	head := 0
	switch {
	case isTag(all, udfFile):
		head = 176
	case isTag(all, udfNewFile):
		head = 216
	default:
		return nil, false, ErrDamaged
	}
	folder = all[27] == udfFolder
	left := binary.LittleEndian.Uint64(all[56:])
	before, length := binary.LittleEndian.Uint32(all[head-8:]), binary.LittleEndian.Uint32(all[head-4:])
	if left > largest || uint64(head)+uint64(before)+uint64(length) > sector {
		return nil, false, ErrDamaged
	}
	start := head + int(before)
	list := all[start : start+int(length)]
	how := all[34] & 7
	if how == 3 {
		// It is so small that it is in here.
		if left > uint64(length) {
			return nil, false, ErrDamaged
		}
		return []model.Range{{Start: at + int64(start), End: at + int64(start) + int64(left)}}, folder, nil
	}
	size := map[byte]int{0: 8, 1: 16}[how]
	if size == 0 {
		return nil, false, ErrMethod
	}
	for steps := 0; left > 0; {
		if steps++; steps > MostFiles || len(list) < size {
			return nil, false, ErrDamaged
		}
		count, from := binary.LittleEndian.Uint32(list), int64(binary.LittleEndian.Uint32(list[4:]))
		in := part
		if how == 1 {
			in = int(binary.LittleEndian.Uint16(list[8:]))
		}
		list = list[size:]
		kind, count := count>>30, count&(1<<30-1)
		if count == 0 {
			return nil, false, ErrDamaged
		}
		switch kind {
		case 3:
			// The list goes on in another block.
			more, _, err := u.blockAt(in, from)
			if err != nil {
				return nil, false, err
			}
			length := binary.LittleEndian.Uint32(more[20:])
			if !isTag(more, udfMore) || length > sector-24 {
				return nil, false, ErrDamaged
			}
			list = more[24 : 24+length]
		case 0:
			taken := min(uint64(count), left)
			found, err := u.place(in, from, int64(taken))
			if err != nil {
				return nil, false, err
			}
			places = append(places, found...)
			left -= taken
		default:
			// A hole, which nobody wrote.
			return nil, false, ErrMethod
		}
	}
	return joinPieces(places), folder, nil
}

// joinPieces makes one of those that follow each other. A piece has at most 1 GB.
func joinPieces(places []model.Range) []model.Range {
	joined := []model.Range{}
	for _, r := range places {
		if last := len(joined) - 1; last >= 0 && joined[last].End == r.Start {
			joined[last].End = r.End
		} else if r.End > r.Start {
			joined = append(joined, r)
		}
	}
	return joined
}

func (u *udf) walk(places []model.Range, folder string, depth int) error {
	if err := u.enter(depth); err != nil {
		return err
	}
	all, err := u.all(places)
	if err != nil {
		return err
	}
	for len(all) >= 38 {
		if !isTag(all, udfName) {
			return ErrDamaged
		}
		flags, name := all[18], int(all[19])
		block, part := int64(binary.LittleEndian.Uint32(all[24:])), int(binary.LittleEndian.Uint16(all[28:]))
		from := 38 + int(binary.LittleEndian.Uint16(all[36:]))
		if from+name > len(all) {
			return ErrDamaged
		}
		title := udfText(all[from : from+name])
		all = all[min((from+name+3)/4*4, len(all)):]
		if flags&(udfDeleted|udfParent) != 0 {
			continue
		}
		inside, isFolder, err := u.file(part, block)
		if err != nil {
			return err
		}
		if isFolder {
			err = u.walk(inside, folder+title+"/", depth+1)
		} else {
			err = u.add(folder+title, inside)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// udfText reads a name, whose first byte says how many bytes a letter has.
func udfText(all []byte) string {
	if len(all) == 0 {
		return ""
	}
	if all[0] == 16 || all[0] == 255 {
		return wide(all[1:])
	}
	letters := []rune{}
	for _, one := range all[1:] {
		letters = append(letters, rune(one))
	}
	return string(letters)
}
