//go:build !windows

package network

import "net/url"

// Offline is not known here, so a download that breaks simply fails.
func Offline() bool { return false }

func ofSystem(*url.URL) *url.URL { return nil }
