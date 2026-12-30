//go:build !windows

package guard

import "context"

func protection() bool { return false }

// Infected needs Windows.
func Infected(error) bool { return false }

func scan(context.Context, string, string) *finding { return nil }

func maker(_ context.Context, _, name string) (string, *finding) { return "", unknownPublisher(name) }
