//go:build !windows

package repository

import (
	"os"
	"os/exec"
	"syscall"
)

// configureInterruptibleCommand asks Git and its helpers to stop when the
// context is cancelled, leaving them a moment to tidy up before WaitDelay.
func configureInterruptibleCommand(command *exec.Cmd) {
	configureCloneCommand(command)
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-command.Process.Pid, syscall.SIGTERM)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
}
