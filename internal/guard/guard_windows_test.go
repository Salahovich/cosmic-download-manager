package guard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/Salahovich/cosmic-download-manager/internal/model"
	"golang.org/x/sys/windows"
)

// signed is a program with a signature of its own. Most of Windows only stands in a catalogue.
func signed(t *testing.T) string {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		path := filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	t.Skip("this computer has no signed program to try")
	return ""
}

func TestPublisher(t *testing.T) {
	t.Parallel()
	path := signed(t)
	if who, found := maker(t.Context(), path, "msedge.exe"); found != nil || !strings.HasPrefix(who, "Microsoft") {
		t.Errorf("got %q, %+v", who, found)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content[len(content)/2] ^= 1
	changed := filepath.Join(t.TempDir(), "changed.exe")
	if err := os.WriteFile(changed, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found := maker(t.Context(), changed, "changed.exe"); found == nil || found.title != "Changed program" {
		t.Errorf("a changed one: %+v", found)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, found := maker(t.Context(), self, "test.exe"); found == nil || found.title != "Unknown publisher" {
		t.Errorf("this test: %+v", found)
	}
}

// Windows once took its shell away while it still ran in it, and Cosmic with it.
func TestManyAtTheSameTime(t *testing.T) {
	t.Parallel()
	var all sync.WaitGroup
	for range 4 {
		folder := t.TempDir()
		all.Go(func() {
			for range 10 {
				path := filepath.Join(folder, "harmless.txt")
				if err := os.WriteFile(path, []byte("Hello"), 0o600); err != nil {
					t.Error(err)
					return
				}
				found := Check(t.Context(), path, "https://a.test/harmless.txt")
				if found.Rating != model.Good && found.Title != "Not scanned" {
					t.Errorf("got %+v", found)
				}
				if protection() {
					if _, err := os.Stat(path + ":Zone.Identifier"); err != nil {
						t.Error("Windows does not know that it is from the internet:", err)
					}
				}
			}
		})
	}
	all.Wait()
}

// Notifications leave the threads they used in a mode that the check cannot work in.
func TestThreadsOfOthers(t *testing.T) {
	var ready, all sync.WaitGroup
	for range 30 {
		ready.Add(1)
		all.Go(func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			_ = windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
			// So that each of them gets a thread of its own.
			ready.Done()
			ready.Wait()
		})
	}
	all.Wait()
	for range 20 {
		path := filepath.Join(t.TempDir(), "harmless.txt")
		if err := os.WriteFile(path, []byte("Hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err, ok := onThread(t.Context(), func() error { return attach(path, "https://a.test/") }); err != nil || !ok {
			t.Fatal(err)
		}
	}
}

func TestInfected(t *testing.T) {
	t.Parallel()
	if !Infected(&os.PathError{Err: windows.ERROR_VIRUS_INFECTED}) || !Infected(codeOf(0x800700e1)) || Infected(os.ErrNotExist) {
		t.Error("it does not know the errors of the antivirus")
	}
	if codeOf(0x80004005) != failed {
		t.Error("it changed an error that is not from Windows")
	}
}
