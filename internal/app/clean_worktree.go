package app

import (
	"context"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// confirmDiscardUnstaged is `git restore .`: every tracked file goes back to
// what the index holds. Staged changes and untracked files stay.
func (a *app) confirmDiscardUnstaged() {
	if a.actionBusy || a.session == nil {
		return
	}
	var files []repository.File
	for _, file := range a.snapshot.Files {
		if file.Tracked && file.Unstaged {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		a.notify("", "Nothing to discard", tr("No tracked file has unstaged changes."))
		return
	}
	unchanged := a.discardGuard(files)
	a.askConfirm(confirmRequest{
		title:   "Discard unstaged changes",
		message: "Discard the unstaged changes of every tracked file?",
		detail: discardCopyDetail("Staged changes and untracked files stay. One recovery copy is kept for 7 days in Saved work.",
			"Staged changes and untracked files stay. The Safety Journal keeps a copy for 7 days, and Ctrl+Z brings the changes back.",
			"Staged changes and untracked files stay. No recovery copy is kept because the Safety Journal is off."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Discarded unstaged changes"), "",
				func(ctx context.Context, session repository.Session) error {
					if err := unchanged(ctx, session); err != nil {
						return err
					}
					return requireChangesSession(session).RestoreUnstaged(ctx)
				}, nil)
		},
	})
}

// confirmCleanWorktree is `git clean -fd`, or with includeIgnored `-fdx`. The
// question opens at once, with Remove held back, and the files git would
// delete are read behind it and listed when they arrive: on a huge working
// tree that read takes a while, and the window must never wait for it. Closing
// the question or pressing Escape stops the read.
func (a *app) confirmCleanWorktree(includeIgnored bool) {
	if a.actionBusy || a.session == nil || a.confirm != nil {
		return
	}
	session := a.session
	generation := a.generation
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	request := confirmRequest{
		confirmLabel:  "Remove",
		destructive:   true,
		disabled:      true,
		checkingLabel: tr("Finding the files to remove…"),
		cancelCheck:   cancel,
	}
	// The list's box is part of the question from the start and stays empty
	// until the read arrives.
	found := new(confirmNotice)
	request.notice = func() confirmNotice { return *found }
	done := ""
	if includeIgnored {
		request.title = "Remove untracked and ignored files"
		request.message = tr("Remove the untracked and ignored files and folders?")
		request.detail = discardDetail(
			"This also deletes the files .gitignore hides, such as dependencies, build output and local settings. One recovery copy is kept for 7 days in Saved work.",
			"This also deletes the files .gitignore hides, such as dependencies, build output and local settings. Nothing can be recovered because the Safety Journal is not set to Full.")
		if repository.CurrentSafetyLevel() == repository.SafetyEssential {
			request.detail = "This also deletes the files .gitignore hides, such as dependencies, build output and local settings. Only the untracked files are copied, for 7 days. The ignored ones cannot be recovered unless the Safety Journal is set to Full."
		}
		done = tr("Removed untracked and ignored files")
	} else {
		request.title = "Remove untracked files"
		request.message = tr("Remove the untracked files and folders?")
		request.detail = discardCopyDetail("Ignored files stay. One recovery copy is kept for 7 days in Saved work.",
			"Ignored files stay. The Safety Journal keeps a copy for 7 days, and Ctrl+Z brings the files back.",
			"Ignored files stay. No recovery copy is kept because the Safety Journal is off.")
		done = tr("Removed untracked files")
	}
	request.run = func() {
		a.beginRepositoryActionMessage(done, "",
			func(ctx context.Context, session repository.Session) error {
				return requireChangesSession(session).CleanWorktree(ctx, includeIgnored, found.items)
			}, nil)
	}
	a.askConfirm(request)
	shown := a.confirm
	if shown == nil {
		cancel()
		return
	}
	go func() {
		defer a.recoverBackground()
		defer cancel()
		paths, err := requireChangesSession(session).CleanPreview(ctx, includeIgnored)
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			// Closed, or another question or repository took over meanwhile.
			if generation != a.generation || a.confirm != shown {
				return
			}
			switch {
			case err != nil:
				a.cancelConfirm()
				a.notifyError(err)
			case len(paths) == 0:
				a.cancelConfirm()
				if includeIgnored {
					a.notify("", "Nothing to remove", tr("There are no untracked or ignored files."))
				} else {
					a.notify("", "Nothing to remove", tr("There are no untracked files."))
				}
			default:
				fillCleanWorktreeRequest(shown, found, paths, includeIgnored)
			}
		})
	}()
}

// fillCleanWorktreeRequest shows what the read found and lets Remove go. The
// notice lists every path in a scrolling list that draws only the rows in
// view, so thousands of files cost nothing.
func fillCleanWorktreeRequest(request *confirmRequest, found *confirmNotice, paths []string, includeIgnored bool) {
	if includeIgnored {
		request.message = trf("Remove %d untracked and ignored files and folders?", len(paths))
	} else {
		request.message = trf("Remove %d untracked files and folders?", len(paths))
	}
	*found = confirmNotice{title: tr("These will be removed:"), items: paths, warn: true}
	request.disabled, request.settled = false, true
}
