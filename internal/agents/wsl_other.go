//go:build !windows

package agents

// Mark is for Windows alone.
func Mark(int) string { return "" }

// WSLShell is for Windows alone.
func WSLShell(int, Running) (distribution, mark string, ok bool) { return "", "", false }
