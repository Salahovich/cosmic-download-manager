//go:build !windows

// Package secret locks small texts, so that only this person on this computer
// can read them again.
package secret

import "errors"

var errNone = errors.New("there is no safe place for secrets on this system yet")

func Seal([]byte) ([]byte, error) { return nil, errNone }

func Open([]byte) ([]byte, error) { return nil, errNone }
