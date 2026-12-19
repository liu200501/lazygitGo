//go:build !windows

package repository

import (
	"context"
	"os/exec"
)

// ShellCommand runs a user's command line with sh.
func ShellCommand(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", line)
}
