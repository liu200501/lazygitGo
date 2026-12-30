package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A pull or merge request opened in a worktree of its own: its code is there to
// read and run, and the work in this folder stays as it is.

// requestRemote is the remote of the project the request was made in, which
// with a fork is not always origin.
func (a *app) requestRemote(item forge.ChangeRequest) string {
	project := forge.RequestProjectURL(item.URL)
	if project != "" {
		for _, remote := range a.snapshot.Remotes {
			if strings.EqualFold(remoteWebRepositoryPath(a.remoteWebAddress(remote)), project) {
				return remote.Name
			}
		}
	}
	return a.requestRemoteName()
}

// requestHeadRef is the ref the server keeps for the request's code, and the
// local branch it goes to. Bitbucket Cloud keeps none.
func requestHeadRef(item forge.ChangeRequest) (ref, branch string) {
	switch item.Provider {
	case forge.GitHub, forge.Gitea:
		return fmt.Sprintf("refs/pull/%d/head", item.Number), fmt.Sprintf("pr-%d", item.Number)
	case forge.GitLab:
		return fmt.Sprintf("refs/merge-requests/%d/head", item.Number), fmt.Sprintf("mr-%d", item.Number)
	case forge.Bitbucket:
		if base, ok := bitbucketRequestBase(item.URL); ok && bitbucketServerWebBase(base) {
			return fmt.Sprintf("refs/pull-requests/%d/from", item.Number), fmt.Sprintf("pr-%d", item.Number)
		}
	case forge.Gerrit:
		if item.PatchSet > 0 {
			return fmt.Sprintf("refs/changes/%02d/%d/%d", item.Number%100, item.Number, item.PatchSet),
				fmt.Sprintf("change-%d-%d", item.Number, item.PatchSet)
		}
	}
	return "", ""
}

// requestOwnBranch is the source branch when it can be checked out by its name:
// it is in the request's own project and the request is still open.
func requestOwnBranch(item forge.ChangeRequest) string {
	if item.CrossRepo || item.State != forge.StateOpen || item.Provider == forge.Gerrit {
		return ""
	}
	return item.SourceBranch
}

func (a *app) canOpenRequestWorktree(item forge.ChangeRequest) bool {
	if _, ok := a.session.(repository.RequestCheckoutSession); !ok || !a.canMutateGitWorkspace() || a.requestRemote(item) == "" {
		return false
	}
	code := a.requestCode(item, "")
	return code.ref != "" || code.own != "" || code.fork != ""
}

// openRequestWorktree fetches the request's code and opens it in a worktree,
// the one it already has if there is one.
func (a *app) openRequestWorktree(item forge.ChangeRequest) {
	if a.actionBusy || !a.canOpenRequestWorktree(item) {
		return
	}
	code := a.requestCode(item, "")
	remote, own, branch := code.remote, code.own, code.branch
	if worktree, ok := a.branchWorktree(branch); ok && !worktree.Missing {
		if worktree.Current {
			a.notify("", "Already checked out here", trf("This folder is on %s, the branch of this request.", branch))
			return
		}
		a.openWorktree(worktree)
		return
	}
	start := ""
	a.beginRepositoryActionMessage(trf("Fetched %s", requestNumberText(item)), "",
		func(ctx context.Context, session repository.Session) error {
			fetcher, ok := session.(repository.RequestCheckoutSession)
			if !ok {
				return errors.New("this repository cannot fetch requests")
			}
			if own != "" {
				return a.requestCodeFailure(ctx, item, fetcher.FetchRemoteTracking(ctx, remote, own))
			}
			var err error
			branch, err = code.fetchBranch(ctx, fetcher)
			return a.requestCodeFailure(ctx, item, err)
		}, func() {
			if own != "" && !a.localBranchListed(own) {
				start = remote + "/" + own
			}
			a.openBranchWorktree(branch, start)
		})
}

func (a *app) localBranchListed(name string) bool {
	for _, branch := range a.snapshot.Branches {
		if branch.Name == name {
			return true
		}
	}
	return false
}
