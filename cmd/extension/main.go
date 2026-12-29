// Extension packs the browser extension for the stores:
//
//	go run ./cmd/extension
//
// It makes one file for Chrome, Edge, Opera and all others with the engine of
// Chrome, and one for Firefox and its relatives.
package main

import (
	"archive/zip"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/Salahovich/cosmic-download-manager/extension"
)

func main() {
	for name, firefox := range map[string]bool{"chromium": false, "firefox": true} {
		path := filepath.Join("bin", "cosmic-extension-"+name+".zip")
		if err := pack(path, firefox); err != nil {
			log.Fatal(err)
		}
		fmt.Println(path)
	}
}

func pack(path string, firefox bool) error {
	files, err := extension.ForStore(firefox)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	archive := zip.NewWriter(out)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file, err := archive.Create(name)
		if err != nil {
			return err
		}
		if _, err := file.Write(files[name]); err != nil {
			return err
		}
	}
	return archive.Close()
}
