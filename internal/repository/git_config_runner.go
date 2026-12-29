package repository

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
)

// errGitConfigUnset says that a setting has no value.
var errGitConfigUnset = errors.New("the key is not found")

// runHiddenGitConfigCmd runs Lazygit's `git config` lookups. Lazygit builds
// these exec.Cmd values itself and starts them without going through its
// command runner, so the GUI-safe child-process attributes must be applied
// here; otherwise every repository open flashes a console window on Windows.
func runHiddenGitConfigCmd(cmd *exec.Cmd) (string, error) {
	routeWSLGit(cmd)
	configureBackgroundCommand(cmd)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard

	err := cmd.Run()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		if waitStatus, ok := exitError.Sys().(syscall.WaitStatus); ok && waitStatus.ExitStatus() == 1 {
			return "", fmt.Errorf("%w for %s", errGitConfigUnset, cmd.Args)
		}
		return "", err
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(stdout.String(), "\000"), nil
}
