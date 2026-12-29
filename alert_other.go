//go:build !windows

package main

// alert does nothing here: the error is written to the terminal.
func alert(string) {}
