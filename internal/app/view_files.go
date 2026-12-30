package app

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func (a *app) beginCommit() {
	if a.jjMode() {
		if !a.canJJWrite() {
			a.sayWhyNoCommit()
			return
		}
		a.jjWrite(true)
		return
	}
	a.commitStaged(false, false)
}

// sayWhyNoCommit tells what a commit asked for by key still lacks. The button
// is only disabled then, and a key that does nothing looks broken.
func (a *app) sayWhyNoCommit() {
	notice := appToast{id: "commit-lacks", kind: "warning", timeout: 8 * time.Second}
	switch {
	case a.actionBusy:
		notice.title = "Another action is still running"
		notice.description = tr("Commit once it has finished.")
	case a.jjMode() && a.jjDraftMoved():
		notice.title = "The working copy changed"
		notice.description = tr("The working copy changed. Review your draft before applying it.")
	case a.jjMode():
		notice.title = "Write a commit message first"
	case hasConflictedFiles(a.snapshot.Files):
		notice.title = "Resolve the conflicts first"
		notice.description = tr("A file with conflicts cannot be committed. Resolve and stage it, then commit again.")
	case len(a.snapshot.Files) == 0 && !a.mergeCommitReady():
		notice.title = "There is nothing to commit"
		notice.description = tr("No file has changed since the last commit.")
	case !hasStagedFiles(a.snapshot.Files) && !a.mergeCommitReady():
		notice.title = "No file is staged"
		notice.description = tr("A commit holds only staged files. Stage those you want in it, then commit again.")
	default:
		notice.title = "Write a commit message first"
	}
	a.notifyToast(notice)
}

// beginAmendLastCommit commits the staged changes into the latest commit.
func (a *app) beginAmendLastCommit() { a.commitStaged(false, true) }

// openCommitForm shows the commit editor. Whether it amends belongs to this
// opening only, so a form closed without committing leaves nothing behind.
func (a *app) openCommitForm(amend bool) {
	a.commitAmend = amend
	a.showCommitForm = true
}

// beginCommitWithoutHooks commits like beginCommit but skips the pre-commit and
// commit-msg hooks. It asks first, because a hook usually guards something
// the team agreed on, and it is never reached from the ordinary Commit button.
func (a *app) beginCommitWithoutHooks() { a.commitStaged(true, false) }

func (a *app) commitStaged(skipHooks, amendLast bool) {
	if a.commitBlockedByOperation() {
		a.notifyToast(appToast{
			kind:        "warning",
			title:       trf("Continue the %s instead", a.snapshot.Operation),
			description: tr("While it is in progress, Continue makes the commit. Resolve and stage the files, then click Continue."),
			timeout:     8 * time.Second,
		})
		return
	}
	if a.actionBusy || strings.TrimSpace(a.commitSummary) == "" || (!hasStagedFiles(a.snapshot.Files) && !a.mergeCommitReady()) ||
		a.mergeInProgress() && hasConflictedFiles(a.snapshot.Files) {
		a.sayWhyNoCommit()
		return
	}
	summary := strings.TrimSpace(a.commitSummary)
	body := strings.TrimSpace(a.commitBody)
	amend := (amendLast || a.showCommitForm && a.commitAmend) && !skipHooks
	message := trf("Committed %s", summary)
	if amend {
		message = trf("Amended %s", summary)
	}
	run := func() {
		a.beginRepositoryActionMessage(message, "", func(ctx context.Context, session repository.Session) error {
			if skipHooks {
				return requireChangesSession(session).CommitWithoutHooks(ctx, summary, body)
			}
			return requireChangesSession(session).Commit(ctx, summary, body, amend)
		}, func() {
			a.commitSummary = ""
			a.commitBody = ""
			a.commitAmend = false
			a.showCommitForm = false
		})
	}
	// The app's own pre-commit hooks look at the message and the staged
	// changes first. A commit that skips hooks skips them too.
	guarded := func() {
		if skipHooks {
			run()
			return
		}
		a.guardCommit(summary, body, run)
	}
	// The question comes at once. The check reads everything staged, which
	// takes seconds in a large repository, and runs after the answer.
	checked := func() { a.afterStagedCheck(guarded) }
	switch {
	case skipHooks:
		a.confirmAttention("Commit without hooks", summary, "This skips the pre-commit and commit-msg hooks, so the checks they run will not run for this commit.", checked)
	case amend:
		target, detail := summary, tr("This rewrites the latest commit with the staged changes and the entered message. Published history will require a force push.")
		if commit, ok := a.headCommit(); ok {
			target = trf("Rewrite commit %s “%s”?", commit.ShortHash, commit.Subject)
			detail = trf("New message: %s", summary) + "\n\n" + detail
		}
		a.confirmAttention("Amend commit", target, detail, checked)
	default:
		checked()
	}
}

// headCommit is the commit the checkout stands on, which an amend rewrites.
func (a *app) headCommit() (repository.Commit, bool) {
	for _, commit := range a.snapshot.Commits {
		if commit.Hash != "" && commit.Hash == a.snapshot.HeadHash {
			return commit, true
		}
	}
	return repository.Commit{}, false
}

// toggleStageSelected stages the selected file when it has unstaged changes,
// and unstages it otherwise, as Space does in the Lazygit TUI. A selection of
// lines in the pane's diff acts on those lines instead, leaving the rest of
// the file where it is.
func (a *app) toggleStageSelected() {
	if files, row, ok := a.chosenDirectoryFiles(); ok {
		// The pane still shows the last file, but the folder is what is chosen.
		if len(files) > 0 && a.canMutateGitWorkspace() {
			a.planStageNext("", row.staged, files)
			a.beginBatchStage(files, !row.staged)
		}
		return
	}
	if _, selected := a.selectedLineCount(); selected {
		a.beginLineAction()
		return
	}
	change, ok := a.detailChange()
	if !ok {
		return
	}
	if chosen, ok := a.selectedChange(); ok && chosen.file.Path == change.file.Path && !change.merge {
		a.planStageNext(change.file.Path, change.staged, []repository.File{change.file})
	}
	a.beginStageFile(change.file, !change.staged)
}

// lineSelectionAvailable reports whether the pane's diff can stage or unstage
// a selection of its lines.
func (a *app) lineSelectionAvailable() bool {
	return a.diffState != nil && a.diffState.LineSelection && a.diffPatch != ""
}

// currentLineSelections returns the independent ranges picked in multiple-line
// mode, or the viewer's one range during an ordinary selection.
func (a *app) currentLineSelections() []editor.DiffLineRange {
	if a.lineSelectMode && len(a.lineSelectRanges) > 0 {
		return a.lineSelectRanges
	}
	state := a.diffState
	if a.customPatchLineSelectionAvailable() {
		state = a.commitDiffState
	}
	if state == nil {
		return nil
	}
	selection, ok := state.SelectedLines()
	if !ok || selection.End < selection.Start {
		return nil
	}
	return []editor.DiffLineRange{selection}
}

// selectedLineCount is how many lines the pane's diff has selected, and
// whether it has any. Disjoint lines count individually, not as their bounds.
func (a *app) selectedLineCount() (int, bool) {
	if !a.lineSelectionAvailable() {
		return 0, false
	}
	selections := a.currentLineSelections()
	count := 0
	for _, selection := range selections {
		count += selection.End - selection.Start + 1
	}
	return count, count > 0
}

// selectedLinesLabel says how many lines are selected, in the singular for one.
func selectedLinesLabel(count int) string {
	if count == 1 {
		return tr("1 line selected")
	}
	return trf("%d lines selected", count)
}

func (a *app) clearMultipleLineSelection() {
	a.lineSelectRange, a.lineSelectHas = editor.DiffLineRange{}, false
	a.lineSelectRanges = nil
}

