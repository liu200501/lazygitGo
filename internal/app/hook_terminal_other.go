//go:build !windows

package app

import (
	"io"
	"os"
)

func openTerminal() (io.ReadWriter, func()) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, func() {}
	}
	return f, func() { _ = f.Close() }
}
