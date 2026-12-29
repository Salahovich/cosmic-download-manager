// Package disk creates, places and marks downloaded files.
package disk

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Windows limits a name to 255 units. The rest is room for " (1)" and ".cosmic".
const longestName = 200

// Windows opens a device instead of a file for these, whatever the extension.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|(com|lpt)[0-9¹²³])\s*(\.|$)`)

// CleanName turns any text into a safe file name. Names come from servers, so
// they can try to leave the folder or to hide their real extension.
func CleanName(name string) string {
	name = strings.Map(func(char rune) rune {
		switch {
		case strings.ContainsRune(`<>:"/\|?*`, char):
			return '_'
		// Direction marks can make "exe.pdf" out of "fdp.exe".
		case unicode.IsControl(char), unicode.Is(unicode.Bidi_Control, char), char == unicode.ReplacementChar:
			return -1
		}
		return char
	}, name)
	name = trim(shorten(trim(name)))
	if name == "" {
		return "download"
	}
	if reserved.MatchString(name) {
		return "_" + name
	}
	return name
}

// trim drops the dots and spaces at the end, which Windows ignores.
func trim(name string) string {
	return strings.TrimRight(strings.TrimSpace(name), ". ")
}

func shorten(name string) string {
	if units(name) <= longestName {
		return name
	}
	extension := filepath.Ext(name)
	if units(extension) > 20 {
		extension = ""
	}
	stem := []rune(strings.TrimSuffix(name, extension))
	for units(string(stem))+units(extension) > longestName {
		stem = stem[:len(stem)-1]
	}
	return string(stem) + extension
}

func units(text string) int { return len(utf16.Encode([]rune(text))) }
