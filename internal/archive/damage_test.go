package archive

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// reads counts the places that are read from.
type reads struct {
	io.ReaderAt
	places map[int64]bool
}

func (r reads) ReadAt(p []byte, at int64) (int, error) {
	r.places[at>>16] = true
	return r.ReaderAt.ReadAt(p, at)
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
