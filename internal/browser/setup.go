package browser

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	// Firefox is true for all browsers with its engine. They load an extension in another way.
	Firefox bool `json:"firefox"`
	// Extension is what to load there.
	Extension string `json:"extension"`
}

type known struct {
	id, name string
	family   family
	page     string
	// program is its file. Several browsers can have the same, and then a part of its path tells them apart.
	program, folder string
	// registry is the place where it looks for programs to talk to. Many look where Chrome does.
	registry string
}

// family is the name of the folder with the extension. All browsers with the engine of Chrome share one.
type family string

const (
	chromium family = "chromium"
	firefox  family = "firefox"

	ofChrome  = `Software\Google\Chrome`
	ofMozilla = `Software\Mozilla`

	firefoxPage = "about:debugging#/runtime/this-firefox"
)

var browsers = []known{
	{"chrome", "Google Chrome", chromium, "chrome://extensions", "chrome.exe", `\google\`, ofChrome},
	{"edge", "Microsoft Edge", chromium, "edge://extensions", "msedge.exe", "", `Software\Microsoft\Edge`},
	{"firefox", "Firefox", firefox, firefoxPage, "firefox.exe", "", ofMozilla},
	{"opera", "Opera", chromium, "opera://extensions", "opera.exe", "", ofChrome},
	{"operagx", "Opera GX", chromium, "opera://extensions", "opera.exe", "opera gx", ofChrome},
	{"brave", "Brave", chromium, "brave://extensions", "brave.exe", "", ofChrome},
	{"vivaldi", "Vivaldi", chromium, "vivaldi://extensions", "vivaldi.exe", "", ofChrome},
	{"chromium", "Chromium", chromium, "chrome://extensions", "chrome.exe", "chromium", `Software\Chromium`},
	{"librewolf", "LibreWolf", firefox, firefoxPage, "librewolf.exe", "", ofMozilla},
	{"waterfox", "Waterfox", firefox, firefoxPage, "waterfox.exe", "", ofMozilla},
	{"zen", "Zen", firefox, firefoxPage, "zen.exe", "", ofMozilla},
	{"floorp", "Floorp", firefox, firefoxPage, "floorp.exe", "", ofMozilla},
}

// is tells whether a program is this browser.
func (k known) is(path string) bool {
	path = strings.ToLower(path)
	if filepath.Base(path) != k.program || !strings.Contains(path, k.folder) {
		return false
	}
	// Another one with the same program can know the folder better.
	return !slices.ContainsFunc(browsers, func(other known) bool {
		return other.program == k.program && len(other.folder) > len(k.folder) && strings.Contains(path, other.folder)
	})
}

func find(id string) (known, error) {
	for _, browser := range browsers {
		if browser.id == id {
			return browser, nil
		}
	}
	return known{}, errors.New("Cosmic does not know this browser.")
}

func (b *Bridge) manifest(f family) string { return filepath.Join(b.folder, string(f)+".json") }

func (b *Bridge) seen(id string) string { return filepath.Join(b.folder, "seen", id) }

// chosen is a file that is there while the person has a browser set up. The
// registry alone cannot tell, because several browsers look at the same place.
func (b *Bridge) chosen(id string) string { return filepath.Join(b.folder, "chosen", id) }

func (b *Bridge) isSetUp(k known) bool {
	_, err := os.Stat(b.chosen(k.id))
	return err == nil && registered(k.registry, b.host) == b.manifest(k.family)
}

// note makes an empty file, whose time is now.
func note(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return err
	}
	return os.Chtimes(path, time.Time{}, time.Now())
}

// saw remembers that the extension of a browser spoke. Its own word for the
// browser only counts when Windows does not know who asks, because many call
// themselves Chrome.
func (b *Bridge) saw(id string) {
	for _, path := range ancestors() {
		if at := slices.IndexFunc(browsers, func(k known) bool { return k.is(path) }); at >= 0 {
			id = browsers[at].id
			break
		}
	}
	if _, err := find(id); err == nil {
		_ = note(b.seen(id))
	}
}

// Browsers returns those on this computer.
func (b *Bridge) Browsers() []Browser {
	found := []Browser{}
	for _, k := range browsers {
		browser := Browser{ID: k.id, Name: k.name, Page: k.page, Extension: filepath.Join(b.folder, string(k.family)), Firefox: k.family == firefox}
		if browser.Firefox {
			browser.Extension = filepath.Join(browser.Extension, "manifest.json")
		}
		if path := installed(k); path != "" {
			browser.Installed = true
			browser.Icon = b.icon(path)
		}
		browser.SetUp = b.isSetUp(k)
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
	if err := b.writeFiles(k.family); err != nil {
		return err
	}
	if err := register(k.registry, b.host, b.manifest(k.family)); err != nil {
		return err
	}
	return note(b.chosen(id))
}

// Disconnect takes back what SetUp gave.
func (b *Bridge) Disconnect(id string) error {
	k, err := find(id)
	if err != nil {
		return err
	}
	_ = os.Remove(b.seen(id))
	if err := os.Remove(b.chosen(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if slices.ContainsFunc(browsers, func(other known) bool { return other.registry == k.registry && b.isSetUp(other) }) {
		return nil
	}
	return unregister(k.registry, b.host)
}

// Refresh brings the files up to date, because Cosmic may be newer or in another folder now.
func (b *Bridge) Refresh() error {
	b.adopt()
	done := map[family]bool{}
	for _, k := range browsers {
		if done[k.family] || !b.isSetUp(k) {
			continue
		}
		done[k.family] = true
		if err := b.writeFiles(k.family); err != nil {
			return err
		}
	}
	return nil
}

// adopt keeps the browsers connected that were set up before Cosmic noted which ones are.
func (b *Bridge) adopt() {
	if _, err := os.Stat(filepath.Join(b.folder, "chosen")); !errors.Is(err, os.ErrNotExist) {
		return
	}
	for _, k := range browsers {
		if _, err := os.Stat(b.seen(k.id)); err == nil && registered(k.registry, b.host) == b.manifest(k.family) {
			_ = note(b.chosen(k.id))
		}
	}
}

func (b *Bridge) writeFiles(f family) error {
	files, err := extension.Files(b.host, f == firefox)
	if err != nil {
		return err
	}
	for name, content := range files {
		if err := replace(filepath.Join(b.folder, string(f), filepath.FromSlash(name)), content); err != nil {
			return err
		}
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	manifest := map[string]any{"name": b.host, "description": "Cosmic Download Manager", "path": program, "type": "stdio"}
	// No other extension may start Cosmic.
	if f == firefox {
		manifest["allowed_extensions"] = []string{extension.FirefoxID}
	} else {
		manifest["allowed_origins"] = []string{
			"chrome-extension://" + extension.ChromiumID + "/", "chrome-extension://" + extension.EdgeID + "/",
		}
	}
	text, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return replace(b.manifest(f), text)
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
