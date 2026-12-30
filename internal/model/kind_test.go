package model

import (
	"os"
	"strings"
	"testing"
)

func TestKindsMatchTheInterface(t *testing.T) {
	source, err := os.ReadFile("../../frontend/src/lib/links.ts")
	if err != nil {
		t.Fatal(err)
	}
	// The formatter may put a long list on its own line.
	text := strings.Join(strings.Fields(string(source)), " ")
	for kind, list := range extensions {
		if !strings.Contains(text, string(kind)+": '"+list+"'") {
			t.Errorf("links.ts has another list for %s", kind)
		}
	}
}

func TestNameFromLink(t *testing.T) {
	for link, want := range map[string]string{
		"https://a.com/b/My%20File.zip?token=1": "My File.zip",
		"https://a.com/":                        "a.com.html",
		"https://a.com/folder/":                 "folder",
	} {
		if got := NameFromLink(link); got != want {
			t.Errorf("%s: got %q, want %q", link, got, want)
		}
	}
}
