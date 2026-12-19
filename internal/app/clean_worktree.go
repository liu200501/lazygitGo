package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cleanPreviewLines is how many of the paths a clean would delete the
// confirmation lists before it says how many more there are.
const cleanPreviewLines = 12

// confirmDiscardUnstaged is `git restore .`: every tracked file goes back to
// what the index holds. Staged changes and untracked files stay.
func (a *app) confirmDiscardUnstaged() {
	if a.actionBusy || a.session == nil {
		return
	}
	found := false
	for _, file := range a.snapshot.Files {
		if file.Tracked && file.Unstaged {
			found = true
			break
		}
	}
	if !found {
		a.notify("", "Nothing to discard", tr("No tracked file has unstaged changes."))
		return
	}
	a.askConfirm(confirmRequest{
		title:   "Discard unstaged changes",
		message: "Discard the unstaged changes of every tracked file?",
		detail: discardDetail("Staged changes and untracked files stay. One recovery copy is kept for 7 days in Saved work.",
			"Staged changes and untracked files stay. No recovery copy is kept because the Safety Journal is off."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Discarded unstaged changes"), "",
				func(ctx context.Context, session repository.Session) error {
					return requireChangesSession(session).RestoreUnstaged(ctx)
				}, nil)
		},
	})
}

// confirmCleanWorktree is `git clean -fd`, or with includeIgnored `-fdx`. It
// reads what would be deleted first and lists it in the question, so the user
// sees the files, not only a count.
func (a *app) confirmCleanWorktree(includeIgnored bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	session := a.session
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		paths, err := requireChangesSession(session).CleanPreview(ctx, includeIgnored)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			if len(paths) == 0 {
				if includeIgnored {
					a.notify("", "Nothing to remove", tr("There are no untracked or ignored files."))
				} else {
					a.notify("", "Nothing to remove", tr("There are no untracked files."))
				}
				return
			}
			a.askCleanWorktree(paths, includeIgnored)
		})
	}()
}

func (a *app) askCleanWorktree(paths []string, includeIgnored bool) {
	listed := paths
	if len(listed) > cleanPreviewLines {
		listed = listed[:cleanPreviewLines]
	}
	list := strings.Join(listed, "\n")
	if more := len(paths) - len(listed); more > 0 {
		list += fmt.Sprintf("\n… +%d", more)
	}
	request := confirmRequest{
		confirmLabel: "Remove",
		destructive:  true,
	}
	message, done := "", ""
	if includeIgnored {
		request.title = "Remove untracked and ignored files"
		message = trf("Remove %d untracked and ignored files and folders?", len(paths))
		request.detail = discardDetail(
			"This also deletes the files .gitignore hides, such as dependencies, build output and local settings. One recovery copy is kept for 7 days in Saved work.",
			"This also deletes the files .gitignore hides, such as dependencies, build output and local settings. Nothing can be recovered because the Safety Journal is off.")
		done = tr("Removed untracked and ignored files")
	} else {
		request.title = "Remove untracked files"
		message = trf("Remove %d untracked files and folders?", len(paths))
		request.detail = discardDetail("Ignored files stay. One recovery copy is kept for 7 days in Saved work.",
			"Ignored files stay. No recovery copy is kept because the Safety Journal is off.")
		done = tr("Removed untracked files")
	}
	// The message is already translated; the paths are not words to translate.
	request.message = message
	request.detail = tr(request.detail) + "\n\n" + list
	request.run = func() {
		a.beginRepositoryActionMessage(done, "",
			func(ctx context.Context, session repository.Session) error {
				return requireChangesSession(session).CleanWorktree(ctx, includeIgnored)
			}, nil)
	}
	a.askConfirm(request)
}
