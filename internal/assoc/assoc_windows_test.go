package assoc

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// elsewhere keeps a test away from the real settings.
func elsewhere(t *testing.T) {
	t.Helper()
	software = `Software\CosmicTest`
	clean := func() {
		for _, path := range []string{`\Classes\magnet\shell\open\command`, `\Classes\magnet\shell\open`, `\Classes\magnet\shell`, `\Classes\magnet`, `\Classes\.torrent\OpenWithProgids`, `\Classes\.torrent`, `\Classes`, `\Cosmic`, `\RegisteredApplications`, ``} {
			_ = registry.DeleteKey(registry.CURRENT_USER, software+path)
		}
	}
	clean()
	t.Cleanup(func() {
		clean()
		if key, err := registry.OpenKey(registry.CURRENT_USER, software, registry.READ); err == nil {
			key.Close()
			t.Error("something is left in the registry")
		}
		software = `Software`
	})
}

func put(t *testing.T, path, value string) {
	t.Helper()
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if err := key.SetStringValue("", value); err != nil {
		t.Fatal(err)
	}
}

func TestSetAndRemove(t *testing.T) {
	elsewhere(t)
	if err := write(`C:\a b\cosmic.exe`, "--hidden"); err != nil {
		t.Fatal(err)
	}
	const run = `"C:\a b\cosmic.exe" --hidden "%1"`
	if read(classes(`magnet\shell\open\command`), "") != run || read(classes(".torrent"), "") != fileID {
		t.Error("Windows would not open torrents with Cosmic")
	}
	// Cosmic moved.
	if err := write(`C:\c\cosmic.exe`, "--hidden"); err != nil {
		t.Fatal(err)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if read(classes(".torrent"), "") != "" || read(classes(`magnet\shell\open\command`), "") != "" {
		t.Error("Windows still opens torrents with Cosmic")
	}
}

func TestLeavesOthersAlone(t *testing.T) {
	elsewhere(t)
	put(t, classes(`magnet\shell\open\command`), "other.exe")
	put(t, classes(".torrent"), "other")
	if err := write(`C:\cosmic.exe`, "--hidden"); err != nil {
		t.Fatal(err)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if read(classes(`magnet\shell\open\command`), "") != "other.exe" || read(classes(".torrent"), "") != "other" {
		t.Error("the other program lost its files")
	}
}

func TestFind(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.TORRENT")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	links, files := Find([]string{"--hidden", "magnet:?xt=urn:btih:1", file, "gone.torrent", "https://a.com/x.torrent"})
	if len(links) != 1 || len(files) != 1 || files[0] != file {
		t.Errorf("got %v and %v", links, files)
	}
}
