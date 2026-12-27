package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginStashChanges() {
	message := strings.TrimSpace(a.stashMessage)
	if message == "" {
		message = a.defaultStashMessage()
	}
	includeUntracked := a.stashIncludeUntracked
	selection := append([]repository.File(nil), a.stashSelection...)
	patchText := a.stashPatch
	removalPatch := a.stashRemovalPatch
	detail := "This saves changes in a stash and removes them from the working tree or index."
	success := "Stashed changes"
	if patchText != "" {
		detail = "Only the selected lines are saved and removed. The rest of this file and the index stay unchanged."
		success = "Stashed selected lines"
	} else if len(selection) > 0 {
		detail = "Only the selected file is saved and removed. Other changed files stay exactly as they are."
		success = "Stashed selected file"
	}
	a.confirmAttention("Stash", message, detail, func() {
		a.beginRepositoryActionMessage(tr(success), "",
			func(ctx context.Context, session repository.Session) error {
				switch {
				case patchText != "":
					return requireStashSession(session).StashPatch(ctx, message, selection[0].Path, patchText, removalPatch)
				case len(selection) > 0:
					return requireStashSession(session).StashSelectedFiles(ctx, message, selection, includeUntracked)
				default:
					return requireStashSession(session).StashChanges(ctx, message, includeUntracked)
				}
			}, nil)
		// The work runs in the background and the Working card reports it, so
		// the form closes now rather than sitting disabled until it finishes.
		// The action holds its own copy of everything it needs. If it could
		// not start, the form stays open with what the user typed.
		if a.actionBusy {
			a.stashMessage = ""
			a.stashIncludeUntracked = false
			a.stashSelection = nil
			a.stashPatch = ""
			a.stashRemovalPatch = ""
			a.showStashForm = false
		}
	})
}

// stashStagedChanges saves only the index away. The unstaged work stays in
// the tree, so the staged files leave the panel and the rest remains to be
// reviewed. The stash is named like an unnamed one from the form: the branch
// and the moment it was taken.
func (a *app) stashStagedChanges() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "This saves changes in a stash and removes them from the working tree or index.", func() {
		a.beginRepositoryActionMessage(tr("Stashed staged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashStagedChanges(ctx, message)
			}, nil)
	})
}

// stashUnstagedChanges saves only the unstaged work. It needs both kinds of
// change: with nothing staged every change is unstaged, which is a plain stash.
func (a *app) stashUnstagedChanges() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) || !hasUnstagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "Only the unstaged changes are saved and removed. The staged changes stay in the index.", func() {
		a.beginRepositoryActionMessage(tr("Stashed unstaged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashUnstagedChanges(ctx, message)
			}, nil)
	})
}

// stashKeepingStaged saves the tracked changes and leaves the staged ones in
// the tree and the index, to be tested or committed on their own.
func (a *app) stashKeepingStaged() {
	if a.actionBusy || !hasStagedFiles(a.snapshot.Files) {
		return
	}
	message := a.defaultStashMessage()
	a.confirmAttention("Stash", message, "The changes are saved to a stash, but the staged changes also stay in the index and the working tree.", func() {
		a.beginRepositoryActionMessage(tr("Stashed, keeping staged changes"), "",
			func(ctx context.Context, session repository.Session) error {
				return requireStashSession(session).StashKeepingIndex(ctx, message)
			}, nil)
	})
}

// defaultStashMessage names a stash the user left unnamed: the branch it was
// taken on and the moment, so the Saved work list tells one from another.
func (a *app) defaultStashMessage() string {
	branch := a.snapshot.Branch
	if branch == "" {
		branch = "HEAD"
	}
	return "WIP on " + branch + " at " + time.Now().Format("2006-01-02 15:04:05")
}

