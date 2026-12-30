package app

import (
	"context"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// askPullBlocked says which uncommitted files stopped a pull and offers the ways
// on. It reports whether it could ask.
func (a *app) askPullBlocked(blocked *repository.PullBlockedError) bool {
	if a.confirm != nil || a.session == nil {
		return false
	}
	openChanges := func() { a.setWorkspaceTab(sectionChanges) }
	request := confirmRequest{title: "Uncommitted changes stopped the pull", warning: true, icon: pushIcon}
	pull, ok := a.session.(repository.PullAutostashSession)
	if len(blocked.Untracked) > 0 || !ok {
		// A stash of tracked changes would leave untracked files in the way.
		files := append(append([]string(nil), blocked.Local...), blocked.Untracked...)
		request.message = tr("The pull has to write these files, which hold work that is not committed. Nothing was changed.")
		if len(files) > 0 {
			request.message += "\n\n" + branchNameList(files)
		}
		request.detail = "Commit, move or delete them, then pull again."
		request.confirmLabel, request.run = "Open Changes", openChanges
		a.askConfirm(request)
		return true
	}
	if len(blocked.Local) > 0 {
		request.message = tr("The pull has to write these files, which hold work that is not committed. Nothing was changed.") +
			"\n\n" + branchNameList(blocked.Local)
	} else {
		request.message = "A pull with rebase needs a working tree without uncommitted changes. Nothing was changed."
	}
	request.detail = "Stash and pull sets your changes aside, pulls, and puts them back. If they conflict with what was pulled, they also stay in the stash."
	request.confirmLabel, request.run = "Stash and pull", func() { a.pullWithAutostash(pull, blocked.Strategy) }
	request.alternativeLabel, request.alternative = "Commit first", openChanges
	a.askConfirm(request)
	return true
}

func (a *app) pullWithAutostash(pull repository.PullAutostashSession, strategy repository.PullStrategy) {
	kept := false
	a.beginRepositoryActionMessage("", "", func(ctx context.Context, _ repository.Session) error {
		var err error
		kept, err = pull.PullWithAutostash(ctx, strategy)
		return err
	}, func() {
		if !kept {
			a.notify("success", "Pulled, and your changes are back", "")
			return
		}
		a.notifyToast(appToast{
			kind:        "warning",
			title:       tr("Pulled, but your changes conflict"),
			description: tr("Resolve the conflicted files in Changes. Your changes are also still in the stash; drop that entry once you are done."),
			action:      tr("Open Changes"),
			onAction:    func() { a.setWorkspaceTab(sectionChanges) },
			timeout:     12 * time.Second,
		})
	})
}
