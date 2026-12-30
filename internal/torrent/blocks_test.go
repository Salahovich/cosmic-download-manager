package torrent

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/fetch"
	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/anacrolix/torrent/metainfo"
)

// albumLayout has 27 pieces. The last one is short.
func albumLayout(t *testing.T, skip ...int) *layout {
	t.Helper()
	info, err := torrentOf(t, "album", album, order...).UnmarshalInfo()
	if err != nil {
		t.Fatal(err)
	}
	return layoutOf(&info, skip)
}

func TestBlocksKnowTheirFile(t *testing.T) {
	l := albumLayout(t)
	for at, want := range map[int64]int{0: 0, 299_999: 0, 300_000: 1, 800_000: 1, 800_001: 2, 870_000: 2, 870_001: 4, 870_010: 4} {
		if got := l.fileAt(at); got != want {
			t.Errorf("byte %d is in file %d, not %d", at, got, want)
		}
	}
	gap := layoutOf(&metainfo.Info{Name: "gaps", PieceLength: 10, Files: []metainfo.FileInfo{
		{Path: []string{"a"}, Length: 5}, {Path: []string{".pad", "5"}, Length: 5, ExtendedFileAttrs: metainfo.ExtendedFileAttrs{Attr: "p"}}, {Path: []string{"b"}, Length: 5},
	}}, nil)
	if got := []int{gap.fileAt(4), gap.fileAt(5), gap.fileAt(10)}; got[0] != 0 || got[1] != -1 || got[2] != 2 {
		t.Errorf("got %v", got)
	}
}

func TestBlocksAddUpPieces(t *testing.T) {
	l := albumLayout(t)
	have := newPieces(l.info.NumPieces())
	have.set(0, 13, there)
	now := have.snapshot()
	now.filled[13], now.arriving[13] = 0.5, true
	now.people = make([]int, len(now.filled))
	for piece := range now.people {
		now.people[piece] = piece
	}
	for _, count := range []int{1, 2, 7, 27, 400, mostBlocks + 1} {
		blocks := l.blocks(count, now)
		if len(blocks) != min(count, mostBlocks) {
			t.Fatalf("%d blocks instead of %d", len(blocks), count)
		}
		var filled float64
		for _, block := range blocks {
			filled += block.Filled / float64(len(blocks))
			if !block.Wanted || block.Filled < 0 || block.Filled > 1 || (block.Filled == 1) != (block.People == nil) {
				t.Fatalf("got %+v", block)
			}
		}
		if want := 13.5 * pieceLength / 870_011; math.Abs(filled-want) > 0.001 {
			t.Errorf("%d blocks are %f full, not %f", count, filled, want)
		}
	}
	// The one that is arriving is in the middle, so it belongs to both halves.
	half := l.blocks(2, now)
	if !half[0].Arriving || !half[1].Arriving || *half[0].People != 13 || *half[1].People != 13 {
		t.Errorf("got %+v", half)
	}
	if none := l.blocks(0, now); len(none) != 0 {
		t.Errorf("got %v", none)
	}
}

func TestBlocksLeaveOutSkippedFiles(t *testing.T) {
	l := albumLayout(t, 0)
	have := newPieces(l.info.NumPieces())
	blocks := l.blocks(27, have.snapshot())
	if blocks[0].Wanted || !blocks[10].Wanted || blocks[10].People != nil {
		t.Errorf("got %+v", blocks)
	}
}

func TestBlocksOfARunningTorrent(t *testing.T) {
	film := map[string][]byte{"film.mkv": data(9, 2<<20)}
	link := seed(t, torrentOf(t, "film.mkv", film), film["film.mkv"], 700_000)
	c, folder := local(t), t.TempDir()
	ctx, stop := context.WithCancel(soon(t))
	d := c.Download(Options{Link: link, Limiter: fetch.NewLimiter(0), Named: func(Details) (string, error) { return folder, nil }})
	if got := d.Blocks(50); len(got) != 0 {
		t.Errorf("knows %v before it looked", got)
	}
	ended := make(chan error, 1)
	go func() { _, err := d.Run(ctx); ended <- err }()

	// Something is there, something is on its way, and one person has the rest.
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var full, arriving, waiting int
		for _, block := range d.Blocks(64) {
			switch {
			case block.Filled == 1:
				full++
			case block.Arriving && block.Filled > 0:
				arriving++
			case block.People != nil && *block.People == 1:
				waiting++
			}
		}
		if full > 0 && arriving > 0 && waiting > 0 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("%d full, %d arriving, %d waiting", full, arriving, waiting)
		}
	}
	if err := d.Save(); err != nil {
		t.Error(err)
	}
	stop()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for name, blocks := range map[string][]model.TorrentBlock{"stopped": d.Blocks(64), "from the disk": c.Blocks(link, folder, nil, 64)} {
		full := 0
		for _, block := range blocks {
			if block.Filled == 1 {
				full++
			}
			if block.People != nil || block.Arriving {
				t.Errorf("%s: %+v", name, block)
			}
		}
		if full == 0 || full == 64 {
			t.Errorf("%s: %d are full", name, full)
		}
	}
	if fresh := c.Blocks(link, "", nil, 64); len(fresh) != 64 || fresh[0].Filled != 0 || !fresh[0].Wanted {
		t.Errorf("before the first run there are %+v", fresh)
	}
}

// In a torrent of version 2 each file begins with a piece of its own.
func TestFilesThatBeginWithAPiece(t *testing.T) {
	file := func(length int64) metainfo.FileTree {
		return metainfo.FileTree{File: metainfo.FileTreeFile{Length: length}}
	}
	info := metainfo.Info{Name: "new", MetaVersion: 2, PieceLength: 100, FileTree: metainfo.FileTree{
		Dir: map[string]metainfo.FileTree{"a": file(150), "b": file(10), "c": file(320)},
	}}
	l := layoutOf(&info, nil)
	for index, want := range [][2]int{{0, 2}, {2, 3}, {3, 7}} {
		if from, to := l.pieces(index); from != want[0] || to != want[1] {
			t.Errorf("file %d has the pieces %d to %d, not %v", index, from, to, want)
		}
	}
	have := newPieces(info.NumPieces())
	have.set(0, 6, there)
	if have.has(l.needed()) {
		t.Error("it is complete without its last piece")
	}
	if got := l.all(have); got[0] != 150 || got[1] != 10 || got[2] != 300 {
		t.Errorf("received %v", got)
	}
	if got := []int{l.fileAt(149), l.fileAt(150), l.fileAt(205), l.fileAt(619)}; got[0] != 0 || got[1] != -1 || got[2] != 1 || got[3] != 2 {
		t.Errorf("got %v", got)
	}
	blocks := l.blocks(62, have.snapshot())
	if last := blocks[61]; last.Filled != 0 || last.File != 2 || blocks[59].Filled != 1 {
		t.Errorf("the end is %+v", blocks[55:])
	}
}

func TestSpeedOverNoTime(t *testing.T) {
	for rate, want := range map[float64]float64{math.Inf(1): 0, 0: 0, 5: 5} {
		if got := speedOf(rate); got != want {
			t.Errorf("%f became %f", rate, got)
		}
	}
	if got := speedOf(math.NaN()); got != 0 {
		t.Errorf("no number became %f", got)
	}
}
