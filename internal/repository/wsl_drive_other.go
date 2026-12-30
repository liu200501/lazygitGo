//go:build !windows

package repository

func mappedShare(string) (string, bool) { return "", false }
func driveExists(string) bool           { return false }
