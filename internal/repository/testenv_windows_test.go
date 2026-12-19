//go:build windows

package repository

import "golang.org/x/sys/windows"

// detachStandardHandles makes the test process look like the app, a GUI program
// with no standard handles. With go test's redirected ones, a child started in a
// pseudoconsole writes to them instead, and its output never reaches the caller.
// os.Stdout keeps the handle it took at start, so test output is unaffected.
func detachStandardHandles() {
	for _, which := range []uint32{windows.STD_INPUT_HANDLE, windows.STD_OUTPUT_HANDLE, windows.STD_ERROR_HANDLE} {
		_ = windows.SetStdHandle(which, 0)
	}
}
