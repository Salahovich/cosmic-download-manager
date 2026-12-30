// Package structure has no code, only tests that keep the project in order.
package structure

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	root = "../.."
	// most is how many lines a file may have. One that needs more has more than one job.
	most = 350
)

// ours calls do with each file of the project with one of these endings.
func ours(t *testing.T, folder string, endings []string, do func(name string, content []byte)) {
	t.Helper()
	skipped := []string{".git", ".task", "bin", "bindings", "dist", "node_modules", "testdata"}
	err := filepath.WalkDir(filepath.Join(root, folder), func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains(skipped, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !slices.Contains(endings, filepath.Ext(name)) {
			return nil
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, name)
		do(filepath.ToSlash(relative), content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoFileIsTooLong(t *testing.T) {
	endings := []string{".go", ".ts", ".tsx", ".js", ".mjs", ".css", ".html", ".md", ".nsi"}
	ours(t, ".", endings, func(name string, content []byte) {
		if lines := bytes.Count(content, []byte("\n")); lines > most {
			t.Errorf("%s has %d lines, more than %d", name, lines, most)
		}
	})
}

// The engine can run without a window, and only the outer packages know Wails.
func TestTheEngineDoesNotKnowTheWindow(t *testing.T) {
	outer := []string{"internal/app"}
	ours(t, "internal", []string{".go"}, func(name string, content []byte) {
		folder := path.Dir(name)
		if slices.Contains(outer, folder) || folder == "internal/structure" {
			return
		}
		for _, forbidden := range []string{`"github.com/wailsapp/`, `/internal/app"`} {
			if bytes.Contains(content, []byte(forbidden)) {
				t.Errorf("%s imports %s", name, strings.Trim(forbidden, `"`))
			}
		}
	})
}

// What a folder of the interface may use besides itself. Pages use shared parts, never the other way around.
var layers = map[string][]string{
	// The translations are in internal/lang.
	"lib":       {"backend", "internal"},
	"backend":   {"lib"},
	"icons":     {"lib", "backend"},
	"ui":        {"lib", "backend", "icons"},
	"fields":    {"lib", "backend", "icons", "ui"},
	"updates":   {"lib", "backend", "ui"},
	"add":       {"lib", "backend", "icons", "ui", "fields"},
	"downloads": {"lib", "backend", "icons", "ui", "fields"},
	"stats":     {"lib", "backend", "icons", "ui"},
	"settings":  {"lib", "backend", "icons", "ui", "fields", "updates", "downloads"},
	"small":     {"lib", "backend", "icons", "ui", "add", "downloads"},
	"app":       {"lib", "backend", "icons", "ui", "updates", "add", "downloads", "stats", "settings"},
}

func TestTheInterfaceKeepsItsLayers(t *testing.T) {
	const source = "frontend/src/"
	imported := regexp.MustCompile(`from '(\.[^']*)'`)
	ours(t, source, []string{".ts", ".tsx"}, func(name string, content []byte) {
		folder, _, inFolder := strings.Cut(strings.TrimPrefix(name, source), "/")
		if !inFolder || strings.Contains(name, ".test.") {
			return
		}
		allowed, known := layers[folder]
		if !known {
			t.Errorf("the folder of %s has no place among the layers", name)
			return
		}
		for _, match := range imported.FindAllSubmatch(content, -1) {
			other, _, _ := strings.Cut(strings.TrimPrefix(path.Join(path.Dir(name), string(match[1])), source), "/")
			if other != folder && !slices.Contains(allowed, other) {
				t.Errorf("%s must not use %s", name, other)
			}
		}
	})
}
