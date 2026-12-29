package disk

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanName(t *testing.T) {
	for name, want := range map[string]string{
		"report.pdf":              "report.pdf",
		"../../evil.exe":          ".._.._evil.exe",
		`C:\Windows\system32.dll`: "C__Windows_system32.dll",
		"..":                      "download",
		"":                        "download",
		"CON":                     "_CON",
		"nul.txt":                 "_nul.txt",
		"com1 .txt":               "_com1 .txt",
		"console.txt":             "console.txt",
		"dots...  ":               "dots",
		"a\x00b\nc.txt":           "abc.txt",
		"invoice\u202Efdp.exe":    "invoicefdp.exe",
		"فيلم 🎬.mp4":              "فيلم 🎬.mp4",
	} {
		if got := CleanName(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
	long := CleanName(strings.Repeat("🎬", 300) + ".mp4")
	if units(long) > longestName || !strings.HasSuffix(long, "🎬.mp4") {
		t.Errorf("long name became %d units: %q", units(long), long)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestPlaceNeverReplaces(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "a.txt"), "old")
	write(t, filepath.Join(folder, "a.txt.cosmic"), "new")
	path, err := Place(filepath.Join(folder, "a.txt.cosmic"), folder, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "a (1).txt" || read(t, path) != "new" || read(t, filepath.Join(folder, "a.txt")) != "old" {
		t.Errorf("placed at %s", path)
	}
}

func TestPlaceLeavesNothingBehindOnFailure(t *testing.T) {
	folder := t.TempDir()
	if _, err := Place(filepath.Join(folder, "gone"), folder, "a.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v", err)
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestCopyAcross(t *testing.T) {
	folder := t.TempDir()
	from, to := filepath.Join(folder, "from"), filepath.Join(folder, "to")
	write(t, from, "bytes")
	write(t, to, "")
	if err := copyAcross(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(from); !errors.Is(err, os.ErrNotExist) || read(t, to) != "bytes" {
		t.Error("the file was not moved")
	}
}

func TestUnfinishedFiles(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "new", "folder")
	first, err := Create(folder, "a.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Create(folder, "a.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if a, b := filepath.Base(first.Name()), filepath.Base(second.Name()); a != "a.tar.gz.cosmic" || b != "a (1).tar.gz.cosmic" {
		t.Errorf("got %s and %s", a, b)
	}
	var full *NoSpaceError
	if err := Fit(first, 1<<60); !errors.As(err, &full) {
		t.Errorf("a file larger than the drive: %v", err)
	}
	if err := Fit(first, 1<<20); err != nil {
		t.Error(err)
	}
}

func TestPlaceChangesCapitals(t *testing.T) {
	folder := t.TempDir()
	write(t, filepath.Join(folder, "a.txt"), "bytes")
	path, err := Place(filepath.Join(folder, "a.txt"), folder, "A.txt")
	if err != nil || filepath.Base(path) != "A.txt" || read(t, path) != "bytes" {
		t.Errorf("got %s, %v", path, err)
	}
}

func TestPlaceWaitsForOtherPrograms(t *testing.T) {
	folder := t.TempDir()
	from := filepath.Join(folder, "new.bin")
	if err := os.WriteFile(from, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A virus scanner looks into a new file like this.
	scanner, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { scanner.Close() })
	path, err := Place(from, folder, "final.bin")
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "data" {
		t.Errorf("%s holds %q", path, data)
	}
}
