package app

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestLooksAreThoseOfTheInterface(t *testing.T) {
	theme := regexp.MustCompile(`\[data-palette='(\w+)'\][^}]*?--surface: light-dark\(#(\w{6}), #(\w{6})\)`)
	found := 0
	for _, name := range []string{"base.css", "themes.css"} {
		css, err := os.ReadFile("../../frontend/src/styles/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range theme.FindAllStringSubmatch(string(css), -1) {
			found++
			hex := func(c application.RGBA) string { return fmt.Sprintf("%02x%02x%02x", c.Red, c.Green, c.Blue) }
			if l := looks[m[1]]; hex(l.light) != m[2] || hex(l.dark) != m[3] {
				t.Errorf("%s has %s and %s, not #%s and #%s", m[1], hex(l.light), hex(l.dark), m[2], m[3])
			}
		}
	}
	if found != len(looks) {
		t.Errorf("the interface has %d themes, not %d", found, len(looks))
	}
}
