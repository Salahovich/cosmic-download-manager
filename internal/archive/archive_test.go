package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

type entry struct {
	name   string
	data   []byte
	stored bool
}

func noise(seed byte, size int) []byte {
	data := make([]byte, size)
	rand.NewChaCha8([32]byte{seed}).Read(data)
	return data
}

func pack(t *testing.T, before int, entries ...entry) []byte {
	t.Helper()
	var all bytes.Buffer
	all.Write(noise(9, before))
	w := zip.NewWriter(&all)
	w.SetOffset(int64(before))
	for _, one := range entries {
		header := &zip.FileHeader{Name: one.name, Method: zip.Deflate}
		if one.stored {
			header.Method = zip.Store
		}
		to, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := to.Write(one.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return all.Bytes()
}

// compact copies the wanted stretches, as a download would.
func compact(t *testing.T, all []byte, plan model.Plan) *os.File {
	t.Helper()
	to, err := os.Create(filepath.Join(t.TempDir(), "x"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { to.Close() })
	f := file{plan.Ranges, to}
	for _, r := range plan.Ranges {
		if _, err := f.WriteAt(all[r.Start:r.End], r.Start); err != nil {
			t.Fatal(err)
		}
	}
	return to
}

func TestGetsOnlyTheChosenFiles(t *testing.T) {
	entries := []entry{
		{"a/first.txt", bytes.Repeat([]byte("hello "), 9000), false}, {"big.bin", noise(1, 900_000), true}, {"empty", nil, false},
		{"a/", nil, false}, {"b/film.mp4", noise(2, 700_000), false}, {"b/last.jpg", noise(3, 300_000), true},
	}
	for _, before := range []int{0, 5000} {
		all := pack(t, before, entries...)
		listing, err := Look(ZIP, bytes.NewReader(all), int64(len(all)))
		if err != nil {
			t.Fatal(err)
		}
		if len(listing.Files) != 5 || listing.Files[1].Size != 900_000 || listing.Files[0].Packed >= listing.Files[0].Size {
			t.Fatalf("got %+v", listing.Files)
		}
		// Every choice there is.
		for choice := 1; choice < 1<<5; choice++ {
			skip, want := []int{}, map[string][]byte{}
			for at, one := range listing.Files {
				if choice>>at&1 == 0 {
					skip = append(skip, one.Index)
				} else {
					want[one.Path] = entries[one.Index].data
				}
			}
			inside, err := listing.Plan(skip, "x")
			if err != nil {
				t.Fatal(err)
			}
			if choice == 1<<4 && Size(inside.Plan) > 320_000 {
				t.Errorf("one file of 300 KB takes %d bytes", Size(inside.Plan))
			}
			folder := t.TempDir()
			if err := Unpack(context.Background(), compact(t, all, inside.Plan), inside, folder); err != nil {
				t.Fatal(choice, err)
			}
			for name, data := range want {
				if !inside.Many {
					name = filepath.Base(name)
				}
				if got, err := os.ReadFile(filepath.Join(folder, name)); err != nil || !bytes.Equal(got, data) {
					t.Errorf("choice %b: %s is wrong: %v", choice, name, err)
				}
			}
		}
	}
}

func TestPathsStayInTheFolder(t *testing.T) {
	all := pack(t, 0, entry{"../../up.txt", []byte("1"), false}, entry{`C:\Windows\x.dll`, []byte("2"), false}, entry{"/root.txt", []byte("3"), false},
		entry{"Same.txt", []byte("4"), false}, entry{"same.TXT", []byte("5"), false}, entry{"same.txt/below", []byte("6"), false}, entry{"con.txt", []byte("7"), false}, entry{"a:b", []byte("8"), false})
	listing, err := Look(ZIP, bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	inside, err := listing.Plan(nil, "x")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "in")
	if err := Unpack(context.Background(), compact(t, all, inside.Plan), inside, folder); err != nil {
		t.Fatal(err)
	}
	for at, name := range inside.Plan.Paths {
		got, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil || string(got) != fmt.Sprint(at+1) || strings.Contains(name, "..") || strings.Contains(name, ":") {
			t.Errorf("%s has %q: %v", name, got, err)
		}
	}
	if outside, _ := os.ReadDir(filepath.Dir(folder)); len(outside) != 1 {
		t.Errorf("something is outside: %v", outside)
	}
	// Somebody else's file and its folder survive.
	mine := filepath.Join(folder, "mine.txt")
	if err := os.WriteFile(mine, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Remove(folder, inside.Plan); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(folder); len(left) != 1 || left[0].Name() != "mine.txt" {
		t.Errorf("got %v", left)
	}
}

func TestOuterFolderWithTheSameName(t *testing.T) {
	all := pack(t, 0, entry{"Photos/a.jpg", nil, false}, entry{"photos/b/c.jpg", nil, false})
	listing, err := Look(ZIP, bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	if inside, _ := listing.Plan(nil, "Photos"); !slices.Equal(inside.Plan.Paths, []string{"a.jpg", "b/c.jpg"}) || inside.Kind != model.Other {
		t.Errorf("got %+v", inside)
	}
	if inside, _ := listing.Plan(nil, "Trip"); inside.Plan.Paths[0] != "Photos/a.jpg" {
		t.Errorf("got %+v", inside)
	}
	if _, err := listing.Plan([]int{0, 1}, ""); !errors.Is(err, ErrNothing) {
		t.Errorf("got %v", err)
	}
}

func TestNotesStayShort(t *testing.T) {
	entries := []entry{}
	for at := range 2000 {
		entries = append(entries, entry{fmt.Sprintf("%d.bin", at), noise(byte(at), 2000), true})
	}
	all := pack(t, 0, entries...)
	listing, err := Look(ZIP, bytes.NewReader(all), int64(len(all)))
	if err != nil {
		t.Fatal(err)
	}
	if inside, _ := listing.Plan(nil, ""); len(inside.Plan.Ranges) != 1 || Size(inside.Plan) != int64(len(all)) {
		t.Errorf("the whole file has %d ranges", len(inside.Plan.Ranges))
	}
	far := []model.Range{}
	for at := range int64(5000) {
		far = append(far, model.Range{Start: at * 10 * smallGap, End: at*10*smallGap + 1000 + at})
	}
	joined := join(slices.Clone(far))
	if len(joined) > mostRanges {
		t.Errorf("%d ranges", len(joined))
	}
	for _, r := range far {
		if !slices.ContainsFunc(joined, func(j model.Range) bool { return j.Start <= r.Start && j.End >= r.End }) {
			t.Fatalf("%v is missing", r)
		}
	}
}

func TestRefusesWhatItCannotUnpack(t *testing.T) {
	all := pack(t, 0, entry{"a.txt", []byte("hello hello hello"), false})
	directory := bytes.Index(all, []byte("PK\x01\x02"))
	change := func(at int, value uint16) []byte {
		other := slices.Clone(all)
		binary.LittleEndian.PutUint16(other[directory+at:], value)
		return other
	}
	for what, test := range map[string]struct {
		data []byte
		want error
	}{
		"password": {change(8, 1), ErrPassword}, "method": {change(10, 14), ErrMethod}, "place": {change(44, 60000), zip.ErrFormat},
		"empty": {pack(t, 0), ErrEmpty}, "no ZIP": {noise(4, 4000), zip.ErrFormat}, "nothing": {nil, zip.ErrFormat},
	} {
		if _, err := Look(ZIP, bytes.NewReader(test.data), int64(len(test.data))); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v", what, err)
		}
	}
	listing, _ := Look(ZIP, bytes.NewReader(all), int64(len(all)))
	inside, _ := listing.Plan(nil, "")
	damaged := slices.Clone(all)
	damaged[38] ^= 0xff
	if err := Unpack(context.Background(), compact(t, damaged, inside.Plan), inside, t.TempDir()); !Broken(err) {
		t.Errorf("got %v", err)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if err := Unpack(stopped, compact(t, all, inside.Plan), inside, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