// startLineSelection enters the mode where each plain click adds one line and
// Shift-click adds a contiguous range. It starts afresh, so the button never
// adds to a selection the user has forgotten.
func (a *app) startLineSelection() {
	if !a.lineSelectionAvailable() && !a.customPatchLineSelectionAvailable() {
		return
	}
	a.lineSelectMode = true
	a.clearMultipleLineSelection()
	a.clearExtraSelectedLines()
	state := a.diffState
	if a.customPatchLineSelectionAvailable() {
		state = a.commitDiffState
		setCommitLineSelecting(state, true)
	}
	if state != nil {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
	}
}

// stopLineSelection leaves the mode and drops the selection, which is what its
// Cancel button and Escape do.
func (a *app) stopLineSelection() {
	a.lineSelectMode = false
	a.clearMultipleLineSelection()
	a.clearExtraSelectedLines()
	state := a.diffState
	if a.customPatchActive() && a.commitDiffState != nil {
		state = a.commitDiffState
		setCommitLineSelecting(state, false)
	}
	if state != nil {
		state.SetSelectedLines(editor.DiffLineRange{}, false)
	}
}

// setCommitLineSelecting makes the line numbers of a commit's diff pick lines
// for a Custom Patch, or do nothing.
func setCommitLineSelecting(state *editor.DiffState, selecting bool) {
	state.LineSelection = selecting
	state.Refresh()
}

// syncLineSelection preserves independent selections across frames. The native
// viewer range remains the Shift-click anchor, not a replacement for the model.
func (a *app) syncLineSelection() {
	state := a.diffState
	if a.customPatchActive() && a.commitDiffState != nil {
		state = a.commitDiffState
	}
	if !a.lineSelectMode || state == nil {
		a.clearMultipleLineSelection()
		if state != nil {
			state.SetExtraSelectedLines(nil)
		}
		return
	}
	if len(a.lineSelectRanges) == 0 {
		if selection, ok := state.SelectedLines(); ok {
			a.lineSelectRanges = []editor.DiffLineRange{selection}
			a.lineSelectRange, a.lineSelectHas = selection, true
		}
	}
	// The viewer extends one range; every independent selection is painted
	// through the extra ranges so the lines counted are the lines shown.
	if len(a.lineSelectRanges) > 1 {
		state.SetExtraSelectedLines(a.lineSelectRanges)
	} else {
		state.SetExtraSelectedLines(nil)
	}
}

// mergeLineSelections coalesces adjacent clicks into one range while retaining
// gaps between independent clicks. Patch construction and the displayed count
// therefore operate on precisely the chosen lines.
func mergeLineSelections(ranges []editor.DiffLineRange) []editor.DiffLineRange {
	ordered := append([]editor.DiffLineRange(nil), ranges...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Side != ordered[j].Side {
			return ordered[i].Side < ordered[j].Side
		}
		return ordered[i].Start < ordered[j].Start
	})
	merged := make([]editor.DiffLineRange, 0, len(ordered))
	for _, next := range ordered {
		if next.End < next.Start {
			continue
		}
		if len(merged) > 0 {
			last := &merged[len(merged)-1]
			if last.Side == next.Side && next.Start <= last.End+1 {
				last.End = max(last.End, next.End)
				if next.Start < last.Start {
					last.Start = next.Start
				}
				continue
			}
		}
		merged = append(merged, next)
	}
	return merged
}

// extendLineSelection enters multiple-line mode on the first line-number
// click. A plain click adds just that line; only an actual Shift/drag range
// adds the unchanged lines between its endpoints.
func (a *app) extendLineSelection(state *editor.DiffState, clicked editor.DiffLineRange) {
	ordinary := state != nil && state == a.diffState && a.lineSelectionAvailable()
	custom := state != nil && state == a.commitDiffState && a.customPatchLineSelectionAvailable()
	if (!ordinary && !custom) || clicked.End < clicked.Start {
		return
	}
	if !a.lineSelectMode {
		a.clearMultipleLineSelection()
		a.lineSelectMode = true
	}
	a.lineSelectRanges = mergeLineSelections(append(a.currentLineSelections(), clicked))
	a.lineSelectRange, a.lineSelectHas = clicked, true
	// MyGo paints one range. Keep the latest click/range as its Shift anchor
	// without highlighting the gaps between independent selections.
	state.SetSelectedLines(clicked, true)
	if len(a.lineSelectRanges) == 1 {
		state.SetSelectedLines(a.lineSelectRanges[0], true)
		state.SetExtraSelectedLines(nil)
	} else {
		state.SetExtraSelectedLines(a.lineSelectRanges)
	}
}

// lineSelectionControls draws what the pane says and offers about staging
// lines: how many are picked and the action when there are some, the way into
// the click-to-extend mode, and the way back out of it.
func (a *app) lineSelectionControls(withHint bool) {
	type selection struct {
		count        int
		summary      string
		hunks, multi bool
	}
	ui.DynamicOn(live(func() selection {
		count, _ := a.selectedLineCount()
		return selection{count, selectedLinesSummary(a.currentLineSelections()), a.hunkMode, a.lineSelectMode}
	}), func(current selection) {
		if !current.hunks && !current.multi && current.count == 0 {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(3, 8), cockpitRadius(2),
			s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.35)),
			s.Background(s.Palette.Accent.Alpha(0.05))).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				label := tr("Select lines to stage")
				if current.multi {
					label = tr("Selecting multiple lines")
				}
				ui.Icon(selectLinesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true)).
					Label(label).Tooltip(label)
				textStyle := s.Of(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true))
				if current.count > 0 {
					ui.Text(selectedLinesLabel(current.count)).Style(textStyle, s.NoShrink(true)).Tooltip(current.summary)
					if current.summary != "" {
						ui.Text("("+current.summary+")").Style(textStyle, s.MinWidth(0)).Tooltip(current.summary)
					}
					a.diffLineButton()
				} else if withHint {
					var hint string
					switch {
					case current.hunks && current.multi:
						hint = tr("Click line numbers to pick lines (Shift-click for a range), or use the hunk actions above.")
					case current.hunks:
						hint = tr("Click line numbers to pick lines, or use the hunk actions above.")
					case current.multi:
						hint = tr("Click line numbers to pick lines (Shift-click for a range).")
					default:
						hint = tr("Click line numbers to pick lines.")
					}
					ui.Text(hint).Style(textStyle, s.Width(0), s.Grow(1)).Tooltip(hint)
				}
			})
			if current.multi {
				iconButton("Cancel", "Leave the selection alone and stop choosing lines", closeIcon, nil, func() {
					a.stopLineSelection()
					a.hunkMode = false
				}).Style(s.Width(22), s.Height(22), s.Padding(3))
			}
		})
	})
}

