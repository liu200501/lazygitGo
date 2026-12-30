//go:build windows

package repository

// handBackIndex has nothing to do: there is no sudo on Windows.
func (s *gitSession) handBackIndex(run func(command ...string) (string, error)) {}
