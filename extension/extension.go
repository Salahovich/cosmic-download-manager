// Package extension holds the files of the browser extension. They are the same
// for all browsers, except for a few lines of the manifest.
package extension

import (
	"bytes"
	"embed"
	"encoding/json"
	"io/fs"
	"strings"
)

//go:embed manifest.json *.js *.html *.css icons fonts
var files embed.FS

// Host is the name under which Cosmic registers itself with browsers.
const Host = "com.salahovich.cosmic"

const (
	// ChromiumID follows from the key in manifest.json. A store gives the extension another id.
	ChromiumID = "aidpfohhknanjlppifkkncmgjclmkgcg"
	EdgeID     = "dgnafchjknhfjkmlpjmcfbpimnpbkgng"
	FirefoxID  = "cosmic@salahovich.com"
)

// firefoxData is what the extension hands to Cosmic, in the words of Mozilla. It
// stays on the computer, but for Mozilla an app outside the browser counts too.
var firefoxData = []string{
	"authenticationInfo", // the cookies of a sign-in, for the website of a link
	"browsingActivity",   // the links, and the page they are on
	"websiteActivity",    // which downloads the person starts
	"websiteContent",     // the links that a page contains
}

// Files returns the files by their paths. Host is the name under which the
// browser finds Cosmic.
func Files(host string, firefox bool) (map[string][]byte, error) {
	found := map[string][]byte{}
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(path, ".test.js") {
			return err
		}
		found[path], err = files.ReadFile(path)
		return err
	})
	if err != nil {
		return nil, err
	}
	found["background.js"] = bytes.ReplaceAll(found["background.js"], []byte(Host), []byte(host))
	if firefox {
		err = change(found, func(manifest map[string]any) {
			delete(manifest, "key")
			delete(manifest, "minimum_chrome_version")
			// People can take away the access to websites there. A click on the button still gives it for one page.
			manifest["permissions"] = append(manifest["permissions"].([]any), "activeTab")
			manifest["background"] = map[string]any{"scripts": []string{"background.js"}, "type": "module"}
			manifest["browser_specific_settings"] = map[string]any{"gecko": map[string]any{
				"id": FirefoxID,
				// The first version that asks for the data below when it installs the extension.
				"strict_min_version":          "140.0",
				"data_collection_permissions": map[string]any{"required": firefoxData},
			}}
		})
	}
	return found, err
}

// ForStore returns the files for a store. The one of Chrome gives the extension
// a key of its own and refuses another.
func ForStore(firefox bool) (map[string][]byte, error) {
	found, err := Files(Host, firefox)
	if err != nil {
		return nil, err
	}
	return found, change(found, func(manifest map[string]any) { delete(manifest, "key") })
}

func change(found map[string][]byte, edit func(manifest map[string]any)) error {
	manifest := map[string]any{}
	if err := json.Unmarshal(found["manifest.json"], &manifest); err != nil {
		return err
	}
	edit(manifest)
	text, err := json.MarshalIndent(manifest, "", "  ")
	found["manifest.json"] = text
	return err
}
