package browser

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Salahovich/cosmic-download-manager/extension"
)

// Browser is one that Cosmic can work with.
type Browser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Icon is a data address, or empty.
	Icon      string `json:"icon"`
	Installed bool   `json:"installed"`
	// SetUp is true once the browser may start Cosmic.
	SetUp bool `json:"setUp"`
	// Seen is when the extension last spoke, in milliseconds since 1970. 0 means never.
	Seen int64 `json:"seen"`
	// Page is the address where the browser lists its extensions.
	Page string `json:"page"`
	// Extension is what to load there.
	Extension string `json:"extension"`
}

type known struct {
	id, name, page string
	// program is its file, and registry the place where it looks for programs to talk to.
	program, registry string
}

var browsers = []known{
	{"chrome", "Google Chrome", "chrome://extensions", "chrome.exe", `Software\Google\Chrome`},
	{"edge", "Microsoft Edge", "edge://extensions", "msedge.exe", `Software\Microsoft\Edge`},
	{"brave", "Brave", "brave://extensions", "brave.exe", `Software\BraveSoftware\Brave-Browser`},
	{"firefox", "Firefox", "about:debugging#/runtime/this-firefox", "firefox.exe", `Software\Mozilla`},
	{"chromium", "Chromium", "chrome://extensions", "chromium.exe", `Software\Chromium`},
}

func find(id string) (known, error) {
	for _, browser := range browsers {
		if browser.id == id {
			return browser, nil
		}
	}
	return known{}, errors.New("Cosmic does not know this browser.")
}

// family is the name of the folder with the extension. All but Firefox share one.
func (k known) family() string {
	if k.id == "firefox" {
		return "firefox"
	}
	return "chromium"
}

func (b *Bridge) manifest(family string) string { return filepath.Join(b.folder, family+".json") }

func (b *Bridge) seen(id string) string { return filepath.Join(b.folder, "seen", id) }

// saw remembers when the extension spoke, as the time of a file.
func (b *Bridge) saw(id string) {
	if _, err := find(id); err != nil || os.MkdirAll(filepath.Dir(b.seen(id)), 0o700) != nil {
		return
	}
	_ = os.WriteFile(b.seen(id), nil, 0o600)
	_ = os.Chtimes(b.seen(id), time.Time{}, time.Now())
}

// Browsers returns those on this computer.
func (b *Bridge) Browsers() []Browser {
	found := []Browser{}
	for _, k := range browsers {
		browser := Browser{ID: k.id, Name: k.name, Page: k.page, Extension: filepath.Join(b.folder, k.family())}
		if k.id == "firefox" {
			browser.Extension = filepath.Join(browser.Extension, "manifest.json")
		}
		browser.Icon, browser.Installed = installed(k.program)
		browser.SetUp = registered(k.registry, b.host) == b.manifest(k.family())
		if info, err := os.Stat(b.seen(k.id)); err == nil && browser.SetUp {
			browser.Seen = info.ModTime().UnixMilli()
		}
		if browser.Installed || browser.SetUp {
			found = append(found, browser)
		}
	}
	return found
}

// SetUp writes the extension to disk and lets the browser start Cosmic. Browsers
// want the person to load the extension.
func (b *Bridge) SetUp(id string) error {
	k, err := find(id)
	if err != nil {
		return err
	}
	if err := b.writeFiles(k.family()); err != nil {
		return err
	}
	return register(k.registry, b.host, b.manifest(k.family()))
}

// Disconnect takes back what SetUp gave.
func (b *Bridge) Disconnect(id string) error {
	k, err := find(id)
	if err != nil {
		return err
	}
	_ = os.Remove(b.seen(id))
	return unregister(k.registry, b.host)
}

// Refresh brings the files up to date, because Cosmic may be newer or in another folder now.
func (b *Bridge) Refresh() error {
	done := map[string]bool{}
	for _, k := range browsers {
		if done[k.family()] || registered(k.registry, b.host) != b.manifest(k.family()) {
			continue
		}
		done[k.family()] = true
		if err := b.writeFiles(k.family()); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bridge) writeFiles(family string) error {
	files, err := extension.Files(b.host, family == "firefox")
	if err != nil {
		return err
	}
	for name, content := range files {
		if err := replace(filepath.Join(b.folder, family, filepath.FromSlash(name)), content); err != nil {
			return err
		}
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	manifest := map[string]any{"name": b.host, "description": "Cosmic Download Manager", "path": program, "type": "stdio"}
	// No other extension may start Cosmic.
	if family == "firefox" {
		manifest["allowed_extensions"] = []string{extension.FirefoxID}
	} else {
		manifest["allowed_origins"] = []string{"chrome-extension://" + extension.ChromiumID + "/"}
	}
	text, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return replace(b.manifest(family), text)
}

// replace leaves a file alone that is the same already.
func replace(path string, content []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, content) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o600)
}
