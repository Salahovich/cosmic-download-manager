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