// diffLineButton offers staging/unstaging and stashing for exactly the lines
// selected in the pane. Stashing belongs only to the working-tree side.
func (a *app) diffLineButton() {
	compact := s.Of(s.Height(22), s.Padding(2, 7), smallText(2), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center))
	busy := live(func() bool { return a.actionBusy })
	staged := live(func() bool { return a.diffKind == "Staged" })
	ui.DynamicOn(staged, func(staged bool) {
		if a.jjHunks() {
			navPrimaryButton(tr("Move")).Style(compact).Label(tr("Move selected lines into parent")).
				Disabled(busy).OnClick(handler(a.beginLineAction))
			navButton(tr("Split")).Style(compact).Label(tr("Split off selected lines")).
				Disabled(busy).OnClick(handler(func() { a.offerJJLines(repository.JJHunkSplit) }))
			navButton(tr("Discard")).Style(compact).Label(tr("Discard selected lines")).
				Disabled(busy).OnClick(handler(a.confirmDiscardSelectedLines))
			return
		}
		if a.jjMode() {
			return
		}
		label, caption := tr("Stage selected lines"), tr("Stage")
		tooltip := tr("Stage only the selected lines, leaving the rest of the file in the working tree")
		if staged {
			label, caption = tr("Unstage selected lines"), tr("Unstage")
			tooltip = tr("Take only the selected lines out of the index, leaving them in the working tree")
		}
		navPrimaryButton(caption).Style(compact).Label(label).Tooltip(tooltip).Disabled(busy).OnClick(handler(a.beginLineAction))
		if !staged {
			navButton(tr("Stash")).Style(compact).Label(tr("Stash selected lines")).
				Tooltip(tr("Save only the selected lines in a stash")).Disabled(busy).OnClick(handler(a.openLineStash))
			navButton(tr("Discard")).Style(compact).Label(tr("Discard selected lines")).
				Tooltip(tr("Remove only the selected lines from the working tree after confirmation")).Disabled(busy).
				OnClick(handler(a.confirmDiscardSelectedLines))
		}
	})
	navButton(tr("Copy")).Style(compact).Label(tr("Copy selected lines")).
		Tooltip(tr("Copy the selected lines as a patch")).OnClick(handler(a.copySelectedLines))
}

// confirmDiscardSelectedLines removes just the selected lines' working-tree
// changes after asking, the way Discard hunk does for a hunk: the index is left
// alone and a recovery copy is kept.
func (a *app) confirmDiscardSelectedLines() {
	if a.jjHunks() {
		a.offerJJLines(repository.JJHunkDiscard)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	change, ok := a.detailChange()
	if a.actionBusy || a.session == nil || !ok || a.diffKind == "Staged" || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	count, _ := a.selectedLineCount()
	patchText, wholeFile, err := partialPatchFromView(a.diffPatch, viewerPatch(a.diffPatch, a.diffWhole), file, a.currentLineSelections(), true)
	if err != nil {
		a.notifyError(err)
		return
	}
	if patchText == "" && !wholeFile {
		a.notify("", tr("Nothing to discard"), tr("Select changed lines, not unchanged ones."))
		return
	}
	if wholeFile {
		// A whole-file selection keeps the original patch, so discard reverses
		// only the working tree and never resets the index.
		patchText = a.diffPatch
	}
	question := trf("Discard the %d selected lines in %s?", count, file.Path)
	if count == 1 {
		question = trf("Discard the selected line in %s?", file.Path)
	}
	a.askConfirm(confirmRequest{
		title:   "Discard Lines",
		message: question,
		detail: discardLinesDetail("Only these lines' working-tree changes are removed; the index and staged changes stay untouched. A recovery copy is kept for 7 days in Saved work.",
			"Only these lines' working-tree changes are removed; the index and staged changes stay untouched. A copy of the file is saved, so Ctrl+Z can bring the lines back."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginUndoableActionMessage(trf("Discarded selected lines in %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					return previewAndApplyPatch(ctx, session, repository.PatchRequest{
						Text: patchText, Target: repository.PatchWorktree, Reverse: true,
					})
				}, a.stopLineSelection)
		},
	})
}

// copySelectedLines puts the selected lines on the clipboard as the patch that
// would stage them.
func (a *app) copySelectedLines() {
	change, ok := a.detailChange()
	if !ok || !a.lineSelectionAvailable() {
		return
	}
	patchText, _, ok := a.selectedLinePatch(change.diffFile(), a.diffKind == "Staged")
	if !ok {
		return
	}
	if patchText == "" {
		patchText = a.diffPatch
	}
	count, _ := a.selectedLineCount()
	a.services.WriteClipboard(patchText)
	a.notifyCopy(tr("Copied selected lines"), selectedLinesLabel(count))
}

// selectedLinePatch builds the patch shared by selected-line stage and stash.
func (a *app) selectedLinePatch(file repository.File, reverse bool) (string, bool, bool) {
	selections := a.currentLineSelections()
	if len(selections) == 0 {
		return "", false, false
	}
	patchText, wholeFile, err := partialPatchFromView(a.diffPatch, viewerPatch(a.diffPatch, a.diffWhole), file, selections, reverse)
	if err != nil {
		a.notifyError(err)
		return "", false, false
	}
	if patchText == "" && !wholeFile {
		// Only context lines were selected: there is no change to move.
		a.notify("", tr("Nothing to move"), tr("Select changed lines, not unchanged ones."))
		return "", false, false
	}
	return patchText, wholeFile, true
}

// openLineStash saves a selection from the unstaged diff. Even when the
// selection covers the entire diff, the file can also have staged changes.
func (a *app) openLineStash() {
	change, ok := a.detailChange()
	if a.actionBusy || a.session == nil || !ok || a.diffKind == "Staged" || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	patchText, wholeFile, ok := a.selectedLinePatch(file, false)
	if !ok {
		return
	}
	if wholeFile {
		a.openSelectedLinesStash(file, a.diffPatch, a.diffPatch)
		return
	}
	// Creating the stash starts from the index version of this path. Removal
	// must match the actual working tree, including its unselected edits.
	removalPatch, _, err := partialPatchFromView(a.diffPatch, viewerPatch(a.diffPatch, a.diffWhole), file, a.currentLineSelections(), true)
	if err != nil {
		a.notifyError(err)
		return
	}
	a.openSelectedLinesStash(file, patchText, removalPatch)
}

// beginLineAction stages or unstages the lines selected in the pane's diff,
// building from them the partial patch the index takes. A selection covering
// every change of the file is the file itself, and is staged or unstaged as a
// whole: a file that is wholly added or deleted is described by its diff, not
// by taking its lines one way or the other.
func (a *app) beginLineAction() {
	if a.jjHunks() {
		a.offerJJLines(repository.JJHunkSquash)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	change, ok := a.detailChange()
	if a.actionBusy || a.session == nil || !ok || !a.lineSelectionAvailable() {
		return
	}
	file := change.diffFile()
	reverse := a.diffKind == "Staged"
	patchText, wholeFile, ok := a.selectedLinePatch(file, reverse)
	if !ok {
		return
	}
	if wholeFile {
		a.beginStageFile(file, !reverse)
		return
	}
	a.beginRepositoryAction(file.Path, func(ctx context.Context, session repository.Session) error {
		return previewAndApplyPatch(ctx, session, repository.PatchRequest{
			Text: patchText, Target: repository.PatchIndex, Reverse: reverse,
		})
	}, nil)
}

// discardDetail is the confirmation's explanation of an action that keeps a
// recovery copy only at the full journal level, such as dropping a stash.
func discardDetail(withJournal, withoutJournal string) string {
	if repository.SafetyJournalEnabled() {
		return withJournal
	}
	return withoutJournal
}

// discardLinesDetail is discardDetail for a discard of selected lines, which
// the essential journal can undo and no journal cannot.
func discardLinesDetail(full, essential string) string {
	if repository.CurrentSafetyLevel() == repository.SafetyOff {
		return "No copy is saved because the Safety Journal is off. The lines cannot be restored."
	}
	return discardDetail(full, essential)
}

func (a *app) confirmDiscardFile(file repository.File) {
	if a.actionBusy || a.session == nil {
		return
	}
	unchanged := a.discardGuard([]repository.File{file})
	a.askConfirm(confirmRequest{
		title:   "Discard Changes",
		message: trf("Discard all changes to %s?", file.Path),
		detail: a.discardWarning([]repository.File{file}, tr(discardCopyDetail(discardFileKept, discardCopied, discardFileLost))) +
			partlyStaged([]repository.File{file}, "These files have both staged and unstaged changes, and both are discarded:"),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.planDiscardNext(file.Path, []repository.File{file})
			a.beginUndoableActionMessage(trf("Discarded changes to %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					if err := unchanged(ctx, session); err != nil {
						return err
					}
					return requireChangesSession(session).Discard(ctx, file)
				}, func() { a.syncDiscardedCodeFiles([]repository.File{file}) })
		},
	})
}

