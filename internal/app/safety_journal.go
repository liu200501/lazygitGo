package app

import (
	"context"
	s "github.com/egoist/mygo/style"

	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// notifyRepositorySuccess attaches an immutable operation ID to immediate
// Undo. Later clicks resolve that ID in the latest snapshot and revalidate the
// repository in UndoOperation, never replaying an arbitrary reflog entry.
func (a *app) notifyRepositorySuccess(message string, previous map[string]bool) {
	a.notifyRepositorySuccessDetail(message, "", previous)
}

// notifyRepositorySuccessDetail is notifyRepositorySuccess with a line that
// says what happened and what to do next.
func (a *app) notifyRepositorySuccessDetail(message, detail string, previous map[string]bool) {
	if message == "" {
		return
	}
	for _, record := range a.snapshot.Operations {
		if previous[record.ID] || !record.CanUndo() {
			continue
		}
		id := record.ID
		a.pendingToasts = append(a.pendingToasts, appToast{
			kind: "success", title: tr(message), description: detail, action: tr("Undo"), timeout: 8 * time.Second,
			onAction: func() { a.confirmUndoOperationID(id) },
		})
		return
	}
	a.notify("success", message, detail)
}

// notifyUndoable confirms a change the journal records and puts Undo on the
// notice. The button asks for the latest change when pressed, not for a record
// found now: the list on screen does not hold the new record yet. With the
// journal off there is no record, and so no button.
func (a *app) notifyUndoable(title string) { a.notifyUndoableDetail(title, "") }

// notifyUndoableDetail is notifyUndoable with a line that says what happened.
func (a *app) notifyUndoableDetail(title, detail string) {
	a.noteLatestChange(title)
	a.pendingToasts = append(a.pendingToasts, a.undoableToast(appToast{kind: "success", title: title, description: detail, timeout: 6 * time.Second}))
}

// undoableToast puts Undo on a notice of a change the journal recorded.
func (a *app) undoableToast(toast appToast) appToast {
	if a.safetyJournalLevel() != repository.SafetyOff {
		toast.action, toast.onAction = tr("Undo")+" (Ctrl+Z)", a.confirmUndo
	}
	return toast
}

func (a *app) confirmUndoOperationID(id string) {
	for _, record := range a.snapshot.Operations {
		if record.ID == id {
			a.confirmUndoOperation(record)
			return
		}
	}
	a.notify("", tr("Undo is unavailable"), tr("The safety journal entry is no longer available in this repository."))
}

func (a *app) confirmUndoOperation(record repository.OperationRecord) {
	if a.actionBusy || a.session == nil || !record.CanUndo() {
		return
	}
	detail := tr("lazygitGo will first verify that HEAD, the branch and the working tree still match the operation. Newer work stops Undo before anything is overwritten.")
	switch record.UndoKind {
	case repository.UndoRestoreIndex:
		detail = tr("Only the staging is reverted; your files are not changed. Undo stops if the index or HEAD changed since.")
	case repository.UndoRestoreFile, repository.UndoRestoreRef, repository.UndoRestorePaths:
		detail = tr("Only this one change is reverted. Undo stops if it was changed again since.")
	}
	a.askConfirm(confirmRequest{
		title:        "Undo Repository Operation",
		message:      trf("Undo %s?", record.Summary),
		detail:       detail,
		confirmLabel: "Undo",
		run: func() {
			id := record.ID
			a.beginRepositoryActionMessage(trf("Undid %s", record.Summary), "", func(ctx context.Context, session repository.Session) error {
				return session.UndoOperation(ctx, id)
			}, func() {
				// The journal marks it undone; show that now rather than when the
				// details next load, so an immediate second Ctrl+Z moves on to the
				// change before it instead of offering this one again.
				operations := slices.Clone(a.snapshot.Operations)
				for i := range operations {
					if operations[i].ID == id && operations[i].UndoneAt == 0 {
						operations[i].UndoneAt = time.Now().Unix()
					}
				}
				a.snapshot.Operations = operations
			})
		},
	})
}

func (a *app) confirmDeleteOperation(record repository.OperationRecord) {
	if a.actionBusy || a.session == nil || !record.CanDelete() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Safety Journal Entry",
		message:      trf("Delete %s?", record.Summary),
		detail:       "This removes the journal entry and its Undo action. The files it saved stay in the list as a recovery point.",
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %s", record.Summary), "", func(ctx context.Context, session repository.Session) error {
				return session.DeleteOperation(ctx, record.ID)
			}, func() {
				a.snapshot.Operations = slices.DeleteFunc(slices.Clone(a.snapshot.Operations), func(entry repository.OperationRecord) bool {
					return entry.ID == record.ID
				})
			})
		},
	})
}

func operationStatusLabel(record repository.OperationRecord) string {
	if record.UndoneAt != 0 {
		return tr("Undone")
	}
	if record.Status == repository.OperationUndoing {
		return tr("Undoing")
	}
	if record.UndoStartedAt != 0 {
		return tr("Undo interrupted")
	}
	if record.ActiveOperation != repository.OperationTypeNone || record.RebasePaused {
		return tr("In progress")
	}
	switch record.Status {
	case repository.OperationSucceeded:
		if record.CanUndo() {
			return tr("Recoverable")
		}
		return tr("Completed")
	case repository.OperationInterrupted, repository.OperationPending:
		return tr("Interrupted")
	case repository.OperationFailed:
		return tr("Failed")
	default:
		return record.Status
	}
}

func operationHeadDetail(record repository.OperationRecord) string {
	const short = 7
	before, after := record.HeadBefore, record.HeadAfter
	if len(before) > short {
		before = before[:short]
	}
	if len(after) > short {
		after = after[:short]
	}
	if before == "" && after == "" {
		return ""
	}
	if before == "" {
		return "→ " + after
	}
	if after == "" || before == after {
		return before
	}
	return before + " → " + after
}

// operationScopeDetail keeps journal provenance visible when several tabs or
// linked worktrees share a journal. Older records without a branch still show
// whichever immutable scope they captured.
func operationScopeDetail(record repository.OperationRecord) string {
	branch := record.Branch
	if record.BranchAfter != "" && record.BranchAfter != branch {
		if branch == "" {
			branch = record.BranchAfter
		} else {
			branch += " → " + record.BranchAfter
		}
	}
	if branch != "" && record.Worktree != "" {
		return branch + " · " + record.Worktree
	}
	if branch != "" {
		return branch
	}
	return record.Worktree
}

// emptyJournalState is the centered note of a list with nothing in it.
func emptyJournalState(title, hint string) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(34, 20), s.NoShrink(true)).Children(func() {
		ui.Icon(softResetIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold))
		if hint != "" {
			ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.TextAlign(s.Center), s.MaxWidth(440))
		}
	})
}

// journalScopeDetail is where an entry ran. The checkout's path is shown only
// when it is not the repository on screen, since it repeats on every row of
// the usual single-repository list.
func (a *app) journalScopeDetail(record repository.OperationRecord) string {
	if record.Worktree == a.snapshot.Root {
		record.Worktree = ""
	}
	return operationScopeDetail(record)
}
