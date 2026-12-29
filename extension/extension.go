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

const (
	// ChromiumID follows from the key in manifest.json. A store gives the extension another id.
	ChromiumID = "aidpfohhknanjlppifkkncmgjclmkgcg"
	FirefoxID  = "cosmic@salahovich.com"
)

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
	found["background.js"] = bytes.ReplaceAll(found["background.js"], []byte("com.salahovich.cosmic"), []byte(host))
	if firefox {
		found["manifest.json"], err = forFirefox(found["manifest.json"])
	}
	return found, err
}

func forFirefox(text []byte) ([]byte, error) {
	manifest := map[string]any{}
	if err := json.Unmarshal(text, &manifest); err != nil {
		return nil, err
	}
	delete(manifest, "key")
	delete(manifest, "minimum_chrome_version")
	manifest["background"] = map[string]any{"scripts": []string{"background.js"}, "type": "module"}
	manifest["browser_specific_settings"] = map[string]any{"gecko": map[string]any{
		"id": FirefoxID, "strict_min_version": "128.0",
		"data_collection_permissions": map[string]any{"required": []string{"none"}},
	}}
	return json.MarshalIndent(manifest, "", "  ")
}