// openStashForm opens the modal that saves the working tree away. With
// nothing changed there is nothing to save, so it says so instead.
func (a *app) openStashForm() {
	if a.actionBusy {
		return
	}
	if len(a.snapshot.Files) == 0 {
		a.notify("", "Nothing to stash", "The working tree has no changes to save.")
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = false
	a.stashSelection = nil
	a.stashPatch = ""
	a.stashRemovalPatch = ""
	a.showStashForm = true
}

func (a *app) openSelectedFileStash(file repository.File) {
	if a.actionBusy || a.session == nil || file.HasMergeConflicts {
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = !file.Tracked
	a.stashSelection = []repository.File{file}
	a.stashPatch = ""
	a.stashRemovalPatch = ""
	a.showStashForm = true
}

func (a *app) openSelectedLinesStash(file repository.File, patchText, removalPatch string) {
	if a.actionBusy || a.session == nil || file.HasMergeConflicts || patchText == "" || removalPatch == "" {
		return
	}
	a.stashMessage = ""
	a.stashIncludeUntracked = false
	a.stashSelection = []repository.File{file}
	a.stashPatch = patchText
	a.stashRemovalPatch = removalPatch
	a.showStashForm = true
}

// stashFormDescription keeps scope explicit before the confirmation dialog.
func (a *app) stashFormDescription() string {
	if a.stashPatch != "" {
		return "Save only the selected lines to restore them later."
	}
	if len(a.stashSelection) > 0 {
		return "Save only the selected file to restore it later."
	}
	return "Save the working tree away to restore it later."
}

// stashFormModal names the stash the working tree is saved as. The form is
// the confirmation: its button saves the changes, and Escape or a press
// outside closes it.
func (a *app) stashFormModal() {
	closeForm := func() { a.showStashForm = false }
	a.actionDialog(func() bool { return a.showStashForm && a.confirm == nil }, 480, "Stash Changes", closeForm,
		func(_, _ ui.Element) {
			a.dialogHeader(stashIcon, tr("Stash Changes"), func() string { return tr(a.stashFormDescription()) },
				"Close stash form", closeForm)
			input := textInput(bind(&a.stashMessage)).Placeholder(tr("Optional — a timestamped message is used"))
			input.OnSubmit(handler(a.beginStashChanges))
			recordedField(input.Element).Label(tr("Stash message")).AutoFocus()
			ui.Show(live(func() bool { return a.stashPatch == "" }), func() {
				recordedInput(ui.Checkbox(bind(&a.stashIncludeUntracked), tr("Include untracked")))
			})
			mutedNote(tr("Leave the message empty for a timestamped name."))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				busy := liveBool(func() bool { return a.actionBusy })
				dialogSecondaryButton(tr("Cancel")).Disabled(busy).OnClick(handler(closeForm))
				navPrimaryButton(tr("Stash")).Label(tr("Stash changes")).Disabled(busy).OnClick(handler(a.beginStashChanges))
			})
		})
}

// stashRenameModal asks for the new name of the chosen saved work, as the
// stash form does for a new one.
func (a *app) stashRenameModal() {
	closeForm := func() { a.showStashRenameForm = false }
	a.actionDialog(func() bool { return a.showStashRenameForm && a.confirm == nil }, 480, "Rename stash", closeForm,
		func(_, _ ui.Element) {
			a.dialogHeader(editIcon, tr("Rename stash"), func() string { return "" }, "Close rename form", closeForm)
			ready := func() bool { return !a.actionBusy && strings.TrimSpace(a.stashRename) != "" }
			submit := handler(func() {
				if ready() {
					a.beginRenameStash()
				}
			})
			input := textInput(bind(&a.stashRename))
			input.OnSubmit(safeEvent0(submit))
			recordedField(input.Element).Label(tr("New stash name")).AutoFocus()
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(func() bool { return a.actionBusy })).
					OnClick(handler(closeForm))
				navPrimaryButton(tr("Rename")).Disabled(liveBool(func() bool { return !ready() })).OnClick(safeEvent0(submit))
			})
		})
}

type stashLocator interface {
	LocateStash(context.Context, string) (int, error)
}

// stashIndexNow is the number stash has at this moment. Every read and write
// of a chosen stash goes through it: a stash made or dropped since the list
// was read shifts the numbers. It runs off the UI goroutine.
func stashIndexNow(ctx context.Context, session any, stash repository.Stash) (int, error) {
	locator, ok := session.(stashLocator)
	if !ok || stash.Hash == "" {
		return stash.Index, nil
	}
	return locator.LocateStash(ctx, stash.Hash)
}

