//go:build !windows

package browser

import "errors"

// Browsers keep this in files on other systems, which is not made yet.

func registered(string, string) string { return "" }

func register(string, string, string) error {
	return errors.New("Cosmic can only be connected to browsers on Windows yet.")
}

func unregister(string, string) error { return nil }

func installed(known) string { return "" }

func ancestors() []string { return nil }

func iconOf(string) string { return "" }
