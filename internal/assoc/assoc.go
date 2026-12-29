// Package assoc has Windows open torrents and magnet links with Cosmic.
package assoc

import (
	"os"
	"path/filepath"
	"strings"
)

// Status is what Windows does now.
type Status struct {
	// On is true when Cosmic has offered itself to Windows.
	On bool `json:"on"`
	// Files and Links are true when Windows really opens them with Cosmic. The
	// person may have chosen another program.
	Files bool `json:"files"`
	Links bool `json:"links"`
}

// Find returns the magnet links and .torrent files among the arguments that
// Windows started Cosmic with.
func Find(arguments []string) (links, files []string) {
	for _, argument := range arguments {
		switch {
		case len(argument) > 7 && strings.EqualFold(argument[:7], "magnet:"):
			links = append(links, argument)
		case strings.EqualFold(filepath.Ext(argument), ".torrent"):
			if info, err := os.Stat(argument); err == nil && info.Mode().IsRegular() {
				files = append(files, argument)
			}
		}
	}
	return links, files
}
