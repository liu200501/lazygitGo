//go:build !windows

package executil

// HideChildConsoles has nothing to hide outside Windows.
func HideChildConsoles() (release func()) { return func() {} }