func (a *app) confirmDiscardSelected() {
	// A discard acts on the file chosen in the list, never on a file the detail
	// pane keeps showing while a folder is selected.
	change, ok := a.selectedChange()
	if !ok {
		return
	}
	a.confirmDiscardChange(change)
}

// fileRowMenu gives a working-tree row the actions its file supports, as a
// right-click menu. Actions run on the clicked row, whether or not it is
// selected, and every file offers both of its paths to copy.
func (a *app) fileRowMenu(m *ui.Menu, index int, services uiServices) {
	if index < 0 || index >= len(a.changeRows) || !a.changeRows[index].isFile() {
		return
	}
	change := a.changeRows[index]
	file := change.file
	a.openInEditorItems(m, file.Path)
	if !file.HasMergeConflicts {
		a.wholeFileMenuItem(m)
	}
	m.Separator()

	reviewed := a.review.files[file.Path]
	review := tr("Mark reviewed")
	if reviewed {
		review = tr("Mark unreviewed")
	}
	m.Item(review).Shortcut(a.menuKey("Changes", 0, ui.KeyR)).Disabled(a.actionBusy).
		OnClick(handler(func() { a.setFileReviewed(file, !reviewed) }))
	m.Separator()
	if file.HasMergeConflicts {
		a.conflictedFileMenu(m, file)
	} else {
		if a.canMutateGitWorkspace() {
			m.Item(tr("Send file to worktree")).Disabled(a.actionBusy || len(courierDestinations(a.snapshot)) == 0).
				OnClick(handler(func() { a.beginWorkingTreeCourier(file, nil, trf("File · %s", file.Path)) }))
			m.Separator()
		}
		a.workingTreeFileMenu(m, file, !change.staged, change.staged, func() { a.confirmDiscardChange(change) })
		if _, able := a.session.(changesPatchSession); able && a.canMutateGitWorkspace() {
			m.Item(tr("Download as patch")).Disabled(a.actionBusy).
				OnClick(handler(func() { a.downloadFileChanges(file, change.staged) }))
		}
	}
	m.Separator()
	m.Item(tr("Find file histories")).Disabled(a.actionBusy || a.session == nil).
		OnClick(handler(func() { a.findFileHistories(file.Path) }))
	m.Separator()
	a.copyPathItems(m, services, file.Path)
}

// copyPathItems adds the two ways to copy a file's path: the relative one Git
// shows, and the absolute one a terminal or editor can open.
func (a *app) copyPathItems(m *ui.Menu, services uiServices, path string) {
	m.Item(tr("Copy relative path")).OnClick(handler(func() {
		a.notifyCopied(services, "relative path", path)
	}))
	m.Item(tr("Copy absolute path")).OnClick(handler(func() {
		a.notifyCopied(services, "absolute path", a.repositoryPath(path))
	}))
}

// repositoryPath turns a path relative to the repository root into the
// absolute one the user can paste elsewhere.
func (a *app) repositoryPath(path string) string {
	if a.snapshot.Root == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(a.snapshot.Root, path)
}

// commitFormModal is the larger commit editor: a summary line and a free-form
// description, opened from the commit box's maximize button or the More menu.
// It shares the box's summary, so what was typed there carries over and back.
func (a *app) commitFormModal() {
	ui.Show(live(func() bool { return a.workspaceTab == sectionChanges }), func() {
		a.repositoryFormModalWith(&a.showCommitForm, 680, "Create commit", "A summary line and an optional description.",
			commitIcon, func() {
				var summary *ui.TextInputElement
				// A chosen type is an edit of the field: it hands the keyboard
				// back with the caret after the text, to be typed on.
				a.commitTypeChips(func(text string) {
					summary.Focus()
					summary.ReplaceText(0, math.MaxInt, text)
				})
				jj := a.jjMode()
				ui.Show(liveBool(func() bool { return a.commitAmend }), func() {
					ui.Text(tr("Amend the latest commit")).Style(s.TextColor(s.Palette.Warning), s.FontWeight(s.Bold))
				})
				title, body := bind(&a.commitSummary), bind(&a.commitBody)
				if jj {
					title, body = bindFunc(a.jjTitle, a.editJJTitle), bindFunc(a.jjBody, a.editJJBody)
				}
				summary = textInput(title).Placeholder(tr("Describe the change"))
				recordedField(summary.Element).Label(tr("Summary")).AutoFocus().
					DescribeShortcut(ui.ShortcutDescriptor{ID: "changes/commit-staged", Label: tr("Commit the staged changes")}, 0, ui.KeyEnter)
				summary.OnSubmit(handler(func() {
					a.commitFromForm()
				}))
				a.commitSummaryCounter()
				textArea(body).Placeholder(tr("Optional details")).Label(tr("Description")).Style(s.Height(240))
				a.identityWarningView()
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Esc closes this form")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					ui.Spacer()
					dialogSecondaryButton(tr("Cancel")).Disabled(live(func() bool { return a.actionBusy })).
						OnClick(handler(func() { a.showCommitForm = false }))
					if jj {
						dialogSecondaryButton(tr("Describe")).Disabled(live(func() bool { return !a.canJJWrite() })).
							OnClick(handler(func() {
								a.showCommitForm = false
								a.jjWrite(false)
							}))
					}
					navPrimaryButton(tr("Commit")).Disabled(live(func() bool { return !a.canCommitForm() })).
						OnClick(handler(a.commitFromForm))
				})
			}, func(back ui.Element) {
				back.OverlayShortcut(ui.Ctrl, ui.KeyEnter, handler(func() {
					if !a.settings.DisableShortcuts {
						a.commitFromForm()
					}
				}))
			})
	})
}