// openStashRename remembers which stash the form is for, so the name goes to
// it even if the list changes while the form is open.
func (a *app) openStashRename(stash repository.Stash) {
	a.stashRenameTarget = stash
	a.stashRename = stash.Name
	a.showStashRenameForm = true
}

func (a *app) beginRenameStash() {
	target := a.stashRenameTarget
	name := strings.TrimSpace(a.stashRename)
	a.beginRepositoryActionMessage(trf("Renamed stash to %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			index, err := stashIndexNow(ctx, session, target)
			if err != nil {
				return err
			}
			return requireStashSession(session).RenameStash(ctx, index, name)
		}, func() {
			a.stashRename = ""
			a.showStashRenameForm = false
			// A rename keeps the stash's commit, so the details read that
			// follows an action can come back with the old name: read the
			// list again once it has finished.
			a.requestQuietRefresh()
		})
}

// stashKey names the stash a detail read is for. Stashes are numbered from
// the newest, so the number moves when another one is dropped or added; the
// commit hash stays with the saved work.
func stashKey(stash repository.Stash) string {
	if stash.Hash != "" {
		return stash.Hash
	}
	return fmt.Sprintf("index:%d", stash.Index)
}

// resetStashDetails drops what the saved-work pane read, so the next frame
// reads the chosen stash again after an action changed it.
func (a *app) resetStashDetails() {
	a.stashFiles = nil
	a.stashFilesHash = ""
	a.stashFilesLoading = false
	a.stashFilesError = ""
	a.selectedStashFileRow = -1
	a.selectedStashFile = -1
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""
}

func (a *app) selectStashFileRow(row int) {
	chooseFileTreeRow(a.stashFileRows, row, &a.selectedStashFileRow, &a.selectedStashFile)
	if a.selectedStashFile >= 0 {
		return
	}
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""
}

// requestStashDetails lists the files a stash saved, unless the pane already
// holds them. It is asked for while the pane draws, so a read an action
// dropped, or a newer stash replaced, starts again on the next frame.
func (a *app) requestStashDetails(stash repository.Stash) {
	key := stashKey(stash)
	if a.session == nil || a.stashFilesHash == key {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.stashFilesHash = key
	a.stashFilesLoading = true
	a.stashFilesError = ""
	a.stashFiles = nil
	a.selectedStashFileRow = -1
	a.selectedStashFile = -1
	a.stashDiffHash = ""
	a.stashDiffPath = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false
	a.stashDiffError = ""

	go func() {
		defer a.recoverBackground()
		var files []repository.CommitFile
		index, err := stashIndexNow(ctx, session, stash)
		if err == nil {
			files, err = requireStashSession(session).StashFiles(ctx, index)
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so the
				// next frame reads the stash again.
				if a.stashFilesHash != key {
					return false
				}
				a.stashFilesHash = ""
				a.stashFilesLoading = false
				return a.workspaceTab == sectionStash
			}
			if a.stashFilesHash != key {
				return false
			}
			a.stashFilesLoading = false
			if err != nil {
				a.stashFilesError = safeError(err)
				return a.workspaceTab == sectionStash
			}
			a.stashFiles = files
			if len(files) == 0 {
				a.selectedStashFileRow = -1
				a.selectedStashFile = -1
				return a.workspaceTab == sectionStash
			}
			a.selectedStashFile = 0
			return a.workspaceTab == sectionStash
		})
	}()
}

