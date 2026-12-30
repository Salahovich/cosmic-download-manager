package torrent

import (
	"slices"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// mostBlocks is more than any window has room for.
const mostBlocks = 4000

// snapshot is what is known about each piece at one moment.
type snapshot struct {
	// filled is how much of a piece is there, from 0 to 1.
	filled []float64
	// arriving pieces are there in part.
	arriving []bool
	// people counts who has a piece. It is nil when nobody is connected.
	people []int
}

// snapshot has only whole pieces, because the note on the disk knows no others.
func (p *pieces) snapshot() snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := snapshot{filled: make([]float64, len(p.states)), arriving: make([]bool, len(p.states))}
	for piece, state := range p.states {
		if state == there {
			now.filled[piece] = 1
		}
	}
	return now
}

// watch adds what only the running torrent knows: pieces on their way, and who has which.
func (s *session) watch(now *snapshot) {
	piece := 0
	for _, run := range s.t.PieceStateRuns() {
		for range run.Length {
			if run.Partial && piece < len(now.filled) && now.filled[piece] == 0 {
				length := s.layout.info.Piece(piece).Length()
				now.filled[piece] = 1 - float64(s.t.PieceBytesMissing(piece))/float64(length)
				now.arriving[piece] = true
			}
			piece++
		}
	}
	conns := s.t.PeerConns()
	// A website that has the torrent has all of it.
	all := len(s.t.WebSeeds())
	if len(conns)+all == 0 {
		return
	}
	now.people = make([]int, len(now.filled))
	for _, conn := range conns {
		has := conn.PeerPieces()
		if has.GetCardinality() >= uint64(len(now.people)) {
			all++
			continue
		}
		for each := has.Iterator(); each.HasNext(); {
			if piece := int(each.Next()); piece < len(now.people) {
				now.people[piece]++
			}
		}
	}
	for piece := range now.people {
		now.people[piece] += all
	}
}

// blocks cuts a torrent into equal slices. A slice can have many pieces, or only a bit of one.
func (l *layout) blocks(count int, now snapshot) []model.TorrentBlock {
	total := l.end()
	count = int(min(int64(count), mostBlocks, total))
	if count <= 0 {
		return []model.TorrentBlock{}
	}
	needed := l.needed()
	blocks := make([]model.TorrentBlock, count)
	for index := range blocks {
		from, to := total*int64(index)/int64(count), total*int64(index+1)/int64(count)
		block := model.TorrentBlock{File: l.fileAt((from + to) / 2)}
		var wanted, received float64
		for piece := int(from / l.info.PieceLength); int64(piece)*l.info.PieceLength < to; piece++ {
			if !needed[piece] {
				continue
			}
			first := int64(piece) * l.info.PieceLength
			bytes := float64(min(first+l.info.PieceLength, to) - max(first, from))
			wanted += bytes
			received += bytes * now.filled[piece]
			block.Arriving = block.Arriving || now.arriving[piece]
			if now.people != nil && now.filled[piece] < 1 && (block.People == nil || now.people[piece] < *block.People) {
				block.People = new(now.people[piece])
			}
		}
		if wanted > 0 {
			block.Wanted, block.Filled = true, received/wanted
		}
		blocks[index] = block
	}
	return blocks
}

// fileAt returns the number of the file with this byte, or -1 for a gap between files.
func (l *layout) fileAt(at int64) int {
	index, _ := slices.BinarySearchFunc(l.starts, at+1, func(start, next int64) int {
		if start < next {
			return -1
		}
		return 1
	})
	// Empty files start where the next one does.
	for index--; index > 0 && l.files[index].Length == 0; index-- {
	}
	if index < 0 || l.names[index] == "" || at >= l.starts[index]+l.files[index].Length {
		return -1
	}
	return index
}

// Blocks shows how far each slice of the torrent is. There are none before it is known what is in it.
func (d *Download) Blocks(count int) []model.TorrentBlock {
	d.mu.Lock()
	s, l, have := d.session, d.layout, d.have
	d.mu.Unlock()
	if have == nil {
		return []model.TorrentBlock{}
	}
	now := have.snapshot()
	if s != nil {
		s.watch(&now)
	}
	return l.blocks(count, now)
}

// Blocks tells the same for an unfinished torrent that does not run now. The folder is empty before its first run.
func (c *Client) Blocks(link, folder string, skip []int, count int) []model.TorrentBlock {
	info := c.content(link)
	if info == nil {
		return []model.TorrentBlock{}
	}
	have := newPieces(info.NumPieces())
	if folder != "" {
		if noted := readPieces(folder, info.NumPieces()); noted != nil {
			have = noted
		}
	}
	return layoutOf(info, skip).blocks(count, have.snapshot())
}
