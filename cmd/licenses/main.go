// Licenses writes the licences of everything that is inside Cosmic to
// frontend/public/licenses.txt, which the page About shows. Run it from the
// folder of the project after a change of dependencies.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type part struct{ name, folder string }

// borrowed names parts that come without their licence, and another part by the
// same people with the same one: MPL-2.0 for the first, MIT for the second.
var borrowed = map[string]string{
	"github.com/go-llsqlite/adapter": "github.com/anacrolix/torrent",
	"@wailsio/runtime":               "github.com/wailsapp/wails/v3",
}

var isLicense = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice|unlicense)`)

func main() {
	log.SetFlags(0)
	parts := append(goParts(), npmParts()...)
	// Many have the same text, which is only there once.
	names := map[string][]string{}
	texts := []string{}
	missing := []string{}
	folders := map[string]string{}
	for _, p := range parts {
		name, _, _ := strings.Cut(p.name, " ")
		folders[name] = p.folder
	}
	for _, p := range parts {
		text := read(p.folder)
		if name, _, _ := strings.Cut(p.name, " "); text == "" && borrowed[name] != "" {
			text = read(folders[borrowed[name]])
		}
		if text == "" {
			missing = append(missing, p.name)
			continue
		}
		if names[text] == nil {
			texts = append(texts, text)
		}
		names[text] = append(names[text], p.name)
	}
	if len(missing) > 0 {
		log.Fatalln("no licence found for", strings.Join(missing, ", "))
	}
	var out bytes.Buffer
	out.WriteString("Cosmic contains the work of many people. These are their licences.\n")
	out.WriteString("The source of each part is at the address in its name, or at npmjs.com.\n")
	for _, text := range texts {
		fmt.Fprintf(&out, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 72), strings.Join(names[text], "\n"), text)
	}
	if err := os.WriteFile("frontend/public/licenses.txt", out.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d parts, %d texts, %d KB\n", len(parts), len(texts), out.Len()>>10)
}

// goParts are the modules that end up in the program for Windows, and Go itself.
func goParts() []part {
	command := exec.Command("go", "list", "-deps", "-tags", "production,nowebtorrent", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
	command.Env = append(os.Environ(), "GOOS=windows")
	command.Stderr = os.Stderr
	text, err := command.Output()
	if err != nil {
		log.Fatal(err)
	}
	lines := strings.FieldsFunc(string(text), func(r rune) bool { return r == '\n' || r == '\r' })
	slices.Sort(lines)
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		log.Fatal(err)
	}
	parts := []part{{"The Go programming language", strings.TrimSpace(string(root))}}
	for _, line := range slices.Compact(lines) {
		name, folder, _ := strings.Cut(line, "\t")
		parts = append(parts, part{name, folder})
	}
	return parts
}

// npmParts are the packages that the interface is built from, without the tools that build it.
func npmParts() []part {
	parts := []part{}
	seen := map[string]bool{}
	var visit func(folder string)
	visit = func(folder string) {
		var project struct {
			Version      string
			Dependencies map[string]string
		}
		text, err := os.ReadFile(filepath.Join(folder, "package.json"))
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(text, &project); err != nil {
			log.Fatal(err)
		}
		needed := []string{}
		for name := range project.Dependencies {
			needed = append(needed, name)
		}
		slices.Sort(needed)
		for _, name := range needed {
			if seen[name] {
				continue
			}
			seen[name] = true
			inside := filepath.Join("frontend/node_modules", name)
			var own struct{ Version string }
			if text, err := os.ReadFile(filepath.Join(inside, "package.json")); err == nil {
				_ = json.Unmarshal(text, &own)
			}
			parts = append(parts, part{name + " " + own.Version, inside})
			visit(inside)
		}
	}
	visit("frontend")
	return parts
}

// read joins the licence files in a folder, or in the one above for a part of a bigger module.
func read(folder string) string {
	for range 2 {
		entries, err := os.ReadDir(folder)
		if err != nil {
			return ""
		}
		texts := []string{}
		for _, entry := range entries {
			if entry.IsDir() || !isLicense.MatchString(entry.Name()) || strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			text, err := os.ReadFile(filepath.Join(folder, entry.Name()))
			if err != nil {
				log.Fatal(err)
			}
			texts = append(texts, strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")))
		}
		if len(texts) > 0 {
			return strings.Join(texts, "\n\n")
		}
		folder = filepath.Dir(folder)
	}
	return ""
}