func (a *app) fileDetailsView() {
	type choice struct {
		change changeRow
		valid  bool
	}
	selected := live(func() choice {
		change, ok := a.detailChange()
		return choice{change, ok}
	})
	// Follow the file choice outside of rendering. The read is deduplicated
	// by requestFileDiff, and its publication invalidates the detail bindings.
	// A diff dropped with the choice unchanged, as leaving the editor drops
	// it, is read again too.
	type wanted struct {
		choice
		unread bool
	}
	ui.Watch(live(func() wanted { return wanted{selected(), a.diffKey == "" && !a.fileEditing} }), func(current, _ wanted) {
		a.syncFileEdit(current.change.diffFile())
		if !a.fileEditing {
			a.requestFileDiff()
			a.followBlame()
			a.followBlameTab()
		}
	})
	// Clipped, so the tabs at its top keep to its rounded corners.
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), s.Padding(changedFileInset))).Style(s.Overflow(s.Clip)).
		Label(tr("File details")).Children(func() {
		ui.DynamicOn(selected, func(current choice) {
			if !current.valid {
				a.emptyRegion("empty-file-details", tr("Select a changed file"),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					ui.Icon(changesIcon).Style(s.FontSize(26), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Select a changed file")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			a.changedFileHeader(current.change)
			a.changedFileBody(current.change.file)
		})
	})
}

// changedFileInset is the padding of the card that shows a changed file.
const changedFileInset = 16

func (a *app) changedFileHeader(change changeRow) {
	file := change.file
	editing := live(func() bool { return a.fileEditing })
	tabbed := live(a.diffTabsVisible)
	expand := func() { ui.Show(func() bool { return !editing() }, a.expandDiffButton) }
	a.diffTabStripInCorner(changedFileInset, expand)
	a.blameTabs(func() string { return file.Path })
	ui.Show(func() bool { return !tabbed() || file.PreviousPath != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return !tabbed() }, func() { fileTypeMark(file.Path, 18, nil) })
			ui.Column().Style(s.MinWidth(0), s.Gap(2), s.Grow(1)).Children(func() {
				ui.Show(func() bool { return !tabbed() }, func() {
					ui.Text(file.Path).Style(s.FontSize(16), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(file.Path)
				})
				if file.PreviousPath != "" {
					ui.Text(trf("Renamed from %s", file.PreviousPath)).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			ui.Show(func() bool { return !tabbed() }, expand)
		})
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
		ui.Show(editing, func() {
			iconButton("Done", "Close the editor and return to the diff", commitIcon, nil, a.closeFileEdit)
		}, func() {
			ui.DynamicOn(live(func() bool { _, on := a.diffEditing(); return on }), func(on bool) {
				if on {
					iconButton("Done", "Close the editor and return to the diff", commitIcon, nil, func() { a.finishDiffEdit(file.Path) })
					iconButton("Save", "Save the file", exportIcon, liveBool(func() bool { return !a.unsavedFile(file.Path) }), a.saveDiffEdit)
					a.diffLayoutButton()
					a.diffWrapButton()
					return
				}
				// The pencil stays through a reload, or the row would jump.
				ui.Show(liveBool(func() bool {
					change, ok := a.detailChange()
					return a.diffEditAvailable(file.Path) || a.staleDiff() != nil && ok && diffEditable(change)
				}), func() {
					iconButton("Edit in diff", "Edit the file here, with its changes marked", editIcon, nil, a.startDiffEdit)
				})
			})
			if !file.Deleted || file.HasMergeConflicts {
				a.fileEditorButton(file)
			}
			if file.HasMergeConflicts {
				a.conflictReviewButton()
				ui.Show(live(func() bool { return a.conflictReview }), a.diffLayoutButton, a.conflictResolverButton)
				a.diffWrapButton()
				a.exportDiffButton()
			} else {
				ui.Show(liveBool(func() bool { _, on := a.diffEditing(); return !on }), func() { a.diffViewOptionsWith(nil, false) })
			}
			a.fileActionsMenu(file)
		})
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		// Only the side on screen: a file changed both ways is listed in each
		// section, and the header speaks for the one chosen.
		ui.Text(changeStatusLetter(change)).Style(s.Width(30), s.FontWeight(s.Bold),
			themed(func(t *ui.Theme) s.Attr { return s.TextColor(statusColor(t, file)) }))
		if file.HasMergeConflicts || file.JJConflict {
			pillBadge(tr("Conflict")).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
		} else if a.jjMode() {
			pillBadge(tr("Working copy"))
		} else {
			if change.staged {
				pillBadge(tr("Staged"))
			} else {
				pillBadge(tr("Unstaged"))
			}
		}
		ui.DynamicOn(live(func() [2]int {
			trackUI()
			added, deleted := a.lineCounts(file)
			return [2]int{added, deleted}
		}), func(counts [2]int) {
			if counts[0] > 0 || counts[1] > 0 {
				fileDiffStatCounts(file.Path, counts[0], counts[1], false)
			}
		})
	})
	if file.HasMergeConflicts {
		// Once the last marker is gone the warning would only contradict the
		// file: what is left to do is to mark it resolved.
		ui.DynamicOn(live(func() bool { return a.conflictMarkersCleared(file.Path) }), func(cleared bool) {
			color, icon, text := s.Palette.Danger, conflictIcon, a.conflictWord(conflictExplanation(file))
			if cleared {
				color, icon, text = s.Palette.Success, commitIcon, "No conflict markers are left in this file. Check the result, then mark it resolved."
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(7, 9),
				s.Background(color.Alpha(0.12)), cockpitRadius(0)).Children(func() {
				ui.Icon(icon).Style(s.FontSize(14), s.TextColor(color))
				ui.Text(tr(text)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
			})
		})
	}
	a.lfsLockBanner(file)
}

func (a *app) changedFileBody(file repository.File) {
	ui.DynamicOn(live(func() bool { return a.blameTabOn("") && a.blameTabPath == file.Path }), func(blame bool) {
		if blame {
			a.blameTabBody(file.Path)
			return
		}
		ui.DynamicOn(live(func() bool {
			path, on := a.diffEditing()
			return on && path == file.Path
		}), func(editing bool) {
			if editing {
				a.diffEditPane(file.Path)
				return
			}
			a.changedFileDiffBody(file)
		})
	})
}

// changedFileDiffBody is the file's diff, or the editor that replaces it.
func (a *app) changedFileDiffBody(file repository.File) {
	type pane struct {
		editing, blameLoading, diffLoading, uncommitted bool
		blameError, diffError                           string
		blame                                           *editor.State
		diff                                            *editor.DiffState
		media                                           *mediaReview
		stale                                           *editor.DiffState
		slow                                            bool
	}
	ui.DynamicOn(live(func() pane {
		now := pane{editing: a.fileEditing, blameLoading: a.blameLoading, diffLoading: a.diffLoading,
			uncommitted: a.blameNewFile, blameError: a.blameError, diffError: a.diffError,
			blame: a.blameState, diff: a.diffState, media: a.diffMedia}
		// As in History: a quick read swaps one diff for the next, and only
		// a slow one shows that it is loading.
		now.slow = a.loadingVisible("changes-diff-pane", a.diffLoading) && a.diffLoading
		if !now.slow {
			now.stale = a.staleDiff()
		}
		return now
	}), func(current pane) {
		if current.editing {
			a.fileEditPane()
			return
		}
		a.changedFileAndHunkNavigationControls()
		switch {
		case file.HasMergeConflicts:
			a.conflictPane()
		case current.blameLoading:
			loadingPane("Loading blame", "Loading blame…")
		case current.blame != nil:
			a.changedFileBlame(current.blame, current.uncommitted)
		case current.diffLoading && current.slow:
			loadingPaneNow("Loading diff", "Loading diff…")
		case current.diffLoading && current.stale != nil:
			a.keyboardDiffViewer(current.stale)
		case current.diffLoading:
			ui.Column().Style(s.Grow(1))
		case current.diffError != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(current.diffError).Style(s.TextColor(s.Palette.Danger))
			})
		default:
			if current.blameError != "" {
				ui.Text(current.blameError).Style(s.TextColor(s.Palette.Danger))
			}
			// The filter can leave a changed file with no hunk to draw; say
			// why instead of showing an empty pane.
			if a.diffOptions.IgnoreWhitespace && file.LinesAdded+file.LinesDeleted > 0 &&
				!strings.Contains(a.diffPatch, "\n@@ ") {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("Only whitespace changed, and whitespace changes are hidden")).
						Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				})
				return
			}
			if current.diff == nil {
				noTextualDiffOrMedia(current.media, file.Path)
				return
			}
			ui.Show(live(a.lineSelectionAvailable), func() { a.lineSelectionControls(true) })
			a.editOnClick(a.keyboardDiffViewer(current.diff), file.Path)
		}
	})
}

func (a *app) changedFileBlame(state *editor.State, uncommitted bool) {
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		title := tr("Blame at HEAD")
		if uncommitted {
			title = tr("Blame · new file, not committed yet")
		}
		ui.Text(title).Style(s.FontWeight(s.Bold), s.Grow(1))
		iconButton("Close blame", "Close blame", closeIcon, nil, a.closeBlame)
	})
	a.followPanelTheme(&state.Theme, state.Refresh)
	pane := a.keyboardPane("blame", editor.View(state).Style(s.Grow(1))).Label(tr("Blame"))
	a.onElementShortcut(pane, 0, ui.KeyEscape, shortcutDefinition{
		id: "git/Changes/Close blame", chord: "Esc", label: tr("Close blame"),
	}, a.closeBlame)
}

