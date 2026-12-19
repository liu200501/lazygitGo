package app

import (
	"context"
	"fmt"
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
	if message == "" {
		return
	}
	for _, record := range a.snapshot.Operations {
		if previous[record.ID] || !record.CanUndo() {
			continue
		}
		id := record.ID
		a.pendingToasts = append(a.pendingToasts, appToast{
			kind: "success", title: tr(message), action: tr("Undo"), timeout: 8 * time.Second,
			onAction: func() { a.confirmUndoOperationID(id) },
		})
		return
	}
	a.notify("success", message, "")
}

// notifyUndoable confirms a change the journal records and puts Undo on the
// notice. The button asks for the latest change when pressed, not for a record
// found now: the list on screen does not hold the new record yet. Changes-page
// actions are recorded whether or not the journal switch is on.
func (a *app) notifyUndoable(title string) {
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind: "success", title: title, action: tr("Undo") + " (Ctrl+Z)", timeout: 6 * time.Second,
		onAction: a.confirmUndo,
	})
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
	case repository.UndoRestoreFile, repository.UndoRestoreRef:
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
		detail:       "This removes the journal entry and its Undo action. Saved recovery points remain available in Recovery.",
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

// safetyJournalBody lists what the journal recorded as cards: a dot for what
// the entry means, the action and when it ran, and an Undo where one is safe.
func (a *app) safetyJournalBody() {
	ui.DynamicOn(live(func() string { return a.journalNotice }), func(notice string) {
		if notice != "" {
			ui.Text(notice).Selectable().Style(s.TextColor(s.Palette.Warning))
		}
	})
	ui.DynamicOn(live(func() string {
		return fmt.Sprintf("%t %q %+v", a.safetyJournalEnabled(), a.journalReveal, a.snapshot.Operations)
	}), func(string) {
		reveal := a.journalReveal
		a.journalReveal = ""
		if len(a.snapshot.Operations) == 0 {
			hint := "Discards, resets, rebases, branch deletions, dropped stashes and patch applications appear here. Safe recovery is revalidated before every Undo."
			if !a.safetyJournalEnabled() {
				hint = "Commit, stash, checkout, merge and similar actions are not recorded while the safety journal is off. Staging and discarding selected lines still are."
			}
			emptyJournalState("Nothing recorded yet", hint)
			return
		}
		window := ui.Current()
		for _, record := range a.snapshot.Operations {
			a.safetyJournalRow(record, reveal != "" && record.ID == reveal, window)
		}
		ui.Text(fmt.Sprintf(tr("%d journal entries"), len(a.snapshot.Operations))).
			Style(s.TextColor(s.Palette.TextMuted), smallText(2))
	})
}

func (a *app) safetyJournalRow(record repository.OperationRecord, targeted bool, window *ui.Context) {
	row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(58), s.Align(s.Center), s.Gap(12), s.Padding(9, 12), s.NoShrink(true),
		s.Background(s.Palette.Surface), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	if targeted {
		row.Style(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
	}
	row.Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(journalStatusColor(ui.Untrack(window.Theme), record)))
		ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(record.Summary).Style(s.SingleLine(true)).Tooltip(record.Summary)
			detail := time.Unix(record.CreatedAt, 0).Format("2006-01-02 15:04")
			if scope := a.journalScopeDetail(record); scope != "" {
				detail += " · " + scope
			}
			if heads := operationHeadDetail(record); heads != "" {
				detail += " · " + heads
			}
			ui.Text(detail).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(detail)
			if record.Error != "" {
				ui.Text(record.Error).Style(s.TextColor(s.Palette.Danger), smallText(2), s.SingleLine(true)).Tooltip(record.Error)
			}
		})
		tooltip := tr("A recovery copy is also listed under Recovery & checkpoints.")
		if record.Snapshot == nil {
			tooltip = operationStatusLabel(record)
		} else if record.UndoStartedAt != 0 && record.AfterSnapshot != nil {
			tooltip = tr("Both before and after recovery points remain available for review.")
		}
		ui.Badge(operationStatusLabel(record)).Tooltip(tooltip)
		if record.CanUndo() {
			iconButton(tr("Undo")+" "+record.ID, "Recheck the repository, then undo this exact operation", undoIcon,
				func() bool { return a.actionBusy }, func() { a.confirmUndoOperation(record) })
		}
		iconButton(tr("Delete")+" "+record.ID, "Delete this safety journal entry", trashIcon,
			func() bool { return a.actionBusy || !record.CanDelete() }, func() { a.confirmDeleteOperation(record) })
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
