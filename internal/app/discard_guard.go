package app

import (
	"context"
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// discardGuard looks at the files as a discard is asked about, and returns what
// checks them once it is confirmed. An editor or an agent may write to a file
// while the question is open: the user never saw that text, so nothing is
// discarded and they are told.
func (a *app) discardGuard(files []repository.File) func(context.Context, repository.Session) error {
	type look struct {
		stamps repository.FileStamps
		err    error
	}
	session, ctx := a.session, a.repositoryWork.Context()
	asked := make(chan look, 1)
	go func() {
		defer a.recoverBackground()
		defer close(asked)
		stamps, err := requireChangesSession(session).StampFiles(ctx, files)
		asked <- look{stamps, err}
	}()
	return func(ctx context.Context, session repository.Session) error {
		var before look
		select {
		case before = <-asked:
		case <-ctx.Done():
			return ctx.Err()
		}
		if before.err != nil {
			return before.err
		}
		now, err := requireChangesSession(session).StampFiles(ctx, files)
		if err != nil {
			return err
		}
		return changedSinceAsked(before.stamps.Changed(now))
	}
}

func changedSinceAsked(names []string) error {
	switch {
	case len(names) == 0:
		return nil
	case len(names) == 1:
		return errors.New(trf("Nothing was discarded: %s changed after you were asked. Look at it, then discard again.", names[0]))
	}
	return errors.New(trf("Nothing was discarded: %d files changed after you were asked. Look at them, then discard again.", len(names)) +
		"\n" + strings.Join(names[:min(len(names), 5)], "\n"))
}

// discardCopyDetail is the explanation of a discard of whole files, whose
// content every journal level but Off keeps a copy of: Full in a recovery point
// of the workspace, Essential in the entry of the journal.
func discardCopyDetail(full, essential, off string) string {
	switch repository.CurrentSafetyLevel() {
	case repository.SafetyOff:
		return off
	case repository.SafetyFull:
		return full
	}
	return essential
}

// overwriteFileDetail explains an action that replaces one file.
func overwriteFileDetail() string {
	return discardCopyDetail(
		"The file's current content is overwritten, uncommitted changes included. What is staged does not change. A recovery copy is kept for 7 days in Saved work.",
		"The file's current content is overwritten, uncommitted changes included. What is staged does not change. The Safety Journal keeps a copy for 7 days, and Ctrl+Z brings it back.",
		"The file's current content is overwritten, uncommitted changes included. No copy is kept because the Safety Journal is off, so it cannot be restored.")
}

// forceCheckoutDetail explains what a force checkout does to unfinished work.
func forceCheckoutDetail() string {
	return discardCopyDetail(
		"All uncommitted changes to tracked files are overwritten, and so are untracked files in the way. A recovery copy is kept for 7 days in Saved work.",
		"All uncommitted changes to tracked files are overwritten, and so are untracked files in the way. The Safety Journal keeps a copy for 7 days, and Ctrl+Z goes back and restores them.",
		"All uncommitted changes to tracked files are overwritten, and so are untracked files in the way. No copy is kept because the Safety Journal is off, so they cannot be restored.")
}

// partlyStagedFile says file has staged changes and others on top of them. A
// conflicted file has no staged version to go back to.
func partlyStagedFile(file repository.File) bool {
	return file.Staged && file.Unstaged && !file.HasMergeConflicts
}

// keepsStaged names the files a discard from the unstaged list leaves staged.
func keepsStaged(files []repository.File) string {
	return partlyStaged(files, "Only the unstaged changes of these files are discarded. What is staged stays:")
}

// discardUnstaged discards files chosen in the unstaged list: one staged in
// part goes back to its staged version.
func discardUnstaged(ctx context.Context, session repository.Session, files []repository.File) error {
	changes := requireChangesSession(session)
	for _, file := range files {
		if partlyStagedFile(file) {
			return changes.DiscardUnstaged(ctx, files)
		}
	}
	if len(files) == 1 {
		return changes.Discard(ctx, files[0])
	}
	return changes.DiscardFiles(ctx, files)
}

// syncDiscardedUnstaged is syncDiscardedCodeFiles after discardUnstaged: a file
// staged in part is still there, even one Git has no commit of yet.
func (a *app) syncDiscardedUnstaged(files []repository.File) {
	left := append([]repository.File(nil), files...)
	for i := range left {
		left[i].Tracked = left[i].Tracked || partlyStagedFile(left[i])
	}
	a.syncDiscardedCodeFiles(left)
}

// confirmDiscardChange asks before discarding the file of a row. A row of the
// unstaged list stands for the unstaged changes alone.
func (a *app) confirmDiscardChange(change changeRow) {
	file := change.file
	if a.jjMode() {
		a.offerJJDiscard([]repository.File{file})
		return
	}
	if change.staged || !partlyStagedFile(file) {
		a.confirmDiscardFile(file)
		return
	}
	if a.actionBusy || a.session == nil {
		return
	}
	files := []repository.File{file}
	unchanged := a.discardGuard(files)
	a.askConfirm(confirmRequest{
		title:        "Discard Changes",
		message:      trf("Discard the unstaged changes to %s?", file.Path),
		detail:       a.discardWarning(files, tr(discardCopyDetail(discardFileKept, discardCopied, discardFileLost))) + keepsStaged(files),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.planDiscardNext(file.Path, []repository.File{file})
			a.beginUndoableActionMessage(trf("Discarded changes to %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					if err := unchanged(ctx, session); err != nil {
						return err
					}
					return discardUnstaged(ctx, session, files)
				}, func() { a.syncDiscardedUnstaged(files) })
		},
	})
}

