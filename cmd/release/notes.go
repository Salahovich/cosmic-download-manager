package main

import (
	"fmt"
	"os"
	"strings"
)

const changelog = "CHANGELOG.md"

// notesOf returns what is new in a version: the lines of its list in the changelog.
func notesOf(text, version string) ([]string, error) {
	var notes []string
	inside := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			inside = heading == version
			continue
		}
		if !inside || line == "" {
			continue
		}
		if note, ok := strings.CutPrefix(line, "- "); ok {
			notes = append(notes, strings.TrimSpace(note))
		} else if line != "-" && len(notes) > 0 {
			// A long one goes on in the next line.
			notes[len(notes)-1] += " " + line
		}
	}
	if len(notes) == 0 {
		return nil, fmt.Errorf("%s does not say what is new in %s", changelog, version)
	}
	return notes, nil
}

// withPart adds an empty part for a version above the others, unless it is there.
func withPart(text, version string) string {
	heading := "## " + version + "\n"
	if strings.Contains(text, "\n"+heading) {
		return text
	}
	part := heading + "\n- \n\n"
	if first := strings.Index(text, "\n## "); first >= 0 {
		return text[:first+1] + part + text[first+1:]
	}
	return strings.TrimRight(text, "\n") + "\n\n" + strings.TrimRight(part, "\n") + "\n"
}

// notes reads the changelog of the project for the version it has now.
func notes() ([]string, error) {
	number, err := version()
	if err != nil {
		return nil, err
	}
	text, err := readText(changelog)
	if err != nil {
		return nil, err
	}
	return notesOf(text, number)
}

func readText(path string) (string, error) {
	text, err := os.ReadFile(path)
	// Git on Windows can write the other line ends.
	return strings.ReplaceAll(string(text), "\r\n", "\n"), err
}

func printNotes() error {
	lines, err := notes()
	if err != nil {
		return err
	}
	for _, line := range lines {
		fmt.Println("-", line)
	}
	return nil
}
