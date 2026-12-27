//go:build !windows

package app

import "io"

// startLocalTerminalConn is only used on Windows, where the terminal's
// bundled ConPTY replaces the system one for local terminals.
func startLocalTerminalConn(command []string, dir string, env []string) (io.ReadWriteCloser, error) {
	return nil, nil
}
