package app

import (
	"context"
	"fmt"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A branch often exists twice: locally and on its remote. These helpers find
// the other half, so either row can delete the local branch, the remote one, or
// both, each behind its own confirmation.

// remoteCounterpart is the remote branch a local branch tracks, or failing
// that one of the same name on origin (else on any remote).
func (a *app) remoteCounterpart(branch repository.Branch) (remoteBranchEntry, bool) {
	find := func(remoteName, name string) (remoteBranchEntry, bool) {
		for _, remote := range a.snapshot.Remotes {
			if remote.Name != remoteName {
				continue
			}
			for _, candidate := range remote.Branches {
				if candidate.Name == name && name != "HEAD" {
					return remoteBranchEntry{remote: remote, branch: candidate}, true
				}
			}
		}
		return remoteBranchEntry{}, false
	}
	if branch.UpstreamRemote != "" && branch.UpstreamBranch != "" {
		if entry, ok := find(branch.UpstreamRemote, branch.UpstreamBranch); ok {
			return entry, true
		}
	}
	if entry, ok := find("origin", branch.Name); ok {
		return entry, true
	}
	for _, remote := range a.snapshot.Remotes {
		if entry, ok := find(remote.Name, branch.Name); ok {
			return entry, true
		}
	}
	return remoteBranchEntry{}, false
}

// localCounterpart is the local branch that tracks a remote branch or has its
// name. The checked-out branch is never offered: it cannot be deleted.
func (a *app) localCounterpart(entry remoteBranchEntry) (repository.Branch, bool) {
	for _, branch := range a.snapshot.Branches {
		if branch.Head {
			continue
		}
		if branch.UpstreamRemote == entry.remote.Name && branch.UpstreamBranch == entry.branch.Name {
			return branch, true
		}
	}
	for _, branch := range a.snapshot.Branches {
		if !branch.Head && branch.Name == entry.branch.Name {
			return branch, true
		}
	}
	return repository.Branch{}, false
}

// confirmDeleteLocalAndRemote deletes a branch on both sides after one
// confirmation. The local half goes first: when Git refuses it (not merged
// without force, or checked out elsewhere) the remote branch is left alone.
func (a *app) confirmDeleteLocalAndRemote(branch repository.Branch, entry remoteBranchEntry, force bool) {
	if a.actionBusy || a.session == nil || branch.Head {
		return
	}
	title, label := "Delete Local and Remote Branch", "Delete both"
	message := trf("Delete %s and %s?", branchDisplay(branch), entry.ref())
	detail := "The local branch must already be merged. The remote branch is deleted on the server, and anyone tracking it will lose it."
	done := trf("Deleted %s and %s", branchDisplay(branch), entry.ref())
	if force {
		title, label = "Force Delete Local and Remote Branch", "Force delete both"
		message = trf("Force delete %s and %s?", branchDisplay(branch), entry.ref())
		detail = "Commits that are not merged into HEAD or its upstream are discarded with the local branch. The remote branch is deleted on the server, and anyone tracking it will lose it."
		done = trf("Force deleted %s and %s", branchDisplay(branch), entry.ref())
	}
	// The server is likely to refuse its default branch, so that is asked
	// first: the local branch must not go when the remote one cannot.
	remoteFirst := isRemoteDefault(entry.remote, entry.branch)
	if remoteFirst {
		detail, label = defaultBranchWarning(entry.remote, entry.branch), "Delete anyway"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.guardDeleteBranch(branch.Name, func() {
				a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
					branches := requireBranchRemoteSession(session)
					deleteRemote := func() error {
						return remoteDeleteError(branches.DeleteRemoteBranch(ctx, entry.remote.Name, entry.branch.Name), entry.remote.Name, entry.branch.Name)
					}
					if remoteFirst {
						if err := deleteRemote(); err != nil {
							return err
						}
						return branches.DeleteBranch(ctx, branch.Name, force)
					}
					if err := branches.DeleteBranch(ctx, branch.Name, force); err != nil {
						return fmt.Errorf("%w (the remote branch %s was not touched)", err, entry.ref())
					}
					return deleteRemote()
				}, nil)
			})
		},
	})
}
