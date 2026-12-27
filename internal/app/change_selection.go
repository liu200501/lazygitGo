package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Changes page can check several files and act on them together. The
// staged and the changes sections are checked apart, a file staged in part
// being in both. Checking is only a set of paths: nothing is read from Git and
// no row is rebuilt for it, and the files are looked up in the snapshot when
// an action runs, so a path that has since left the section is simply skipped.
type changeBatch struct {
	mode  bool
	paths map[string]bool
}

// changeBatchOf is the batch of the staged section, or of the changes one.
func (a *app) changeBatchOf(staged bool) *changeBatch {
	if staged {
		return &a.stagedBatch
	}
	return &a.changesBatch
}

// cancelChangeSelection leaves a section's mode and forgets its checked files.
func (a *app) cancelChangeSelection(staged bool) {
	*a.changeBatchOf(staged) = changeBatch{}
}

// selectedChangeFiles are the checked files a section lists, so that one a
// search or a filter hides is never acted on.
func (a *app) selectedChangeFiles(staged bool) []repository.File {
	batch := a.changeBatchOf(staged)
	if !batch.mode || len(batch.paths) == 0 {
		return nil
	}
	var files []repository.File
	for _, file := range a.sectionFiles(staged) {
		if batch.paths[file.Path] {
			files = append(files, file)
		}
	}
	return files
}

// changeCheckable reports whether a row can be checked. A conflicted file is
// resolved on its own, and a resolved placeholder has nothing to act on.
func changeCheckable(change changeRow) bool {
	return change.isFile() && !change.merge && !change.file.Resolved && !change.file.HasMergeConflicts
}

