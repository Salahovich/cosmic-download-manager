package archive

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/nwaples/rardecode/v2"
)

// program looks like the code of a program, which 7z packs in a special way.
func program() []byte {
	code := noise(7, 12_000)
	for at := 0; at < len(code)-5; at += 16 {
		code[at] = 0xe8
		binary.LittleEndian.PutUint32(code[at+1:], uint32(4000-at))
		copy(code[at+5:], "\x89\xc3\x90\x90\x90\x90\x90")
	}
	return append([]byte("MZ"), code...)
}

// inside is what make.ps1 has packed into all of the 7z and ISO files.
var inside = map[string][]byte{
	"empty.txt":                     nil,
	"program.exe":                   program(),
	"read me.txt":                   bytes.Repeat([]byte("hello "), 2000),
	"photos/one.jpg":                noise(1, 5000),
	"photos/two.jpg":                noise(2, 7000),
	"photos/with a longer name.jpg": noise(3, 2049),
	"docs/a/deep/folder/été 你好.txt": bytes.Repeat([]byte("words "), 500),
}

func TestWriteSource(t *testing.T) {
	folder := os.Getenv("COSMIC_SOURCE")
	if folder == "" {
		t.Skip("only for testdata/make.ps1")
	}
	for name, data := range inside {
		if err := os.MkdirAll(filepath.Join(folder, path.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func sample(t testing.TB, name string) []byte {
	t.Helper()
	all, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(name, ".gz") {
		from, err := gzip.NewReader(bytes.NewReader(all))
		if err != nil {
			t.Fatal(err)
		}
		if all, err = io.ReadAll(from); err != nil {
			t.Fatal(err)
		}
	}
	return all
}

// everyByte lets the tests notice when a single one too few is asked for.
func everyByte(t *testing.T) {
	usual := smallGap
	smallGap = 0
	t.Cleanup(func() { smallGap = usual })
}

// choices tries each choice of the files, or many of them when there are too many.
func choices(t *testing.T, format string, all []byte, want map[string][]byte) *Listing {
	t.Helper()
	listing, err := Look(format, bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, one := range listing.Files {
		found = append(found, one.Path)
		if data, ok := want[one.Path]; !ok || one.Size != int64(len(data)) {
			t.Errorf("%q has %d bytes, not %d", one.Path, one.Size, len(data))
		}
	}
	if len(found) != len(want) || t.Failed() {
		t.Fatalf("got %q", found)
	}
	for choice := 1; choice < 1<<len(found); choice++ {
		if len(found) > 7 && choice%101 != 0 && choice != 1<<len(found)-1 {
			continue
		}
		skip, blocks, needed := []int{}, map[int]int64{}, int64(0)
		for at, one := range listing.Files {
			switch {
			case choice>>at&1 == 0:
				skip = append(skip, one.Index)
			case one.Block == 0:
				needed += one.Packed
			default:
				blocks[one.Block] = max(blocks[one.Block], one.Packed)
			}
		}
		for _, most := range blocks {
			needed += most
		}
		plan, err := listing.Plan(skip, "x")
		if err != nil {
			t.Fatal(err)
		}
		always := int64(0)
		for _, r := range listing.always {
			always += r.End - r.Start
		}
		if size := Size(plan.Plan); size < needed || size > needed+always+400*int64(len(found)) {
			t.Errorf("choice %b: it said %d bytes, but it takes %d", choice, needed, size)
		}
		folder := t.TempDir()
		if err := Unpack(context.Background(), compact(t, all, plan.Plan), plan, folder); err != nil {
			t.Fatalf("choice %b: %v", choice, err)
		}
		for at, one := range listing.Files {
			name := one.Path
			if !plan.Many {
				name = path.Base(name)
			}
			got, err := os.ReadFile(filepath.Join(folder, name))
			switch wanted := choice>>at&1 == 1; {
			case wanted && (err != nil || !bytes.Equal(got, want[one.Path])):
				t.Errorf("choice %b: %s is wrong: %v", choice, one.Path, err)
			case !wanted && err == nil && plan.Many:
				t.Errorf("choice %b: %s is there", choice, one.Path)
			}
		}
	}
	return listing
}

func TestSevenZip(t *testing.T) {
	everyByte(t)
	for name, blocks := range map[string]int{"solid": 1, "single": 0, "blocks": -1, "bcj2": 1, "ppmd": 1, "copy": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			listing := choices(t, SevenZip, sample(t, name+".7z"), inside)
			found := map[int]bool{}
			for _, one := range listing.Files {
				if one.Block > 0 {
					found[one.Block] = true
				}
			}
			if blocks >= 0 && len(found) != blocks || blocks < 0 && len(found) < 2 {
				t.Errorf("%d blocks", len(found))
			}
		})
	}
}

func TestISO(t *testing.T) {
	everyByte(t)
	for _, name := range []string{"rock", "joliet", "windows", "udf102", "udf250", "bridge"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := maps.Clone(inside)
			if name == "rock" || name == "joliet" {
				delete(want, "docs/a/deep/folder/été 你好.txt")
			}
			choices(t, ISO, sample(t, name+".iso.gz"), want)
		})
	}
	t.Run("plain", func(t *testing.T) {
		all := sample(t, "plain.iso.gz")
		listing, err := Look(ISO, bytes.NewReader(all), int64(len(all)))
		if err != nil {
			t.Fatal(err)
		}
		// The names are in the way of old computers, but nothing is missing.
		if len(listing.Files) != len(inside)-1 {
			t.Errorf("got %+v", listing.Files)
		}
		for _, one := range listing.Files {
			if strings.Contains(one.Path, ";") {
				t.Errorf("got %q", one.Path)
			}
		}
	})
}

// wholeRAR unpacks everything the usual way.
func wholeRAR(t *testing.T, all []byte) map[string][]byte {
	t.Helper()
	from, err := rardecode.NewReader(bytes.NewReader(all))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]byte{}
	for {
		one, err := from.Next()
		if errors.Is(err, io.EOF) {
			return found
		}
		if err != nil {
			t.Fatal(err)
		}
		if one.Mode().IsRegular() {
			if found[one.Name], err = io.ReadAll(from); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestRAR(t *testing.T) {
	everyByte(t)
	for name, blocks := range map[string]bool{
		"old": false, "old_unicode": false, "old_best": false, "old_normal": false, "old_noeof": false, "old_subblock": false,
		"new_multiple_files": false, "new_multiple_files_solid": true, "new_solid": true, "new_compressed": false, "new_stored": false,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := sample(t, name+".rar")
			listing := choices(t, RAR, all, wholeRAR(t, all))
			if together := slices.ContainsFunc(listing.Files, func(one model.TorrentFile) bool { return one.Block > 0 }); together != blocks {
				t.Errorf("got %+v", listing.Files)
			}
		})
	}
}

// number writes one of version 5 of RAR.
func number(values ...uint64) (all []byte) {
	for _, value := range values {
		all = binary.AppendUvarint(all, value)
	}
	return all
}

func rarHeader(body []byte) []byte {
	all := append(number(uint64(len(body))), body...)
	return append(binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(all)), all...)
}

