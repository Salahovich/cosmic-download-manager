package torrent

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/Salahovich/cosmic-download-manager/internal/disk"
	"github.com/anacrolix/generics"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

type state byte

const (
	// unknown pieces are compared with their hash before they are used.
	unknown state = iota
	missing
	there
)

// pieces remembers which pieces of one torrent are on the disk.
type pieces struct {
	mu     sync.Mutex
	states []state
	// fresh pieces are not in the note on the disk yet.
	fresh map[int]bool
}

func newPieces(count int) *pieces {
	return &pieces{states: make([]state, count), fresh: map[int]bool{}}
}

func (p *pieces) Get(piece metainfo.PieceKey) (storage.Completion, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if piece.Index >= len(p.states) {
		return storage.Completion{}, nil
	}
	now := p.states[piece.Index]
	return storage.Completion{Ok: now != unknown, Complete: now == there}, nil
}

func (p *pieces) Set(piece metainfo.PieceKey, complete generics.Option[bool]) error {
	next := unknown
	if complete.Ok {
		next = missing
		if complete.Value {
			next = there
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if piece.Index < len(p.states) && p.states[piece.Index] != next {
		p.states[piece.Index] = next
		p.fresh[piece.Index] = true
	}
	return nil
}

func (p *pieces) Close() error { return nil }

func (p *pieces) set(from, to int, next state) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for piece := from; piece < to; piece++ {
		p.states[piece] = next
	}
}

// has tells whether all of these pieces are there.
func (p *pieces) has(needed []bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for piece, need := range needed {
		if need && p.states[piece] != there {
			return false
		}
	}
	return true
}

// received counts the bytes of a file in pieces that are there.
func (l *layout) received(p *pieces, index int) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	var received int64
	from, to := l.pieces(index)
	start, end := l.starts[index], l.starts[index]+l.files[index].Length
	for piece := from; piece < to; piece++ {
		if p.states[piece] == there {
			first := int64(piece) * l.info.PieceLength
			received += min(first+l.info.PieceLength, end) - max(first, start)
		}
	}
	return received
}

// save first makes sure that the bytes are on the disk and then notes the new pieces.
func (p *pieces) save(folder string, l *layout) error {
	p.mu.Lock()
	fresh := p.fresh
	p.fresh = map[int]bool{}
	note := make([]byte, len(p.states))
	for piece, state := range p.states {
		note[piece] = '0'
		if state == there {
			note[piece] = '1'
		}
	}
	p.mu.Unlock()
	if len(fresh) == 0 {
		return nil
	}
	err := l.flush(folder, fresh)
	if err == nil {
		err = replace(filepath.Join(folder, piecesFile), func(to io.Writer) error { _, err := to.Write(note); return err })
	}
	if err != nil {
		p.mu.Lock()
		for piece := range fresh {
			p.fresh[piece] = true
		}
		p.mu.Unlock()
	}
	return err
}

func (l *layout) flush(folder string, fresh map[int]bool) error {
	for index := range l.files {
		if l.names[index] == "" {
			continue
		}
		touched := false
		for piece, to := l.pieces(index); piece < to && !touched; piece++ {
			touched = fresh[piece]
		}
		if !touched {
			continue
		}
		file, err := os.OpenFile(filepath.Join(folder, l.inside(index)), os.O_RDWR, 0)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := errors.Join(file.Sync(), file.Close()); err != nil {
			return err
		}
	}
	return nil
}

// readPieces returns what an earlier run has noted, or nil.
func readPieces(folder string, count int) *pieces {
	note, err := os.ReadFile(filepath.Join(folder, piecesFile))
	if err != nil || len(note) != count {
		return nil
	}
	p := newPieces(count)
	for piece, char := range note {
		p.states[piece] = missing
		if char == '1' {
			p.states[piece] = there
		}
	}
	return p
}

// prepare puts every file where it belongs, with its full size, and finds out
// which pieces are there. The person may have chosen other files meanwhile.
func (l *layout) prepare(folder string) (*pieces, error) {
	count := l.info.NumPieces()
	p := readPieces(folder, count)
	if p == nil {
		p = newPieces(count)
		empty := bytes.Repeat([]byte{'0'}, count)
		if err := replace(filepath.Join(folder, piecesFile), func(to io.Writer) error { _, err := to.Write(empty); return err }); err != nil {
			return nil, err
		}
	}
	needed := l.needed()
	var room int64
	for index, file := range l.files {
		if l.names[index] == "" || file.Length == 0 {
			continue
		}
		path := filepath.Join(folder, l.inside(index))
		if err := l.bring(folder, index, path); err != nil {
			return nil, err
		}
		from, to := l.pieces(index)
		// A file nobody wants is only there for the pieces that it shares with others.
		if !l.wanted(index) && !needed[from] && !needed[to-1] {
			continue
		}
		fits, err := fill(path, file.Length)
		if err != nil {
			return nil, err
		}
		if !fits {
			p.set(from, to, missing)
		}
		if l.wanted(index) {
			room += file.Length - l.received(p, index)
		}
	}
	return p, disk.Room(folder, room)
}

// bring moves a file that was wanted before to the others, or the other way round.
func (l *layout) bring(folder string, index int, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	other := filepath.Join(folder, restFolder, l.names[index])
	if other == path {
		other = filepath.Join(folder, filesFolder, l.names[index])
	}
	if _, err := os.Lstat(other); err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.Rename(other, path)
}

// fill makes a file of the right size. It returns false when there was none.
func fill(path string, size int64) (bool, error) {
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() == size {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return false, disk.Reserve(path, size)
}
