// Package secret locks small texts, so that only this person on this computer
// can read them again.
package secret

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Seal uses the key that Windows keeps for the person who is signed in.
func Seal(text []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(text), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

// Open fails for what another person or computer has sealed.
func Open(sealed []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(sealed), nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func blob(data []byte) *windows.DataBlob {
	if len(data) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
}

func take(b windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return append([]byte{}, unsafe.Slice(b.Data, b.Size)...)
}
