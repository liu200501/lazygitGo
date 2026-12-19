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
		counted := live(func() string { return trf("%d selected", count()) })
		if roomy {
			ui.Text(counted).Style(s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
		}
		batch := compactTextButton(navButton(tr("Batch actions")))
		if !roomy {
			batch.Tooltip(counted)
		}
		batch.Disabled(live(func() bool { return a.actionBusy || count() == 0 })).
			PopoverMenuButton(func(m *ui.Menu) { a.changeBatchMenu(m, staged) })
		keepStopArrows(batch)
	})
	// The close button comes last, as in every other selection bar.
	navButton("").Label(tr(label)).Tooltip(tr("Show or hide file selection checkboxes")).Checked(on).
		Disabled(live(func() bool { return a.actionBusy })).Style(s.Padding(3, 5),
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
		}).Style(s.FontSize(13))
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

func (a *app) confirmBatchDiscard(files []repository.File) {
	if a.actionBusy || a.session == nil || len(files) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:   "Discard Changes",
		message: trf("Discard all changes to %d selected files?", len(files)),
		detail: tr(a.discardWarning(files, discardDetail("One recovery copy is kept for 7 days in Saved work. The current changes will be removed.", "No recovery copy is kept because the Safety Journal is off. The current changes will be removed and cannot be restored."))) +
			partlyStaged(files, "These files have both staged and unstaged changes, and both are discarded:"),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded changes to %d files", len(files)), "", func(ctx context.Context, s repository.Session) error {
				return requireChangesSession(s).DiscardFiles(ctx, files)
			}, func() {
				a.syncDiscardedCodeFiles(files)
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
