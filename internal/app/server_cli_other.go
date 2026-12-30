//go:build !windows

package app

import "io"

// commandOutput is where a command writes: where it was told to.
func commandOutput(stdout, stderr io.Writer) (io.Writer, io.Writer, func()) {
	return stdout, stderr, func() {}
}
