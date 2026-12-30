package archive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"slices"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"github.com/nwaples/rardecode/v2"
)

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