// requestStashFileDiff reads the diff of the file chosen in a stash, unless
// it is already the one the pane shows.
func (a *app) requestStashFileDiff(stash repository.Stash, file repository.CommitFile) {
	key := stashKey(stash)
	if a.session == nil || (a.stashDiffHash == key && a.stashDiffPath == file.Path &&
		a.stashDiffOptions == a.diffOptions) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.repositoryWork.Context()
	a.stashDiffHash = key
	a.stashDiffPath = file.Path
	a.stashDiffOptions = a.diffOptions
	a.stashDiffLoading = true
	a.stashDiffError = ""
	a.stashDiffPatch = ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	go func() {
		defer a.recoverBackground()
		index, locateErr := stashIndexNow(ctx, session, stash)
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			if locateErr != nil {
				return repository.Diff{}, locateErr
			}
			return requireStashSession(session).StashFileDiff(ctx, index, file, options)
		})
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaStash, StashIndex: index, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				if a.stashDiffHash != key || a.stashDiffPath != file.Path ||
					a.stashDiffOptions != options {
					return false
				}
				a.stashDiffHash = ""
				a.stashDiffPath = ""
				a.stashDiffPatch = ""
				a.stashDiffLoading = false
				return a.workspaceTab == sectionStash
			}
			if a.stashDiffHash != key || a.stashDiffPath != file.Path ||
				a.stashDiffOptions != options {
				return false
			}
			a.stashDiffLoading = false
			if err != nil {
				a.stashDiffError = safeError(err)
				return a.workspaceTab == sectionStash
			}
			a.showWholeFileResult(state, used, tooLarge)
			a.stashDiffPatch = diff.Patch
			a.stashDiffState = state
			a.stashDiffMedia = media
			return a.workspaceTab == sectionStash
		})
	}()
}

func (a *app) confirmStashMutation(pop bool) {
	if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
		return
	}
	a.confirmStashMutationFor(a.snapshot.Stashes[a.selectedStash], pop)
}

const (
	stashDropRecoverable = "The saved changes will be removed. A recovery copy is kept for 7 days in Saved work."
	stashDropFinal       = "The saved changes will be removed. This operation cannot be undone from the app."
)

// confirmStashMutationFor previews a pop or drop of stash before running it.
func (a *app) confirmStashMutationFor(stash repository.Stash, pop bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	title := "Drop Stash"
	message := trf("Drop %s?", stash.Name)
	detail := discardDetail(stashDropRecoverable, stashDropFinal)
	button := "Drop"
	if pop {
		title = "Pop Stash"
		message = trf("Apply and remove %s?", stash.Name)
		detail = "The changes will be applied to the working tree and removed from the stash list."
		button = "Pop"
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: button,
		destructive:  !pop,
		run: func() {
			message := trf("Dropped %s", stash.Name)
			if pop {
				message = trf("Popped %s", stash.Name)
			}
			a.beginRepositoryActionMessage(message, "",
				func(ctx context.Context, session repository.Session) error {
					index, err := stashIndexNow(ctx, session, stash)
					if err != nil {
						return err
					}
					if pop {
						return requireStashSession(session).ApplyStash(ctx, index, true)
					}
					return requireStashSession(session).DropStash(ctx, index)
				}, nil)
		},
	})
}

func (a *app) applyStash(stash repository.Stash) {
	a.confirmAttention("Apply", stash.Name, "This applies saved changes to the working tree and may cause conflicts. Applying one stash file can replace its current working-tree contents.", func() {
		a.beginRepositoryActionMessage(trf("Applied %s", stash.Name), "",
			func(ctx context.Context, session repository.Session) error {
				index, err := stashIndexNow(ctx, session, stash)
				if err != nil {
					return err
				}
				return requireStashSession(session).ApplyStash(ctx, index, false)
			}, nil)
	})
}

// applyStashFile writes one saved file's version into the working tree,
// leaving the saved work itself in the stash.
func (a *app) applyStashFile(stash repository.Stash, file repository.CommitFile) {
	a.confirmAttention("Apply", file.Path+"\n"+stash.Name, "This applies saved changes to the working tree and may cause conflicts. Applying one stash file can replace its current working-tree contents.", func() {
		a.beginRepositoryActionMessage(trf("Applied %s", file.Path), file.Path,
			func(ctx context.Context, session repository.Session) error {
				index, err := stashIndexNow(ctx, session, stash)
				if err != nil {
					return err
				}
				return requireStashSession(session).ApplyStashFile(ctx, index, file)
			}, nil)
	})
}

