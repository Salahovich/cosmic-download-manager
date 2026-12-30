package archive

import (
	"encoding/binary"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// The kinds of descriptions on a UDF disc, which is what Windows and films come on.
const (
	udfAnchor, udfPartition, udfVolume, udfEnd = 2, 5, 6, 8

	udfSet, udfName, udfMore, udfFile, udfNewFile = 256, 257, 258, 261, 266

	udfDeleted, udfParent = 0x04, 0x08
	udfFolder             = 4
)

// partition turns the numbers of blocks into places.
type partition struct {
	start int64
	// through has the places of a file that all blocks are in. Discs since version 2.50 have that for the folders.
	through []model.Range
}

type udf struct {
	*disc
	partitions []partition
}

// place finds blocks. They can be in several pieces.
func (u *udf) place(part int, block, length int64) ([]model.Range, error) {
	if part >= len(u.partitions) {
		return nil, ErrDamaged
	}
	p := u.partitions[part]
	at := block * sector
	if p.through == nil {
		at += p.start * sector
		return []model.Range{{Start: at, End: at + length}}, nil
	}
	found := []model.Range{}
	for _, r := range p.through {
		size := r.End - r.Start
		if at < size && length > 0 {
			part := min(length, size-at)
			found = append(found, model.Range{Start: r.Start + at, End: r.Start + at + part})
			length -= part
			at += part
		}
		at -= size
	}
	if length > 0 {
		return nil, ErrDamaged
	}
	return found, nil
}

func (u *udf) all(places []model.Range) ([]byte, error) {
	found := []byte{}
	for _, r := range places {
		piece, err := u.read(r.Start, r.End-r.Start)
		if err != nil {
			return nil, err
		}
		if found = append(found, piece...); len(found) > longestFolder {
			return nil, ErrDamaged
		}
	}
	return found, nil
}

func (u *udf) blockAt(part int, block int64) ([]byte, int64, error) {
	places, err := u.place(part, block, sector)
	if err != nil {
		return nil, 0, err
	}
	all, err := u.all(places)
	return all, places[0].Start, err
}

// isTag checks the first bytes of a description.
func isTag(all []byte, kind uint16) bool {
	var sum byte
	for at, one := range all[:16] {
		if at != 4 {
			sum += one
		}
	}
	return sum == all[4] && binary.LittleEndian.Uint16(all) == kind
}

func (d *disc) readUDF() error {
	u := &udf{disc: d}
	anchor, err := u.read(256*sector, sector)
	if err == nil && !isTag(anchor, udfAnchor) {
		anchor, err = u.read((d.size/sector-1)*sector, sector)
	}
	if err != nil {
		return err
	}
	if !isTag(anchor, udfAnchor) {
		return ErrDamaged
	}
	length, at := binary.LittleEndian.Uint32(anchor[16:]), int64(binary.LittleEndian.Uint32(anchor[20:]))
	starts := map[uint16]int64{}
	var volume []byte
	for number := range int64(min(length/sector, mostSectors)) {
		all, err := u.read((at+number)*sector, sector)
		if err != nil {
			return err
		}
		if isTag(all, udfPartition) {
			starts[binary.LittleEndian.Uint16(all[22:])] = int64(binary.LittleEndian.Uint32(all[188:]))
		}
		if isTag(all, udfVolume) {
			volume = all
		}
		if isTag(all, udfEnd) {
			break
		}
	}
	if volume == nil || binary.LittleEndian.Uint32(volume[212:]) != sector {
		return ErrMethod
	}
	if err := u.mapAll(volume, starts); err != nil {
		return err
	}
	set, _, err := u.blockAt(int(binary.LittleEndian.Uint16(volume[256:])), int64(binary.LittleEndian.Uint32(volume[252:])))
	if err != nil {
		return err
	}
	if !isTag(set, udfSet) {
		return ErrDamaged
	}
	places, _, err := u.file(int(binary.LittleEndian.Uint16(set[408:])), int64(binary.LittleEndian.Uint32(set[404:])))
	if err != nil {
		return err
	}
	return u.walk(places, "", 0)
}

// mapAll reads which partitions there are.
func (u *udf) mapAll(volume []byte, starts map[uint16]int64) error {
	maps := volume[440:]
	for range min(binary.LittleEndian.Uint32(volume[268:]), 8) {
		if len(maps) < 6 || int(maps[1]) < 6 || int(maps[1]) > len(maps) {
			return ErrDamaged
		}
		one := maps[:maps[1]]
		maps = maps[maps[1]:]
		if one[0] == 1 {
			start, ok := starts[binary.LittleEndian.Uint16(one[4:])]
			if !ok {
				return ErrDamaged
			}
			u.partitions = append(u.partitions, partition{start: start})
			continue
		}
		if one[0] != 2 || len(one) < 44 || !strings.HasPrefix(string(one[5:]), "*UDF Metadata Partition") {
			return ErrMethod
		}
		// The blocks of this one are in a file on the other.
		start, ok := starts[binary.LittleEndian.Uint16(one[38:])]
		if !ok {
			return ErrDamaged
		}
		u.partitions = append(u.partitions, partition{start: start})
		last := len(u.partitions) - 1
		through, _, err := u.file(last, int64(binary.LittleEndian.Uint32(one[40:])))
		if err != nil {
			return err
		}
		u.partitions[last].through = through
	}
	return nil
}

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
