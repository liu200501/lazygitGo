//go:build !windows

package app

import "syscall"

// lowerProcessPriority makes the app, and every git process it starts, yield to
// whatever else the user is running.
func lowerProcessPriority() {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
}
