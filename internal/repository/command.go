package repository

import (
	"os/exec"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

func configureBackgroundCommand(command *exec.Cmd) {
	executil.ConfigureBackgroundCommand(command)
}

// ConfigureBackgroundCommand applies the same hidden-process behavior used by
// the repository's Git runner to other background commands.
func ConfigureBackgroundCommand(command *exec.Cmd) {
	configureBackgroundCommand(command)
}
