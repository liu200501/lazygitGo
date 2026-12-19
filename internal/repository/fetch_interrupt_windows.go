package repository

import "os/exec"

// configureInterruptibleCommand stops Git and its helpers when the context is
// cancelled.
func configureInterruptibleCommand(command *exec.Cmd) { configureCloneCommand(command) }
