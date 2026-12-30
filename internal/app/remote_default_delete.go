package app

import (
	"context"
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// isRemoteDefault reports whether branch is the one the remote's HEAD was last
// seen pointing at, which a server refuses to delete.
func isRemoteDefault(remote repository.Remote, branch repository.RemoteBranch) bool {
	return remote.DefaultBranch != "" && remote.DefaultBranch == branch.Name
}

// defaultBranchWarning says why deleting a default branch is likely to fail.
// The record can be out of date, so the delete stays possible.
func defaultBranchWarning(remote repository.Remote, branch repository.RemoteBranch) string {
	return trf("%s is the default branch of %s, and the remote will refuse to delete it. Change the default branch on the server first. If you already have, delete anyway.", branch.Name, remote.Name)
}

// remoteDeleteError puts a server's refusal to delete its default branch in
// words; any other failure is left as Git reported it.
func remoteDeleteError(err error, remote, branch string) error {
	if err == nil || !strings.Contains(err.Error(), "refusing to delete the current branch") {
		return err
	}
	return errors.New(trf("%s is the default branch of %s, so the remote refused to delete it. Change the default branch on the server first.", branch, remote))
}

// confirmForgetRemoteBranch removes a remote branch from the list without
// deleting it on the server.
func (a *app) confirmForgetRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	qualified := remote.Name + "/" + branch.Name
	a.askConfirm(confirmRequest{
		title:        "Remove from list",
		message:      trf("Remove %s from the list?", qualified),
		detail:       "Only this repository's copy is removed. The branch on the server is not touched, and the next fetch lists it again.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Removed %s from the list", qualified), "",
				func(ctx context.Context, session repository.Session) error {
					tracking, ok := session.(repository.RemoteTrackingSession)
					if !ok {
						return errors.New("this repository cannot remove a remote branch from the list")
					}
					return tracking.ForgetRemoteBranch(ctx, remote.Name, branch.Name)
				}, nil)
		},
	})
}