// quickRAR has copies of its headers at the end. Between them the files are too
// far away from each other for one read.
func quickRAR(files map[string][]byte, names []string) []byte {
	// The length of the locator cannot depend on what is in it, so it has a fixed one.
	start := func(distance uint64) []byte {
		place := []byte{byte(distance) | 0x80, byte(distance>>7) | 0x80, byte(distance>>14) | 0x80, byte(distance>>21) | 0x80, byte(distance >> 28)}
		locator := append(number(newLocator, newQuick), place...)
		extra := append(number(uint64(len(locator))), locator...)
		return append([]byte(newRAR), rarHeader(append(number(newMain, newHasExtra, uint64(len(extra)), 0), extra...))...)
	}
	all := start(0)
	type copied struct {
		at     int
		header []byte
	}
	headers := []copied{}
	for _, name := range names {
		data := files[name]
		body := number(newFile, newHasData, uint64(len(data)), newHasSum, uint64(len(data)), 0)
		body = binary.LittleEndian.AppendUint32(body, crc32.ChecksumIEEE(data))
		body = append(append(body, number(0, 0, uint64(len(name)))...), name...)
		header := rarHeader(body)
		headers = append(headers, copied{len(all), header})
		all = append(append(all, header...), data...)
	}
	quick := len(all)
	content := []byte{}
	for _, one := range headers {
		content = append(content, rarHeader(append(number(0, uint64(quick-one.at), uint64(len(one.header))), one.header...))...)
	}
	name := "QO"
	service := append(number(newService, newHasData, uint64(len(content)), 0, uint64(len(content)), 0, 0, 0, uint64(len(name))), name...)
	all = append(append(all, rarHeader(service)...), content...)
	all = append(all, rarHeader(number(newEnd, 0, 0))...)
	copy(all, start(uint64(quick-len(newRAR))))
	return all
}

// reads counts the places that are read from.
type reads struct {
	io.ReaderAt
	places map[int64]bool
}

func (r reads) ReadAt(p []byte, at int64) (int, error) {
	r.places[at>>16] = true
	return r.ReaderAt.ReadAt(p, at)
}

func TestRARWithCopiesOfItsHeaders(t *testing.T) {
	everyByte(t)
	files, names := map[string][]byte{}, []string{}
	for at := range 6 {
		name := fmt.Sprintf("été 你好/film %d.mp4", at)
		files[name], names = noise(byte(at), 300_000), append(names, name)
	}
	all := quickRAR(files, names)
	if whole := wholeRAR(t, all); len(whole) != 6 || !bytes.Equal(whole[names[5]], files[names[5]]) {
		t.Fatal("the test has made something else than a RAR file")
	}
	choices(t, RAR, all, files)
	from := reads{bytes.NewReader(all), map[int64]bool{}}
	if _, err := Look(RAR, from, int64(len(all))); err != nil || len(from.places) > 3 {
		t.Errorf("read from %d places: %v", len(from.places), err)
	}
	// Without good copies it goes the long way.
	all[len(all)-100] ^= 0xff
	choices(t, RAR, all, files)
}