// confirmDiscardStashFile asks before rewriting the saved work without one
// file's change: what the stash held is gone for good once dropped.
func (a *app) confirmDiscardStashFile(stash repository.Stash, file repository.CommitFile) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:   "Discard Saved File",
		message: trf("Discard %s from %s?", file.Path, stash.Name),
		detail: discardDetail("The file's change will be removed from the saved work. A recovery copy is kept for 7 days in Saved work.",
			"The file's change will be removed from the saved work. This operation cannot be undone."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Discarded %s from %s", file.Path, stash.Name), "",
				func(ctx context.Context, session repository.Session) error {
					index, err := stashIndexNow(ctx, session, stash)
					if err != nil {
						return err
					}
					return requireStashSession(session).DiscardStashFile(ctx, index, file, stash.Name)
				}, nil)
		},
	})
}

// chosenStashFile is the saved file the file list has the keyboard on. The
// keys of the other historical file lists are not for saved work.
func (a *app) chosenStashFile() (repository.Stash, repository.CommitFile, bool) {
	if a.focusedKeyboardPane() != "stash-files" ||
		a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) ||
		a.selectedStashFile < 0 || a.selectedStashFile >= len(a.stashFiles) {
		return repository.Stash{}, repository.CommitFile{}, false
	}
	return a.snapshot.Stashes[a.selectedStash], a.stashFiles[a.selectedStashFile], true
}

// stashFileMenu is the right-click menu of one saved file: the row's own
// apply and drop in front of the actions any changed file carries. Applying
// runs at once; discarding rewrites the saved work without the file, so it
// joins every discard path in asking first.
func (a *app) stashFileMenu(m *ui.Menu, stash repository.Stash, file repository.CommitFile, services uiServices) {
	m.Item(tr("Apply this file")).Shortcut(a.menuKey("Historical files", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.applyStashFile(stash, file)
	}))
	m.Item(tr("Discard this file")).Shortcut(a.menuKey("Historical files", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.confirmDiscardStashFile(stash, file)
	}))
	m.Item(tr("Download this file's diff")).OnClick(handler(func() { a.saveStashFileDiff(stash, file) }))
	m.Separator()
	a.commitFileMenu(m, nil, file, services)
}

func (a *app) visibleStashes() []int {
	rows := filteredSourceRows(len(a.snapshot.Stashes), a.stashFilter, func(source int) string {
		stash := a.snapshot.Stashes[source]
		return strings.Join([]string{stash.Name, stash.Hash, stash.Recency,
			fmt.Sprintf("stash@{%d}", stash.Index)}, "\x00")
	})
	if !a.stashFilterState.applied.active() {
		return rows
	}
	return slicesKeep(rows, func(source int) bool {
		return stashPasses(a.snapshot.Stashes[source], a.stashFilterState.applied)
	})
}

func (a *app) stashAt(row int) (repository.Stash, bool) {
	return sourceRow(a.visibleStashes(), a.snapshot.Stashes, row)
}

func (a *app) selectStashRow(row int) {
	selectFilteredRow(a.visibleStashes(), row, &a.selectedStashRow, &a.selectedStash)
	a.resetStashDetails()
	a.showStashRenameForm = false
}

func (a *app) syncStashRow() {
	syncFilteredRow(a.visibleStashes(), &a.selectedStashRow, &a.selectedStash)
}

// stashRowMenu is the right-click menu for a saved-work row.
func (a *app) stashRowMenu(m *ui.Menu, at int) {
	stash, ok := a.stashAt(at)
	if !ok {
		return
	}
	m.Item(tr("Apply to working tree")).Shortcut(a.menuKey("Stash", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectStashRow(at)
		a.applyStash(stash)
	}))
	m.Item(tr("Pop (apply and drop)")).Shortcut(a.menuKey("Stash", 0, ui.KeyG)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectStashRow(at)
		a.confirmStashMutationFor(stash, true)
	}))
	m.Item(tr("Download patch")).Disabled(a.session == nil).OnClick(handler(func() {
		a.downloadStashPatch(stash)
	}))
	m.Item(tr("Toggle batch selection")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.toggleStashForBatch(stash.Hash)
	}))
	if a.stashSelectionMode && a.stashChecked[stash.Hash] {
		a.stashBatchMenu(m, currentServices())
	}
	m.Separator()
	m.Item(tr("Rename")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectStashRow(at)
		a.openStashRename(stash)
	}))
	m.Item(tr("Drop")).Shortcut(a.menuKey("Stash", 0, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectStashRow(at)
		a.confirmStashMutationFor(stash, false)
	}))
}