// fileActionsMenu puts the file-wide actions behind the detail header's ⋯
// button, at the end of the row: staging, blaming and discarding change the
// file whole, while the icons beside it change only what the pane shows.
func (a *app) fileActionsMenu(file repository.File) {
	services := currentServices()
	more := navButtonBase().Style(s.Padding(5), cockpitRadius(0), iconFrame(), classicBevel(true), iconButtonSize(), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("File actions")).Tooltip(tr("File actions"))
	more.Children(func() {
		ui.Text("⋯").Style(s.FontSize(16), s.TextColor(s.Palette.Text))
	})
	more.PopoverMenuButton(safeEvent(func(menu *ui.Menu) {
		if file.HasMergeConflicts {
			a.conflictedFileMenu(menu, file)
			menu.Separator()
			a.copyPathItems(menu, services, file.Path)
			return
		}
		a.workingTreeFileMenu(menu, file, file.Unstaged, file.Staged, a.confirmDiscardSelected)
	}))
	keepStopArrows(more)
}

func (a *app) conflictedFileMenu(menu *ui.Menu, file repository.File) {
	menu.Item(tr(a.conflictWord("Keep HEAD"))).Disabled(a.actionBusy).OnClick(handler(func() { a.resolveConflictFile(file, true) }))
	menu.Item(tr(a.conflictWord("Take Incoming"))).Disabled(a.actionBusy).OnClick(handler(func() { a.resolveConflictFile(file, false) }))
	menu.Separator()
	menu.Item(tr("Mark resolved (stage as is)")).Disabled(a.actionBusy).OnClick(handler(func() { a.beginStageFile(file, true) }))
}

func (a *app) workingTreeFileMenu(menu *ui.Menu, file repository.File, stage, unstage bool, discard func()) {
	if stage && a.canMutateGitWorkspace() {
		menu.Item(tr("Stage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).
			OnClick(handler(func() { a.beginStageFile(file, true) }))
	}
	if unstage && a.canMutateGitWorkspace() {
		menu.Item(tr("Unstage")).Shortcut(a.menuKey("Changes", 0, ui.KeySpace)).Disabled(a.actionBusy).
			OnClick(handler(func() { a.beginStageFile(file, false) }))
	}
	if !file.Deleted {
		services := currentServices()
		menu.Item(tr(copyLineReferenceLabel)).Shortcut(ui.Cmd|ui.Alt, ui.KeyC).OnClick(handler(func() {
			// A row's menu may be of a file other than the one shown.
			if change, ok := a.detailChange(); ok && change.file.Path == file.Path {
				a.copyChangeLineReference(services)
				return
			}
			a.copyLineReference(services, file.Path, 0, 0)
		}))
		menu.Item(tr("Blame")).Shortcut(a.menuKey("Changes", 0, ui.KeyB)).Disabled(a.actionBusy).
			OnClick(handler(a.beginBlame))
	}
	if a.jjMode() && file.Tracked {
		menu.Item(tr("Stop tracking")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.offerJJAction("Stop tracking", file.Path, repository.JJAction{Kind: repository.JJUntrack, Paths: []string{file.Path}})
		}))
	}
	if a.jjMode() && file.JJConflict {
		a.jjConflictMenu(menu, file)
	}
	if a.jjMode() && !file.JJConflict {
		menu.Item(tr("Commit only this file")).Disabled(a.actionBusy || a.jjDraftMoved()).OnClick(handler(func() {
			a.offerJJAction("Commit only this file", file.Path, repository.JJAction{Kind: repository.JJCommitFile, File: file, Description: a.jjMessage()})
		}))
	}
	if a.jjMode() {
		a.jjFileMenu(menu, file)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	menu.Separator()
	if !file.Tracked && !file.Staged {
		menu.Item(tr("Add to .gitignore")).Shortcut(a.menuKey("Changes", 0, ui.KeyI)).Disabled(a.actionBusy).
			OnClick(handler(func() { a.ignoreFile(file, false) }))
		menu.Item(tr("Add to .git/info/exclude")).Shortcut(a.menuKey("Changes", ui.Shift, ui.KeyI)).Disabled(a.actionBusy).
			OnClick(handler(func() { a.ignoreFile(file, true) }))
		menu.Separator()
	}
	a.lfsFileMenu(menu, file)
	menu.Item(tr("Stash selected file")).Disabled(a.actionBusy).OnClick(handler(func() { a.openSelectedFileStash(file) }))
	menu.Item(tr("Discard changes")).Shortcut(a.menuKey("Changes", 0, ui.KeyD)).Disabled(a.actionBusy).
		OnClick(handler(discard))
}

// conflictPane resolves a conflicted file in place. The toolbar keeps one hunk
// of the current conflict, writes the file and walks the conflicts that are
// left; the editor shows the whole file with its markers tinted, scrolls to the
// conflict the toolbar acts on, and takes hand edits that are written as typed.
func (a *app) conflictPane() {
	window := ui.Current()
	type content struct {
		loading, resolver, whole, compare, guided bool
		stage                                     int
		err                                       string
		state                                     *conflictState
		view                                      *editor.State
		sides                                     *conflictSides
	}
	ui.DynamicOn(live(func() content {
		return content{loading: a.diffLoading, resolver: a.conflictResolverActive(), whole: a.conflictLeftTabs(),
			compare: a.conflictReview, guided: normalizeConflictActionStyle(a.settings.ConflictActionStyle) == conflictActionStyleGuided,
			stage: a.conflictStageTab, err: a.diffError, state: a.conflictState, view: a.conflictView, sides: a.conflictSides}
	}), func(current content) {
		switch {
		case current.loading:
			loadingPane("Loading conflict", "Loading conflict…")
			return
		case current.err != "":
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(conflictIcon).Style(s.FontSize(24), s.TextColor(s.Palette.Danger))
				ui.Text(tr("The conflicted file could not be read.")).Style(s.FontWeight(s.Bold))
				ui.Text(current.err).Style(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
				navButton(tr("Try again")).OnClick(handler(a.beginDiff))
			})
			return
		}
		if current.sides != nil || current.state != nil && current.view != nil {
			a.conflictToolbar()
		} else {
			a.conflictStageSelector()
		}
		if current.guided {
			a.guidedConflictStageGuide()
		}
		a.replayedConflictBanner()
		switch {
		case current.resolver:
			a.conflictResolverPane()
		case current.sides != nil && current.whole:
			a.conflictSidesPane()
		case a.conflictStagePane():
		case current.sides != nil:
			a.conflictSidesPane()
		case current.state == nil || current.view == nil:
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No textual conflict")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case current.compare:
			a.conflictSaveStatus()
			a.conflictReviewPane()
		default:
			a.conflictSaveStatus()
			a.followPanelTheme(&current.view.Theme, current.view.Refresh)
			marked := editor.View(current.view).Style(s.Grow(1))
			a.keyboardPane("conflict-editor", marked).Label(tr("Conflict content"))
			a.takeConflictUndoKey(marked)
			type markers struct {
				theme                   *ui.Theme
				selected, count, scroll int
				version                 uint64
			}
			ui.Watch(live(func() markers {
				return markers{window.Theme(), current.state.selected, len(current.state.regions), a.conflictScrollTo, current.view.Buffer.Version()}
			}), func(state, _ markers) {
				current.view.LineBackgrounds = current.state.lineBackgrounds(state.theme)
				if state.scroll >= 0 {
					current.view.ScrollTo(state.scroll)
					a.conflictScrollTo = -1
				}
			})
		}
	})
}

