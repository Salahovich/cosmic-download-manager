//go:build !windows

package update

import "errors"

func start(string, []string) error { return errors.New("this only works on Windows") }