// changeSelectionCheckbox is the check at the start of a file row while its
// section's mode is on.
func (a *app) changeSelectionCheckbox(change changeRow) {
	if !changeCheckable(change) {
		return
	}
	staged, path := change.staged, change.file.Path
	ui.Show(live(func() bool { return a.changeBatchOf(staged).mode }), func() {
		checked := bindFunc(func() bool { return a.changeBatchOf(staged).paths[path] }, func(value bool) {
			if a.changeBatchOf(staged).paths[path] != value {
				a.toggleChangeForBatch(staged, path)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select file for batch actions")).
			Disabled(live(func() bool { return a.actionBusy }))
	})
}

// checkableChangePaths are the paths of the section's files that can be
// checked.
func (a *app) checkableChangePaths(staged bool) []string {
	var paths []string
	for _, file := range a.sectionFiles(staged) {
		if !file.Resolved && !file.HasMergeConflicts {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

// selectAllChanges checks every checkable file of a section, or none.
func (a *app) selectAllChanges(staged, all bool) {
	batch := a.changeBatchOf(staged)
	batch.paths = map[string]bool{}
	if !all {
		return
	}
	for _, path := range a.checkableChangePaths(staged) {
		batch.paths[path] = true
	}
}

// toggleChangeForBatch checks or unchecks one file of a section's batch.
func (a *app) toggleChangeForBatch(staged bool, path string) {
	batch := a.changeBatchOf(staged)
	if batch.paths == nil {
		batch.paths = map[string]bool{}
	}
	batch.paths[path] = !batch.paths[path]
}

// changeSelectionControls are a section header's button that turns its mode on
// and, while it is on, the count and the menu of actions before it.
func (a *app) changeSelectionControls(staged, roomy bool) {
	on := live(func() bool { return a.changeBatchOf(staged).mode })
	label := "Select multiple files"
	if staged {
		label = "Select multiple staged files"
	}
	ui.Show(on, func() {
		count := func() int { return len(a.selectedChangeFiles(staged)) }
		allChecked := bindFunc(func() bool {
			total := len(a.checkableChangePaths(staged))
			return total > 0 && count() == total
		}, func(value bool) { a.selectAllChanges(staged, value) })
		recordedInput(ui.Checkbox(allChecked, "")).Label(tr("Select or clear all files")).
			Tooltip(tr("Select or clear all files")).Disabled(live(func() bool { return a.actionBusy }))
		counted := live(func() string { return trf("%d selected", count()) })
		if roomy {
			ui.Text(counted).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		}
		batch := compactTextButton(navButton(tr("Batch actions")))
		if !roomy {
			batch.Tooltip(counted)
		}
		batch.Disabled(live(func() bool { return a.actionBusy || count() == 0 })).
			PopoverMenuButton(safeEvent(func(m *ui.Menu) { a.changeBatchMenu(m, staged) }))
		keepStopArrows(batch)
	})
	// The close button comes last, as in every other selection bar.
	navButton("").Label(tr(label)).Tooltip(tr("Show or hide file selection checkboxes")).Checked(on).
		// With nothing to check there is no mode to turn on; one already on
		// can still be closed.
		Disabled(live(func() bool {
			return a.actionBusy || (!a.changeBatchOf(staged).mode && len(a.checkableChangePaths(staged)) == 0)
		})).Style(iconButtonSize(), iconFrame(), classicBevel(true),
		s.Checked(s.Background(s.Palette.Accent.Alpha(0.14))), s.Hover(s.Background(s.Palette.SurfaceHover))).
		OnClick(handler(func() {
			if a.changeBatchOf(staged).mode {
				a.cancelChangeSelection(staged)
			} else {
				a.changeBatchOf(staged).mode = true
			}
		})).Children(func() {
		ui.Icon(func() *ui.SVG {
			if on() {
				return closeIcon
			}
			return selectCommitsIcon
		}).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
	})
}

func (a *app) changeBatchMenu(m *ui.Menu, staged bool) {
	selected := a.selectedChangeFiles(staged)
	if len(selected) == 0 {
		return
	}
	if staged {
		m.Item(tr("Unstage")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.beginBatchStage(selected, false)
		}))
		m.Item(tr("Stash")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmBatchStash(true, selected)
		}))
		m.Item(tr("Stash, keep staged")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmBatchStashKeepingStaged(true, selected)
		}))
		return
	}
	ignorable := false
	for _, file := range selected {
		ignorable = ignorable || (!file.Tracked && !file.Staged)
	}
	m.Item(tr("Stage")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.beginBatchStage(selected, true)
	}))
	m.Separator()
	m.Item(tr("Stash")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchStash(false, selected)
	}))
	m.Item(tr("Stash, keep changes")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchStashKeepingChanges(selected)
	}))
	m.Item(tr("Discard")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmBatchDiscard(selected)
	}))
	m.Separator()
	m.Item(tr("Add to .gitignore")).Disabled(a.actionBusy || !ignorable).OnClick(handler(func() {
		a.beginBatchIgnore(selected, false)
	}))
	m.Item(tr("Add to .git/info/exclude")).Disabled(a.actionBusy || !ignorable).OnClick(handler(func() {
		a.beginBatchIgnore(selected, true)
	}))
}

// partlyStaged names the files with changes both staged and not. Stashing or
// discarding such a file takes both, whichever section it was checked in.
func partlyStaged(files []repository.File, warning string) string {
	var names []string
	for _, file := range files {
		if file.Staged && file.Unstaged {
			names = append(names, file.Path)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "\n\n" + tr(warning) + "\n" + branchNameList(names)
}

func (a *app) beginBatchStage(files []repository.File, stage bool) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	if stage {
		a.beforeStaging(files, func() { a.stageBatch(files, true) })
		return
	}
	a.stageBatch(files, false)
}

func (a *app) stageBatch(files []repository.File, stage bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	// A stage is only confirmed once the new status shows it happened.
	message := tr("Unstaged the selected files")
	if stage {
		message = ""
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, s repository.Session) error {
		if stage {
			return requireChangesSession(s).StageFiles(ctx, files)
		}
		return requireChangesSession(s).UnstageFiles(ctx, files)
	}, func() {
		a.cancelChangeSelection(!stage)
		if stage {
			a.notifyStaged(files, func() { a.notifyUndoable(tr("Staged the selected files")) })
		}
	})
}