// takeConflictUndoKey hands the platform's undo to the hunk resolutions while
// the marker editor has the focus but no typed text of its own to undo. A
// window shortcut cannot do it: the editor takes the key first.
func (a *app) takeConflictUndoKey(view ui.Element) {
	view.OnKey(safeEventBool(func(key ui.KeyEvent) bool {
		state := a.conflictState
		if key.Mods != ui.Cmd || key.Key != ui.KeyZ || state == nil || len(state.undo) == 0 ||
			a.conflictView == nil || a.conflictView.Buffer == nil || a.conflictView.Buffer.Modified() {
			return false
		}
		handler(func() {
			a.invokeShortcut(shortcut("conflicts/undo-command", cmdShortcutChord()+"+Z", tr("Undo the last conflict resolution")),
				shortcutCallback(a.confirmUndoConflictResolution))
		})()
		return true
	}))
}

func (a *app) conflictSaveStatus() {
	ui.DynamicOn(live(func() string { return a.conflictSaveError }), func(err string) {
		if err != "" {
			ui.Text(trf("Could not save the file: %s", err)).Style(s.TextColor(s.Palette.Danger), smallText(1))
		}
	})
}

// conflictReviewPane shows the two sides of the conflict as a diff, laid out
// the way every diff is and with the same controls above it. The conflict is
// still resolved by the toolbar; this is the view that shows what each side
// changes.
func (a *app) conflictReviewPane() {
	ui.DynamicOn(live(func() *editor.DiffState { return a.conflictDiffState }), func(state *editor.DiffState) {
		if state == nil {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("No textual diff")).Style(s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		a.keyboardDiffViewer(state)
	})
}

// conflictReviewButton switches the conflicted file between editing its
// markers and reviewing the two sides of its merge as a diff.
func (a *app) conflictReviewButton() {
	ui.DynamicOn(live(func() bool { return a.conflictReview }), func(review bool) {
		label, tip, icon := "Review both sides", "Compare the current and incoming versions of this file", diffSplitIcon
		if review {
			label, tip, icon = "Show conflict markers", "Show the file with its conflict markers", conflictIcon
		}
		iconButton(label, tip, icon, live(func() bool { return a.conflictState == nil && a.conflictSides == nil }), func() {
			a.conflictReview = !a.conflictReview
			if a.conflictReview {
				a.refreshConflictDiff()
			}
		})
	})
}

// conflictSidesPane shows a conflict Git wrote without markers: one side
// deleted the file, so Git kept the other side in the working tree. It names
// the side that has no version and shows the one that was kept, and its
// buttons resolve the whole file rather than one hunk.
func (a *app) conflictSidesPane() {
	sides := a.conflictSides
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(6)).Children(func() {
		if note := a.conflictWord(conflictSidesNote(sides.file.Status, !sides.current)); note != "" {
			ui.Text(tr(note)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		}
		switch {
		case a.conflictLeftTabs():
			a.conflictSidesDiff()
		case a.conflictReview:
			a.conflictReviewPane()
		case sides.content != "":
			view := sides.viewState()
			view.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize, a.settings.BufferFontWeight)
			view.LineHeight = float32(a.settings.BufferLineHeight)
			a.followPanelTheme(&view.Theme, view.Refresh)
			a.keyboardPane("conflict-sides", editor.View(view).Style(s.Grow(1)))
		}
	})
}

// conflictSuccessBadgeText chooses a label color with enough contrast over
// the success fill, rather than assuming the theme's ordinary text is legible.
func conflictSuccessBadgeText(theme *ui.Theme) s.Color {
	return accentText(theme.Success)
}

// conflictToolbarGroup builds one titled action group shared by inline and
// whole-file conflicts, so Deleted can never fall back to a different toolbar.
func conflictToolbarGroup(label string, content func()) {
	ui.Column().Style(s.NoShrink(true), s.Gap(5)).Label(tr(label) + " group").Children(func() {
		ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(content)
	})
}

// conflictSidesToolbar resolves a conflict that has no textual hunks. Its
// status badge describes a whole-file resolution; Use both and initial-hunk
// Restore would have no meaning, so they do not consume slots here.
func (a *app) conflictSidesToolbar() {
	sides := a.conflictSides
	row, compact, tiny := a.conflictToolbarRow()
	row.Children(func() {
		type presentation struct {
			compact, tiny, left, busy bool
			tab                       int
			style                     string
		}
		ui.DynamicOn(live(func() presentation {
			return presentation{compact(), tiny(), a.conflictLeftTabs(), a.actionBusy, a.conflictStageTab,
				string(a.settings.ConflictActionStyle)}
		}), func(layout presentation) {
			a.smallToolbarActions = true
			defer func() { a.smallToolbarActions = false }()
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				reason := a.conflictMutationReason()
				applyActions := []actionControl{
					{label: "Use current", description: "Resolve with the current side", icon: useCurrentIcon,
						disabled: reason != "", disabledReason: reason, run: func() { a.resolveConflictFile(sides.file, true) }},
					{label: "Use incoming", description: "Resolve with the incoming side", icon: useIncomingIcon,
						disabled: reason != "", disabledReason: reason, run: func() { a.resolveConflictFile(sides.file, false) }},
				}
				if a.conflictLeftTabs() {
					applyActions[0].visibleLabel, applyActions[0].textOnly = "Keep HEAD", true
					applyActions[1].visibleLabel, applyActions[1].textOnly = "Take Incoming", true
				}
				for i := range applyActions {
					applyActions[i] = a.conflictSideAction(applyActions[i])
				}
				markResolved := a.markResolvedAction()
				badge := func() {
					pillBadge(tr(a.conflictWord(conflictStatusLabel(sides.file.Status)))).Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
				}
				if layout.compact {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Label(tr("Hunk") + " group").Children(func() {
						ui.Text(tr("Hunk")).Style(s.SingleLine(true))
						badge()
					})
					a.conflictCompactActionGroup("View", diffSplitIcon, a.conflictCompactViewActions(), nil, !layout.tiny)
					a.conflictCompactApplyGroup(applyActions, layout.tiny)
					ui.Spacer()
					a.conflictActionButton(markResolved)
					return
				}
				conflictToolbarGroup("Hunk", badge)
				conflictToolbarGroup(a.conflictViewGroupLabel(), a.conflictStageSelector)
				conflictToolbarGroup("Resolve", func() { a.conflictActionToolbar("Whole-file conflict actions", applyActions) })
				ui.Spacer()
				conflictToolbarGroup("Action", func() { a.conflictActionButton(markResolved) })
			})
		})
	})
}

// conflictCompactViewActions is the Popover form of the same stage selector
// used by the full View group. A compact frame constructs only
// these menu actions; switching back rebuilds the ordinary tab buttons.
func (a *app) conflictCompactViewActions() []actionControl {
	actions := make([]actionControl, 0, 5)
	tabs := []string{"Base", "Current", "Incoming", "Result"}
	if a.conflictLeftTabs() {
		tabs = []string{"Base", "HEAD", "Incoming"}
	}
	for tab, label := range tabs {
		tab, label := tab, label
		actions = append(actions, actionControl{
			label: a.conflictWord(label), description: a.conflictWord(conflictStageTooltip(tab)),
			run: func() { a.conflictStageTab = tab },
		})
	}
	return actions
}

