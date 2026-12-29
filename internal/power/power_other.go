//go:build !windows

// Package power keeps the computer awake, and lets it sleep or shut down.
package power

import "errors"

func KeepAwake(bool) {}

func Sleep() error { return errors.New("Cosmic cannot do this on your system yet.") }

func ShutDown() error { return errors.New("Cosmic cannot do this on your system yet.") }
