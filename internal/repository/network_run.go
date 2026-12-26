package repository

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
)

// RunNetworkGit runs a Git command that talks to a remote, for a caller without
// a session. Cancelling ctx, which command must have been made with, stops
// Git's helpers too and removes the unfinished downloads. The error says what
// kind of failure it is and carries no secrets. Set command.Dir first.
func RunNetworkGit(ctx context.Context, command *exec.Cmd) error {
	dir := command.Dir
	configureBackgroundCommand(command)
	configureInterruptibleCommand(command)
	command.WaitDelay = 5 * time.Second
	output := &executil.BoundedOutput{Limit: cloneDiagnosticLimit}
	command.Stdout, command.Stderr = output, output

	objects := objectPackDirectory(ctx, dir)
	before := temporaryPacks(objects)
	err := command.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		removeAbandonedPacks(objects, before)
		return ctxErr
	}
	if err == nil {
		return nil
	}
	if said := output.String(); said != "" {
		err = errors.New(said)
	}
	return safeNetworkError(err, false)
}