const (
	discardFileKept = "A recovery copy is kept for 7 days in Saved work. The current changes will be removed."
	discardCopied   = "The current changes will be removed. The Safety Journal keeps a copy for 7 days, and Ctrl+Z brings them back."
	discardFileLost = "No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored."
	discardManyKept = "One recovery copy is kept for 7 days in Saved work. The current changes will be removed."
)

// confirmDiscardAllChanges asks before throwing away every change in the
// working tree, staged ones included. While a search or a filter narrows the
// list it takes only the files shown, as Stage all beside it does.
func (a *app) confirmDiscardAllChanges() {
	if a.actionBusy || a.session == nil {
		return
	}
	if a.jjMode() {
		files, narrowed := a.shownSectionFiles(false)
		if !narrowed {
			files = a.snapshot.Files
		}
		a.offerJJDiscard(files)
		return
	}
	if shown, narrowed := a.shownSectionFiles(false); narrowed {
		a.confirmDiscardShown(shown)
		return
	}
	if len(a.snapshot.Files) == 0 {
		return
	}
	files := append([]repository.File(nil), a.snapshot.Files...)
	detail := a.discardWarning(files, tr(discardCopyDetail(
		"Staged and unstaged changes are removed. One recovery copy is kept for 7 days in Saved work.",
		"Staged and unstaged changes are removed. The Safety Journal keeps a copy for 7 days, and Ctrl+Z brings them back.",
		"Staged and unstaged changes are removed. No recovery copy is kept because the Safety Journal is off.")))
	unchanged := a.discardGuard(files)
	a.askConfirm(confirmRequest{
		title:        "Discard All Changes",
		message:      trf("Discard all %d changes?", len(files)),
		detail:       detail,
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginUndoableActionMessage(tr("Discarded all changes"), "",
				func(ctx context.Context, session repository.Session) error {
					if err := unchanged(ctx, session); err != nil {
						return err
					}
					return requireChangesSession(session).DiscardFiles(ctx, files)
				}, func() { a.syncDiscardedCodeFiles(files) })
		},
	})
}

// confirmDiscardShown asks before discarding the unstaged changes of the files
// a search or a filter shows.
func (a *app) confirmDiscardShown(files []repository.File) {
	if len(files) == 0 {
		return
	}
	detail := a.discardWarning(files, tr(discardCopyDetail(discardManyKept, discardCopied, discardFileLost)))
	if others := len(a.snapshot.Files) - len(files); others > 0 {
		detail += "\n" + trf("Files the list does not show stay as they are: %d", others)
	}
	unchanged := a.discardGuard(files)
	a.askConfirm(confirmRequest{
		title:        "Discard matching changes",
		message:      trf("Discard the changes to the files this filter shows (%d)?", len(files)),
		detail:       detail + keepsStaged(files),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginUndoableActionMessage(trf("Discarded changes to %d files", len(files)), "",
				func(ctx context.Context, session repository.Session) error {
					if err := unchanged(ctx, session); err != nil {
						return err
					}
					return discardUnstaged(ctx, session, files)
				}, func() { a.syncDiscardedUnstaged(files) })
		},
	})
}
