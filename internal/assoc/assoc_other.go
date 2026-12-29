//go:build !windows

package assoc

import "errors"

func Now() Status { return Status{} }

func Set(on bool, flag string) error {
	return errors.New("Cosmic can only do this on Windows.")
}

func Refresh(flag string) error { return nil }

func Choose() error { return nil }
