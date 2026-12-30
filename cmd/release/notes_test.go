package main

import (
	"slices"
	"testing"
)

const example = "# What is new\n\n## 0.2.0\n\n- One.\n- Two,\n  which is long.\n\n## 0.1.0\n\n- Old.\n"

func TestNotes(t *testing.T) {
	got, err := notesOf(example, "0.2.0")
	if want := []string{"One.", "Two, which is long."}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q %v", got, err)
	}
	if got, err := notesOf(example, "0.1.0"); err != nil || !slices.Equal(got, []string{"Old."}) {
		t.Errorf("got %q %v", got, err)
	}
	if got, err := notesOf(example, "0.3.0"); err == nil {
		t.Errorf("got %q for a version that is not there", got)
	}
}

func TestNewPart(t *testing.T) {
	added := withPart(example, "0.3.0")
	if got, err := notesOf(added, "0.3.0"); err == nil {
		t.Errorf("an empty part has %q", got)
	}
	if got, err := notesOf(added, "0.2.0"); err != nil || len(got) != 2 {
		t.Errorf("the part below has %q %v", got, err)
	}
	if again := withPart(added, "0.3.0"); again != added {
		t.Errorf("added it twice:\n%s", again)
	}
}

// Without them, the release would stop after the version is on master.
func TestThisVersionHasNotes(t *testing.T) {
	t.Chdir("../..")
	if _, err := notes(); err != nil {
		t.Error(err)
	}
}
