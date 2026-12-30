package app

import (
	"os/exec"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hidden keeps a command of a test that runs without a console from opening
// one, so a window that does appear is the app's doing.
func hidden(cmd *exec.Cmd) *exec.Cmd {
	repository.ConfigureBackgroundCommand(cmd)
	return cmd
}
