//go:build !windows

package repository

func systemPathDirectories() []string    { return nil }
func registeredGitDirectories() []string { return nil }
