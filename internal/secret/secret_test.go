//go:build windows

package secret

import (
	"bytes"
	"testing"
)

func TestSealAndOpen(t *testing.T) {
	text := []byte("session=abc")
	sealed, err := Seal(text)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, text) {
		t.Error("the text can be read")
	}
	if opened, err := Open(sealed); err != nil || !bytes.Equal(opened, text) {
		t.Errorf("got %q, %v", opened, err)
	}
	sealed[len(sealed)/2] ^= 1
	if _, err := Open(sealed); err == nil {
		t.Error("a damaged one was opened")
	}
}