// conflictToolbar is the row above a conflicted file: which conflict is
// selected, the hunk to keep from it, the undo of the last pick, and the way
// to mark the file resolved once its markers are gone. The file's own
// controls, editing and the review, sit beside its name.
func (a *app) conflictToolbar() {
	if a.conflictSides != nil {
		a.conflictSidesToolbar()
		return
	}
	state := a.conflictState
	row, compact, tiny := a.conflictToolbarRow()
	row.Children(func() {
		type presentation struct {
			compact, tiny, left, busy bool
			tab                       int
			style                     string
			selected, regions, undo   int
			canUndo                   bool
		}
		ui.DynamicOn(live(func() presentation {
			return presentation{compact(), tiny(), a.conflictLeftTabs(), a.actionBusy, a.conflictStageTab,
				string(a.settings.ConflictActionStyle), state.selected, len(state.regions), len(state.undo), a.conflictResolverCanUndo()}
		}), func(layout presentation) {
			a.smallToolbarActions = true
			defer func() { a.smallToolbarActions = false }()
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				count := len(state.regions)
				region, hasRegion := state.current()
				var navigation []actionControl
				if count > 0 {
					navigation = []actionControl{
						{label: "Previous conflict", shortcut: "Shift+F7", description: "Select the conflict above", icon: chevronUpIcon,
							disabled: state.selected == 0, disabledReason: "Already at the first conflict.", run: func() { a.moveConflictSelection(-1) }},
						{label: "Next conflict", shortcut: "F7", description: "Select the conflict below", icon: chevronDownIcon,
							disabled: state.selected == count-1, disabledReason: "Already at the last conflict.", run: func() { a.moveConflictSelection(1) }},
					}
				}
				apply := a.inlineConflictApplyActions(state, region, hasRegion)
				resolver := a.conflictResolverActive()
				resolveLabel := "Resolve"
				if resolver && count > 0 {
					resolveLabel = trf("Resolve hunk %d / %d", state.selected+1, count)
				}
				mark := a.markResolvedAction()
				badge := func() {
					if count == 0 {
						ui.Row().Style(s.Padding(0, 6), cornerRadius(999), s.Background(s.Palette.Success), s.NoShrink(true)).Children(func() {
							ui.Text(tr("No conflict markers")).Style(smallText(2), s.SingleLine(true), themed(func(t *ui.Theme) s.Attr {
								return s.TextColor(conflictSuccessBadgeText(t))
							}))
						})
					} else {
						label := trf("Conflict %d of %d", state.selected+1, count)
						pillBadge(trf("%d / %d", state.selected+1, count)).Label(label).Tooltip(label).
							Style(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
					}
				}
				action := func() {
					a.conflictActionButton(mark)
					if resolver {
						a.conflictActionButtonWithLabels(a.conflictResetAction(state), false)
					}
				}
				if layout.compact {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Label(tr("Hunk") + " group").Children(func() {
						if count == 0 {
							ui.Text(tr("Hunk")).Style(s.SingleLine(true))
						} else {
							renderActionControl(actionControl{label: "Hunk", visibleLabel: "Hunk", icon: historyIcon, small: true,
								description: "Show this action group with labels and unavailable reasons", menu: navigation}, !layout.tiny)
						}
						badge()
					})
					a.conflictCompactActionGroup("View", diffSplitIcon, a.conflictCompactViewActions(), nil, !layout.tiny)
					if len(state.undo) == 0 && !resolver {
						apply = append(slices.Clone(apply), a.conflictRevertAction(state))
					}
					a.conflictCompactApplyGroup(apply, layout.tiny)
					ui.Spacer()
					action()
					return
				}
				conflictToolbarGroup("Hunk", func() {
					badge()
					if count > 0 {
						a.conflictActionToolbar("Conflict navigation", navigation)
					}
				})
				conflictToolbarGroup(a.conflictViewGroupLabel(), a.conflictStageSelector)
				conflictToolbarGroup(resolveLabel, func() { a.conflictActionToolbar("Conflict apply actions", apply) })
				ui.Spacer()
				conflictToolbarGroup("Action", action)
			})
		})
	})
}

// selectedLinesSummary names the picked lines by number, 1-based, as
// "2, 6, 11–12"; lines of the old side carry a minus sign. The tooltip always
// holds the full text when the visible one is cut short by the pane's width.
func selectedLinesSummary(ranges []editor.DiffLineRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		prefix := ""
		if r.Side == editor.DiffOld {
			prefix = "−"
		}
		if r.Start == r.End {
			parts = append(parts, fmt.Sprintf("%s%d", prefix, r.Start+1))
		} else {
			parts = append(parts, fmt.Sprintf("%s%d–%d", prefix, r.Start+1, r.End+1))
		}
	}
	return strings.Join(parts, ", ")
}

// clearExtraSelectedLines drops the viewer's extra highlighted ranges right
// away, on both viewers, so ending a selection never leaves lines painted
// until some later frame happens to rebuild the pane that syncs them.
func (a *app) clearExtraSelectedLines() {
	if a.diffState != nil {
		a.diffState.SetExtraSelectedLines(nil)
	}
	if a.commitDiffState != nil {
		a.commitDiffState.SetExtraSelectedLines(nil)
	}
}

// blameTabs draws the Diff and Blame tabs above a file's detail while its
// Blame tab is open and the diff tab strip is not there to carry it: Diff shows
// the changes, Blame-<file> the file's blame.
func (a *app) blameTabs(path func() string) {
	ui.Show(liveBool(func() bool {
		return a.blameTabPath != "" && a.blameTabPath == path() && !a.diffTabsVisible() && a.blameTabDocumentLive()
	}), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Role(ui.RoleGroup).Label(tr("Diff and Blame")).Children(func() {
			tab := func(label string, shown bool, pick func()) ui.Element {
				button := navButtonBase().Style(s.Padding(3, 10), s.Hover(s.Background(s.Palette.SurfaceHover)),
					themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Label(label)
				if shown {
					button.Style(s.Background(s.Palette.Accent.Alpha(0.2)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.55)))
				}
				button.OnClick(handler(pick))
				button.Children(func() { ui.Text(label).Style(s.SingleLine(true), s.MaxWidth(260)) })
				return button
			}
			ui.DynamicOn(liveBool(func() bool { return a.blameTabShown }), func(blame bool) {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					tab(tr("Diff"), !blame, func() { a.blameTabShown = false })
					tab("Blame-"+filepath.Base(a.blameTabPath), blame, func() { a.blameTabShown = true })
					iconButton("Close blame", "Close blame", closeIcon, nil, a.closeBlameTab)
				})
			})
		})
	})
}

// blameTabBody is the Blame tab: the file's editor document with its blame, and
// the step back to the version before each change.
func (a *app) blameTabBody(path string) {
	document := a.code.documents[path]
	if document == nil {
		return
	}
	// A soft band of its own, with room below it before the file's lines.
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(6, 10),
		s.Margin(0, 0, 8, 0), s.Background(s.Palette.Surface.Alpha(0.6)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
		location := live(func() string {
			out := currentCodeBlamePath(document)
			if document.blameRevision != "" {
				out += " @ " + shortBlameHash(document.blameRevision)
			}
			return out
		})
		ui.Text(location).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).Tooltip(location)
		// Say so while the file or its blame is still being read.
		ui.Show(liveBool(func() bool {
			return document.loading || document.blameLoading || document.blameNavigationLoading ||
				document.pendingRevisionBlame != nil || (document.blameEnabled && !document.blameLoaded && document.blameError == "")
		}), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
				ui.Spinner().Label(tr("Loading blame"))
				mutedNote(tr("Loading blame info…"))
			})
		})
		badgePill(lockIcon, tr("Read-only"),
			tr("This tab only shows the blame. To edit the file, open it in the Editor."), s.Palette.Accent)
		a.codeBlameNavigation(document)
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.codeDocumentViewMode(document, true)
	})
}