func (a *app) stashView() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if a.pendingStashSelect != "" && a.selectStashNamed(a.pendingStashSelect) {
			a.pendingStashSelect = ""
			redraw()
		}
	})
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.collapsibleContentPaneSplit(a.sideListWidth(), &a.workspacePaneCollapsed[sectionStash],
			"Expand list pane", a.stashListPane, a.stashDetailPane)
	})
}

func (a *app) stashListPane() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).
		Role(ui.RoleRegion).Label(tr("Saved work")).Children(func() {
		paneHeader(stashIcon, "Saved work", []headerAction{
			refreshAction(a.repositoryRefresh("Refresh stashes", "Read the stashes again (F5)"), 1),
			{
				rank: 3,
				button: func() {
					rowIconButton("Open Safety Journal", "Open Safety Journal", softResetIcon, a.openActivityRecovery).Style(iconButtonSize(), iconFrame(), classicBevel(true))
				},
				menu: menuAction("Open Safety Journal", nil, a.openActivityRecovery),
				icon: softResetIcon,
			},
			{
				rank: 2,
				button: func() {
					rowIconButton("Stash changes", "Save the working tree away", stashIcon, a.openStashForm).Style(iconButtonSize(), iconFrame(), classicBevel(true))
				},
				menu: menuAction("Stash changes", nil, a.openStashForm),
				icon: stashIcon,
			},
			selectionAction("Select multiple stashes", 4, func() bool { return a.stashSelectionMode },
				func() bool { return a.actionBusy }, a.stashSelectionModeButton, a.toggleStashSelectionMode),
			a.listFilterAction(&a.stashFilterState, a.stashFilterSpec()),
		}, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionStash], "Collapse list pane") })
		a.listFilterChip(&a.stashFilterState, a.stashFilterSpec())
		a.stashSelectionBar()
		ui.Show(live(func() bool { return len(a.snapshot.Stashes) == 0 }), func() {
			a.emptyList(sectionStash, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("No stashes")).Style(s.TextColor(s.Palette.TextMuted))
				})
			})
		}, func() {
			listSearchField(&a.sectionSearch[sectionStash], &a.stashFilter,
				"Search saved work", "Filter by message, hash, or stash name",
				func() (int, int) { return len(a.visibleStashes()), len(a.snapshot.Stashes) },
				func() { a.selectStashRow(0) })
			ui.Watch(uiRevision().Get, func(_, _ int) {
				row, source := a.selectedStashRow, a.selectedStash
				normalizeFilteredRow(a.visibleStashes(), &a.selectedStashRow, &a.selectedStash)
				if row != a.selectedStashRow || source != a.selectedStash {
					redraw()
				}
			})
			ui.Show(live(func() bool { return len(a.visibleStashes()) == 0 }), func() {
				listSearchEmpty("No stashes match this search")
			}, func() {
				a.stashList.Chosen = a.selectStashRow
				list := a.keyboardList(&a.stashList, func() []repository.Stash {
					rows := a.visibleStashes()
					stashes := make([]repository.Stash, 0, len(rows))
					for _, source := range rows {
						stashes = append(stashes, a.snapshot.Stashes[source])
					}
					return stashes
				}, func(stash repository.Stash) repository.Stash { return stash }, a.stashListRow)
				list.Style(s.Grow(1), s.MinHeight(0), restyled(func(*ui.Theme) s.Attr {
					if !a.stashSelectionMode {
						return s.Of()
					}
					return s.Of(s.Gap(batchRowGap))
				}))
			})
		})
	})
}

