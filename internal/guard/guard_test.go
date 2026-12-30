package guard

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
)

// program begins like a program for Windows, and does nothing.
func program() string {
	head := make([]byte, 256)
	copy(head, "MZ")
	binary.LittleEndian.PutUint32(head[60:], 128)
	copy(head[128:], "PE\x00\x00")
	return string(head)
}

func TestLook(t *testing.T) {
	t.Parallel()
	shortcut := "\x4c\x00\x00\x00\x01\x14\x02\x00\x00\x00\x00\x00\xc0\x00\x00\x00"
	for _, c := range []struct{ name, content, want string }{
		{"report.pdf", "%PDF-1.7", ""},
		{"report.pdf", program(), "Disguised program"},
		{"photo.jpg", shortcut, "Disguised program"},
		{"report.pdf.exe", program(), "Disguised program"},
		{"holiday.JPG.scr", "", "Disguised program"},
		{"setup.exe", program(), ""},
		{"setup-1.2.exe", program(), ""},
		// Nobody knows what these are, so they do not pretend to be anything.
		{"data.bin", program(), ""},
		{"song.mp3", "MZ is only how it begins", ""},
		{"book.pdf", "\xef\xbb\xbf\r\n <!DOCTYPE html><html>", "Not the right file"},
		{"film.mp4", "<html><body>Sign in", "Not the right file"},
		{"page.html", "<!doctype html>", ""},
		{"empty.zip", "", ""},
	} {
		path := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		title := ""
		if found := look(path, c.name); found != nil {
			title = found.title
		}
		if title != c.want {
			t.Errorf("%s with %.12q: got %q, want %q", c.name, c.content, title, c.want)
		}
	}
	if found := look(filepath.Join(t.TempDir(), "gone.pdf"), "gone.pdf"); found == nil || found.title != "The file is gone" {
		t.Errorf("without a file: %+v", found)
	}
}

func TestResult(t *testing.T) {
	t.Parallel()
	if all := result(nil, "Example Ltd", true); all.Rating != model.Good || !strings.Contains(all.Detail, "Example Ltd") {
		t.Errorf("got %+v", all)
	}
	unknown, gone := *unknownPublisher("a.exe"), unreadable("b.exe", fs.ErrNotExist)
	if one := result([]finding{unknown, gone}, "", true); one.Title != gone.title {
		t.Errorf("got %+v", one)
	}
	if one := result([]finding{unknown, threat("c.exe"), gone}, "", true); one.Rating != model.Bad || !strings.Contains(one.Detail, "c.exe") {
		t.Errorf("got %+v", one)
	}
	if one := unreadable("d.exe", errors.New("no")); one.rating != model.Unsure {
		t.Errorf("got %+v", one)
	}
}

func TestSourceHasNoSecrets(t *testing.T) {
	t.Parallel()
	for link, want := range map[string]string{
		"https://me:word@a.test:8080/x/y.exe?token=secret#z": "https://a.test:8080/",
		"magnet:?xt=urn:btih:abc":                            "about:internet",
		"":                                                   "about:internet",
	} {
		if got := sourceOf(link); got != want {
			t.Errorf("%q: got %q", link, got)
		}
	}
}

func TestFilesIn(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "in/b.exe"} {
		if err := os.WriteFile(filepath.Join(folder, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if files, many, err := filesIn(folder); err != nil || !many || len(files) != 2 {
		t.Errorf("got %v, %v, %v", files, many, err)
	}
	if _, _, err := filesIn(filepath.Join(folder, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v", err)
	}
}
