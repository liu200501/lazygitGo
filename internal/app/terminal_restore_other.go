//go:build !windows

package app

func systemIsEnding() bool { return false }