// stashListRow is a History commit row: avatar, subject, then the hash, author
// and age. Its actions show on the pointer's row, or the chosen one, so the
// subject keeps its room at rest.
func (a *app) stashListRow(stash repository.Stash, row ui.ListRow) {
	choose := func() {
		if a.selectedStashRow != row.Index() {
			a.selectStashRow(row.Index())
		}
	}
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 8+scrollbarGutter(t), 6, 8)
	}))
	hover := ui.NewSignal(false)
	element.OnHover(safeEvent(func(in bool) { hover.Set(in) }))
	tintChecked(row, func() bool { return a.stashSelectionMode && a.stashChecked[stash.Hash] })
	element.Children(func() {
		a.stashSelectionCheckbox(stash.Hash)
		a.authorAvatarSized(stashCommit(stash), a.avatarSize)
		secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
		detail := func(text string) ui.Element {
			return ui.Text(text).Style(secondary, s.SingleLine(true), s.MinWidth(0))
		}
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(stash.Name).Style(s.SingleLine(true)).Tooltip(stash.Name)
			ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
				detail(fmt.Sprintf("stash@{%d}", stash.Index))
				if stash.AuthorName != "" {
					detail(stash.AuthorName).Tooltip(stash.AuthorName)
				}
				if rel := relTime(stash.UnixTimestamp); rel != "" {
					detail(rel).Tooltip(rel)
				} else if stash.Recency != "" {
					detail(stash.Recency)
				}
			})
		})
		ui.Show(func() bool { trackUI(); return !a.stashSelectionMode && (hover.Get() || row.Selected()) }, func() {
			listRowActions(func() {
				listRowButton("Apply "+stash.Name, "Apply this saved work to the working tree", cherryPickIcon, row.Selected, false, func() {
					a.selectStashRow(row.Index())
					a.applyStash(stash)
				})
				listRowButton("Discard "+stash.Name, "Discard this saved work", undoIcon, row.Selected, true, func() {
					a.selectStashRow(row.Index())
					a.confirmStashMutationFor(stash, false)
				})
			})
		})
	})
	element.OnClick(handler(func() {
		choose()
		a.stashList.Focus()
		if a.stashSelectionMode {
			a.toggleStashForBatch(stash.Hash)
		}
	}))
	element.ObserveInput(a.rightClickChooses(handler(choose)))
	row.Element().PopoverMenu(safeEvent(func(m *ui.Menu) {
		a.stashRowMenu(m, row.Index())
		redraw()
	}))
}

func (a *app) stashDetailPane() {
	chosen := func() (repository.Stash, bool) {
		if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
			return repository.Stash{}, false
		}
		return a.snapshot.Stashes[a.selectedStash], true
	}
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(16))).Children(func() {
		// The saved work is a commit, so it reads as one: the same title, hash,
		// author, message, and files with their diff.
		a.commitDetailBody(func() (repository.Commit, bool) {
			stash, ok := chosen()
			if !ok {
				return repository.Commit{}, false
			}
			return stashCommit(stash), true
		}, "Select saved work", func(repository.Commit) {
			busy := func() bool { return a.actionBusy }
			iconButton("Rename", "Rename this saved work", editIcon, busy, func() {
				if stash, ok := chosen(); ok {
					a.openStashRename(stash)
				}
			})
			iconButton("Apply", "Apply this saved work and keep it", cherryPickIcon, busy, func() {
				if stash, ok := chosen(); ok {
					a.applyStash(stash)
				}
			})
			iconButton("Pop", "Apply this saved work and remove it", arrowUpIcon, busy, func() {
				a.confirmStashMutation(true)
			})
			iconButton("Drop", "Discard this saved work", undoIcon, busy, func() {
				a.confirmStashMutation(false)
			})
		}, a.stashDetailViewState())
	})
}

// stashCommit presents saved work as the commit Git stores it as, so it can be
// drawn with the commit rows and details History uses.
func stashCommit(stash repository.Stash) repository.Commit {
	short := stash.Hash
	if len(short) > 8 {
		short = short[:8]
	}
	return repository.Commit{
		Hash:          stash.Hash,
		ShortHash:     short,
		Subject:       stash.Name,
		AuthorName:    stash.AuthorName,
		AuthorEmail:   stash.AuthorEmail,
		UnixTimestamp: stash.UnixTimestamp,
	}
}

func (a *app) stashByHash(hash string) (repository.Stash, bool) {
	for _, stash := range a.snapshot.Stashes {
		if stash.Hash == hash {
			return stash, true
		}
	}
	return repository.Stash{}, false
}