func (a *app) confirmBatchStash(staged bool, files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	message := a.defaultStashMessage()
	detail := tr("Only the selected files are saved and removed. Other changed files stay exactly as they are.") +
		partlyStaged(files, "These files have both staged and unstaged changes, and both are stashed:")
	a.confirmAttention("Stash", message, detail, func() {
		a.beginRepositoryActionMessage(trf("Stashed %d files", len(files)), "", func(ctx context.Context, s repository.Session) error {
			return requireStashSession(s).StashSelectedFiles(ctx, message, files, true)
		}, func() { a.cancelChangeSelection(staged) })
	})
}

// confirmBatchStashKeepingStaged stashes the selected files but leaves what is
// staged in them staged, to be committed or tested as it is. From the staged
// section that is a copy of the staged work; from the unstaged one, only the
// unstaged edits leave.
func (a *app) confirmBatchStashKeepingStaged(staged bool, files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	message := a.defaultStashMessage()
	detail := tr("The selected files are saved to a stash, and their staged changes also stay staged in the working tree. Unstaged edits in these files are saved too, and removed from the tree.")
	a.confirmAttention("Stash", message, detail, func() {
		a.beginRepositoryActionMessage(trf("Stashed %d files, keeping them staged", len(files)), "", func(ctx context.Context, s repository.Session) error {
			return requireStashSession(s).StashFilesKeepingIndex(ctx, message, files)
		}, func() { a.cancelChangeSelection(staged) })
	})
}

// confirmBatchStashKeepingChanges saves a copy of the selected unstaged files
// to a stash and leaves them as they are: the stash is taken and then applied
// straight back, so the files keep their edits and their staged state. The
// entry is written directly, because git stash and apply each re-read every
// modified file of the tree.
func (a *app) confirmBatchStashKeepingChanges(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	message := a.defaultStashMessage()
	detail := tr("A copy of the selected files' changes is saved to a stash. The files themselves are left as they are.")
	a.confirmAttention("Stash", message, detail, func() {
		a.beginRepositoryActionMessage(trf("Saved a copy of %d files in a stash", len(files)), "", func(ctx context.Context, s repository.Session) error {
			return requireStashSession(s).SaveFilesToStash(ctx, message, files)
		}, func() { a.cancelChangeSelection(false) })
	})
}

func (a *app) confirmBatchDiscard(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	unchanged := a.discardGuard(files)
	a.askConfirm(confirmRequest{
		title:        "Discard Changes",
		message:      trf("Discard all changes to %d selected files?", len(files)),
		detail:       a.discardWarning(files, tr(discardCopyDetail(discardManyKept, discardCopied, discardFileLost))) + keepsStaged(files),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded changes to %d files", len(files)), "", func(ctx context.Context, s repository.Session) error {
				if err := unchanged(ctx, s); err != nil {
					return err
				}
				return discardUnstaged(ctx, s, files)
			}, func() {
				a.syncDiscardedUnstaged(files)
				a.cancelChangeSelection(false)
			})
		},
	})
}

func (a *app) beginBatchIgnore(files []repository.File, local bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	var targets []repository.File
	for _, file := range files {
		if !file.Tracked && !file.Staged {
			targets = append(targets, file)
		}
	}
	if len(targets) == 0 {
		return
	}
	message := trf("Added %d files to .gitignore", len(targets))
	if local {
		message = trf("Added %d files to .git/info/exclude", len(targets))
	}
	a.beginRepositoryActionMessage(message, "", func(ctx context.Context, s repository.Session) error {
		changes := requireChangesSession(s)
		var failed []string
		for _, file := range targets {
			var err error
			if local {
				err = changes.ExcludeFile(ctx, file)
			} else {
				err = changes.IgnoreFile(ctx, file)
			}
			if err != nil {
				failed = append(failed, file.Path+": "+err.Error())
			}
		}
		if len(failed) > 0 {
			return &batchIgnoreError{lines: failed}
		}
		return nil
	}, func() { a.cancelChangeSelection(false) })
}

type batchIgnoreError struct{ lines []string }

func (e *batchIgnoreError) Error() string { return strings.Join(e.lines, "; ") }
