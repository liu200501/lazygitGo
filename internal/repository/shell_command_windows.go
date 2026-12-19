//go:build windows

package repository

import (
	"context"
	"os/exec"
	"syscall"
)

// ShellCommand runs a user's command line with cmd.exe. The line is handed over
// as written: Go would otherwise escape its quotes with backslashes, which cmd
// does not read, so `git commit -m "two words"` would fall apart.
func ShellCommand(ctx context.Context, line string) *exec.Cmd {
	command := exec.CommandContext(ctx, "cmd")
	// /S strips exactly the outer pair of quotes added here.
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + line + `"`}
	return command
}