func TestSaysWhyItCannotLookInside(t *testing.T) {
	for name, want := range map[string]error{
		"password.7z": ErrPassword, "hidden.7z": ErrPassword, "old_encryption_header.rar": ErrPassword,
		"old_encryption_data.rar": ErrPassword, "new_part01.rar": ErrSplit, "new_unicode.rar": ErrMethod,
	} {
		all := sample(t, name)
		if _, err := Look(FormatOf(name), bytes.NewReader(all), int64(len(all))); !errors.Is(err, want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, format := range []string{SevenZip, RAR, ISO} {
		for _, size := range []int{0, 1, 7, 100, 40_000, 700_000} {
			if _, err := Look(format, bytes.NewReader(noise(5, size)), int64(size)); !errors.Is(err, ErrDamaged) {
				t.Errorf("%s of %d bytes: got %v", format, size, err)
			}
		}
	}
	lost := errors.New("the line is dead")
	for _, format := range []string{"", ZIP, SevenZip, RAR, ISO} {
		if _, err := Look(format, dead{lost}, 1<<30); !errors.Is(err, lost) {
			t.Errorf("%s: got %v", format, err)
		}
	}
}

type dead struct{ error }

func (d dead) ReadAt([]byte, int64) (int, error) { return 0, d.error }

func TestNoticesDamage(t *testing.T) {
	for _, name := range []string{"solid.7z", "copy.7z", "old_best.rar", "new_multiple_files_solid.rar"} {
		all := sample(t, name)
		listing, err := Look(FormatOf(name), bytes.NewReader(all), int64(len(all)))
		if err != nil {
			t.Fatal(err)
		}
		plan, err := listing.Plan(nil, "x")
		if err != nil {
			t.Fatal(err)
		}
		last := listing.needs[len(listing.needs)-1][0]
		all[(last.Start+last.End)/2] ^= 0x10
		if err := Unpack(context.Background(), compact(t, all, plan.Plan), plan, t.TempDir()); !Broken(err) {
			t.Errorf("%s: got %v", name, err)
		}
		stopped, stop := context.WithCancel(context.Background())
		stop()
		if err := Unpack(stopped, compact(t, all, plan.Plan), plan, t.TempDir()); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// FuzzLook makes sure that no file from the internet can stop Cosmic.
func FuzzLook(f *testing.F) {
	for _, name := range []string{"solid.7z", "bcj2.7z", "old_unicode.rar", "new_multiple_files.rar", "new_multiple_files_solid.rar"} {
		f.Add(FormatOf(name), sample(f, name))
	}
	f.Fuzz(func(t *testing.T, format string, all []byte) { try(t, format, all) })
}

func try(t *testing.T, format string, all []byte) {
	listing, err := Look(format, bytes.NewReader(all), int64(len(all)))
	if err != nil {
		return
	}
	for _, one := range listing.Files {
		if one.Size < 0 || one.Packed < 0 || one.Packed > int64(len(all)) {
			t.Fatalf("got %+v", one)
		}
	}
	plan, err := listing.Plan(nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	if last := plan.Plan.Ranges[len(plan.Plan.Ranges)-1]; last.End > int64(len(all)) || plan.Plan.Ranges[0].Start < 0 {
		t.Fatalf("got %+v", plan.Plan.Ranges)
	}
	if plan.Plan.Unpacked < 1<<20 {
		_ = Unpack(context.Background(), compact(t, all, plan.Plan), plan, t.TempDir())
	}
}

func TestDamagedFilesDoNoHarm(t *testing.T) {
	for _, name := range []string{
		"solid.7z", "bcj2.7z", "blocks.7z", "copy.7z", "old_unicode.rar", "old_normal.rar", "new_multiple_files.rar", "new_multiple_files_solid.rar",
		"rock.iso.gz", "joliet.iso.gz", "windows.iso.gz", "udf102.iso.gz", "udf250.iso.gz",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			good := sample(t, name)
			// Bytes that say something are changed, not the zeros between them.
			places := []int{}
			for at, one := range good {
				if one != 0 {
					places = append(places, at)
				}
			}
			dice := noise(8, 4*200)
			for at := 0; at < len(dice); at += 4 {
				all := slices.Clone(good)
				where := places[int(binary.LittleEndian.Uint16(dice[at:]))*len(places)>>16]
				all[where] = dice[at+2]
				if at%16 == 0 {
					all = all[:where]
				}
				begin := time.Now()
				try(t, FormatOf(strings.TrimSuffix(name, ".gz")), all)
				if took := time.Since(begin); took > 10*time.Second {
					t.Errorf("byte %d as %d takes %v", where, dice[at+2], took)
				}
			}
		})
	}
}
