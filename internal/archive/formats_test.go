package archive

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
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