// stashDetailViewState binds the shared commit detail to the Stash page's own
// selection, reads and pane sizes, apart from History's.
func (a *app) stashDetailViewState() commitDetailViewState {
	return commitDetailViewState{
		scope:   fileTreeStashScope,
		message: &a.stashDetailMessage,
		requestMessage: func(commit repository.Commit) {
			a.requestCommitMessage(&a.stashDetailMessage, commit, func() bool { return a.workspaceTab == sectionStash })
		},
		filesHash: &a.stashFilesHash, filesLoading: &a.stashFilesLoading, filesError: &a.stashFilesError,
		files: &a.stashFiles, fileRows: &a.stashFileRows, fileList: &a.stashFileList,
		selectedFileRow: &a.selectedStashFileRow, selectedFile: &a.selectedStashFile,
		filesHeight: &a.stashFilesHeight, filesWidth: &a.stashFilesWidth, filesCollapsed: &a.stashFilesCollapsed,
		diffLoading: &a.stashDiffLoading, diffError: &a.stashDiffError, diffPath: &a.stashDiffPath,
		diffState: &a.stashDiffState, diffMedia: &a.stashDiffMedia,
		requestDetails: func(commit repository.Commit) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.requestStashDetails(stash)
			}
		},
		requestDiff: func(commit repository.Commit, file repository.CommitFile) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.requestStashFileDiff(stash, file)
			}
		},
		selectFileRow: a.selectStashFileRow,
		// Saved files keep their own apply and discard, which the shared file
		// list would otherwise leave out.
		fileMenu: func(m *ui.Menu, commit repository.Commit, file repository.CommitFile, services uiServices) {
			if stash, ok := a.stashByHash(commit.Hash); ok {
				a.stashFileMenu(m, stash, file, services)
			}
		},
		fileActions: func(commit repository.Commit, file repository.CommitFile, selected func() bool) {
			stash, ok := a.stashByHash(commit.Hash)
			if !ok {
				return
			}
			listRowButton("Apply "+file.Path, "Apply this file", cherryPickIcon, selected, false, func() { a.applyStashFile(stash, file) })
			listRowButton("Discard "+file.Path, "Discard this file", undoIcon, selected, true, func() { a.confirmDiscardStashFile(stash, file) })
		},
	}
}

type stashPatchSession interface {
	StashDiffPatch(context.Context, int) (string, error)
}

// downloadStashPatch saves everything one stash saved, named after the stash.
func (a *app) downloadStashPatch(stash repository.Stash) {
	reader, ok := a.session.(stashPatchSession)
	if !ok {
		a.notify("error", "Could not save the patch", tr("this repository cannot export patches"))
		return
	}
	a.downloadWholePatch(stash.Name, func(ctx context.Context) (string, error) {
		index, err := stashIndexNow(ctx, a.session, stash)
		if err != nil {
			return "", err
		}
		return reader.StashDiffPatch(ctx, index)
	})
}

// downloadWholePatch saves the patch read gives as a .patch file named after
// title.
func (a *app) downloadWholePatch(title string, read func(context.Context) (string, error)) {
	a.downloadPatchTo(title, func(ctx context.Context, target string) error {
		patch, err := read(ctx)
		if err == nil {
			err = os.WriteFile(target, []byte(patch), 0o644)
		}
		return err
	})
}

// downloadPatchTo asks where to save first, so cancelling costs nothing, then
// has save write the patch there. Both steps run off the UI goroutine.
func (a *app) downloadPatchTo(title string, save func(ctx context.Context, target string) error) {
	name := sanitizeOverviewFileName(title)
	if name == "" {
		name = "changes"
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save patch"),
		DefaultPath: a.patchDialogDefaultPath(name + ".patch"),
		ButtonLabel: tr("Save"),
		Filters:     []mygo.FileFilter{{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}}},
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		target, err := chooseSavePath(opts)
		if err != nil {
			a.update(func() { a.notify("error", "Could not save the patch", safeError(err)) })
			return
		}
		if target == "" {
			return
		}
		err = save(ctx, target)
		a.update(func() {
			if err != nil {
				a.notify("error", "Could not save the patch", safeError(err))
				return
			}
			a.notifySaved("Saved the patch", target)
		})
	}()
}
