//go:build !linux

package app

// processFolder is the folder a process is in, "" if that cannot be told.
func processFolder(int) string { return "" }
