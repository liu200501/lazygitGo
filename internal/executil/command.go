package executil

import (
	"context"
	"os/exec"
)

// CommandContext builds a background command that can safely run from the GUI.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	ConfigureBackgroundCommand(cmd)
	return cmd
}
