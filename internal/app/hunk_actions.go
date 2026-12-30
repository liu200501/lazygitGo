package app

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// previewAndApplyPatch is the single app-side mutation path for a generated
// patch. The repository returns one opaque approval containing private bytes,
// options, and its state digest; only that same value can subsequently apply.
func previewAndApplyPatch(ctx context.Context, session repository.Session, request repository.PatchRequest) error {
	preview, err := requireChangesSession(session).PreviewPatchRequest(ctx, request)
	if err != nil {
		return err
	}
	return requireChangesSession(session).ApplyPatch(ctx, preview)
}

// changedFileNavigation moves through actual file rows, leaving section and
// directory headers out. It wraps so the same buttons work at either end.
func (a *app) changedFileNavigation(direction int) {
	if len(a.changeRows) == 0 || direction == 0 {
		return
	}
	for step := 1; step <= len(a.changeRows); step++ {
		index := (a.selectedFile + direction*step) % len(a.changeRows)
		if index < 0 {
			index += len(a.changeRows)
		}
		if !a.changeRows[index].isFile() {
			continue
		}
		a.selectedFile = index
		a.resetFileDiff()
		return
	}
}

// changedFileAndHunkNavigationControls shares one toolbar row with hunk
// actions. In particular, conflict help must not take another row and squeeze
// the existing conflict editor at narrow widths.
func (a *app) changedFileAndHunkNavigationControls() {
	window := ui.Current()
	ui.Show(live(func() bool { return a.canPickChanges() && a.selectionToolsAvailable() }), func() {
		type layout struct{ active, narrow, leading bool }
		ui.DynamicOn(live(func() layout {
			narrow := window.Size().Get().Width < 1000
			return layout{a.hunkMode, narrow, narrow && a.hunkMode &&
				normalizeConflictActionStyle(a.settings.ConflictActionStyle) != conflictActionStyleIcons}
		}), func(view layout) {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				if view.leading {
					a.changedFileNavigationControls()
				}
				if view.active {
					selectionToolGroup().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
						a.hunkModeButton()
						a.hunkActionControls()
					})
				} else {
					a.hunkModeButton()
					ui.Spacer()
				}
				if !view.leading {
					if !view.narrow {
						toolbarSeparator()
					}
					a.changedFileNavigationControls()
				}
			})
		})
	}, func() {
		ui.Show(live(func() bool { return !a.canPickChanges() }), a.changedFileNavigationControls)
	})
}

// selectionModeButton is the one way into choosing changes, whether by hunk
// or by line: it shows the hunk actions and the line-selection row, which stay
// hidden otherwise so the diff toolbar is a single quiet row of icons.
func (a *app) hunkModeButton() {
	window := ui.Current()
	active := live(func() bool { return a.hunkMode || a.lineSelectMode })
	button := navButtonBase().Checked(active).Style(s.Height(26), s.Padding(0, 8), s.Align(s.Center), s.Gap(6),
		cockpitRadius(0), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Checked(s.Background(s.Palette.Accent.Alpha(0.18)), s.BorderColor(s.Palette.Accent.Alpha(0.6)))).
		Label(func() string {
			if active() {
				return tr("Stop selecting changes")
			}
			return tr("Select changes")
		}).Tooltip(func() string {
		if active() {
			return tr("Stop selecting changes and hide the hunk and line actions")
		}
		return tr("Choose changes to stage or discard: click line numbers to pick lines, or use the hunk actions ([ and ] move between hunks)")
	}).OnClick(handler(a.toggleSelectionMode))
	color := s.TextColor(func() s.Color {
		if active() {
			return s.Palette.Accent
		}
		return s.Palette.Text
	})
	button.Children(func() {
		ui.Icon(hunkModeIcon).Style(s.FontSize(15), color)
		ui.Show(func() bool { return window.Size().Get().Width >= 1000 }, func() {
			ui.Text(func() string {
				if active() {
					return tr("Done")
				}
				return tr("Select changes")
			}).Style(smallText(1), color, s.SingleLine(true))
		})
	})
}

// changedFileNavigationControls stays available while the newly chosen diff
// loads, so repeated next/previous actions never depend on network-speed work.
func (a *app) changedFileNavigationControls() {
	window := ui.Current()
	ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(iconButtonGap)).Children(func() {
		ui.Show(func() bool { return window.Size().Get().Width >= 1000 }, func() {
			ui.Text(tr("File")).Style(s.TextColor(s.Palette.Text), smallText(2), s.Margin(0, 4, 0, 0))
		})
		flatIconButton("Previous changed file", "Go to the previous changed file (Alt+K)", chevronUpIcon, 14, 4, nil,
			func() { a.changedFileNavigation(-1) })
		flatIconButton("Next changed file", "Go to the next changed file (Alt+J)", chevronDownIcon, 14, 4, nil,
			func() { a.changedFileNavigation(1) })
		if a.zenInToolbar() {
			flatIconButton("Zen mode", "Read this diff on its own in a large window", zenIcon, 14, 4, nil, a.openDiffZen)
		}
	})
}

type hunkActionStatus struct {
	staged bool
	reason string
	hunk   int
	count  int
}

// currentHunkActionStatus is derived from the focused Changes row and the
// actual canonical patch it loaded. Unsupported shapes stay visible as
// disabled controls with a concrete reason rather than silently disappearing.
func (a *app) currentHunkActionStatus() hunkActionStatus {
	change, ok := a.detailChange()
	if !ok {
		return hunkActionStatus{hunk: -1, reason: "Choose a changed file first."}
	}
	status := hunkActionStatus{staged: change.staged, hunk: -1}
	if a.diffKind == "Staged" || a.diffKind == "Unstaged" {
		status.staged = a.diffKind == "Staged"
	}
	if change.file.HasMergeConflicts {
		status.reason = "Combined conflict diffs cannot be staged or discarded by hunk. Resolve the conflict or use a whole-file action."
		return status
	}
	if a.diffWholeFile {
		// The whole file is one hunk to Git: acting on it would take more
		// than the change in view.
		status.reason = "Turn off Show whole file to stage or discard by hunk."
		return status
	}
	if a.diffLoading {
		status.reason = "Wait for this file's diff to load."
		return status
	}
	if a.diffError != "" {
		status.reason = "The current diff could not be read. Refresh it before changing a hunk."
		return status
	}
	if status.staged && change.file.Deleted {
		status.reason = "A staged deletion can only be unstaged as a whole file."
		return status
	}
	if a.diffState == nil {
		status.reason = "The current file has no textual diff hunks."
		if a.diffPatch != "" {
			parsed, err := editor.ParsePatch(a.diffPatch)
			if err == nil && len(parsed) == 1 && parsed[0].Binary {
				status.reason = "Binary changes cannot be divided into hunks. Use the whole-file actions instead."
			}
		}
		return status
	}
	status.count = len(a.diffState.Hunks())
	if status.count == 0 {
		status.reason = "This diff has no content hunks to change."
		if strings.Contains(a.diffPatch, "old mode ") || strings.Contains(a.diffPatch, "new mode ") {
			status.reason = "Mode-only changes cannot be divided into hunks. Use the whole-file actions instead."
		}
		return status
	}
	status.hunk, _ = a.diffState.CurrentHunk()
	return status
}

// currentHunkPatch reuses the existing hunk identity mapping and partial patch
// transformer. It never reconstructs lines from rendered row coordinates.
func (a *app) currentHunkPatch(discard bool) (repository.File, string, bool, bool) {
	change, ok := a.detailChange()
	if !ok {
		return repository.File{}, "", false, false
	}
	status := a.currentHunkActionStatus()
	if status.reason != "" {
		a.notify("warning", tr("Hunk action unavailable"), tr(status.reason))
		return repository.File{}, "", false, false
	}
	if status.hunk < 0 || status.hunk >= status.count {
		a.notify("", tr("No current hunk"), tr("Move the caret into a diff hunk first."))
		return repository.File{}, "", false, false
	}
	parsed, err := editor.ParsePatch(a.diffPatch)
	if err != nil || len(parsed) != 1 {
		if err == nil {
			err = fmt.Errorf("the diff covers %d files, not one", len(parsed))
		}
		a.notifyError(fmt.Errorf("read the current hunk: %w", err))
		return repository.File{}, "", false, false
	}
	file := change.diffFile()
	lines := customPatchHunkRunIdentities(parsed[0], status.hunk)
	patchText, wholeFile, err := partialPatchForIdentities(a.diffPatch, file, lines, discard || status.staged)
	if err != nil {
		a.notifyError(err)
		return repository.File{}, "", false, false
	}
	if patchText == "" && !wholeFile {
		a.notify("", tr("Nothing to change"), tr("Move the caret into a diff hunk first."))
		return repository.File{}, "", false, false
	}
	// Whole staging/unstaging retains the existing add/delete file semantics.
	// Discard must never take that route: session.Discard would also reset the
	// index. Its original full patch reverses only working-tree content.
	if discard && wholeFile {
		patchText = a.diffPatch
	}
	return file, patchText, wholeFile, true
}

func (a *app) beginCurrentHunkAction() {
	if a.jjHunks() {
		a.offerJJHunk(repository.JJHunkSquash)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	if a.actionBusy || a.session == nil {
		return
	}
	file, patchText, wholeFile, ok := a.currentHunkPatch(false)
	if !ok {
		return
	}
	reverse := a.diffKind == "Staged"
	if wholeFile {
		a.beginStageFile(file, !reverse)
		return
	}
	key := a.diffKey
	hunk, _ := a.diffState.CurrentHunk()
	done := "Change kept"
	status := a.currentHunkActionStatus()
	if reverse {
		done = "Change unstaged"
		a.actionDetail = trf("Change %d of %d in %s is out of the index again. The file still has it, so nothing was lost. Undo puts it back in the index.",
			status.hunk+1, status.count, file.Path)
	} else {
		a.actionDetail = trf("Change %d of %d in %s is staged and will go into your next commit. The rest of the file stays as it is. Undo takes it out of the index again.",
			status.hunk+1, status.count, file.Path)
	}
	a.beginUndoableActionMessage(done, file.Path, func(ctx context.Context, session repository.Session) error {
		return previewAndApplyPatch(ctx, session, repository.PatchRequest{
			Text: patchText, Target: repository.PatchIndex, Reverse: reverse,
		})
	}, func() {
		// The removed hunk's slot now holds the next remaining change. If
		// the action moved to another side, start that diff at its first hunk.
		if a.diffLoading && a.diffKey == key {
			a.diffResumeHunk = &hunk
		}
	})
}

// confirmDiscardCurrentHunk freezes the exact hunk patch before asking. The
// confirmation protects a destructive click; ApplyPatch's later CAS protects
// against repository changes between the loaded diff and the actual mutation.
func (a *app) confirmDiscardCurrentHunk() {
	if a.jjHunks() {
		a.offerJJHunk(repository.JJHunkDiscard)
		return
	}
	if !a.canMutateGitWorkspace() {
		return
	}
	if a.actionBusy || a.session == nil || a.currentHunkActionStatus().staged {
		return
	}
	file, patchText, _, ok := a.currentHunkPatch(true)
	if !ok {
		return
	}
	status := a.currentHunkActionStatus()
	a.askConfirm(confirmRequest{
		title:   "Discard Hunk",
		message: trf("Discard hunk %d of %d in %s?", status.hunk+1, status.count, file.Path),
		detail: discardLinesDetail("Only this hunk's working-tree changes are removed; the index and staged changes stay untouched. A recovery copy is kept for 7 days in Saved work.",
			"Only this hunk's working-tree changes are removed; the index and staged changes stay untouched. A copy of the file is saved, so Ctrl+Z can bring the hunk back."),
		confirmLabel: "Discard",
		destructive:  true,
		run: func() {
			a.beginUndoableActionMessage(trf("Discarded hunk in %s", file.Path), file.Path,
				func(ctx context.Context, session repository.Session) error {
					return previewAndApplyPatch(ctx, session, repository.PatchRequest{
						Text: patchText, Target: repository.PatchWorktree, Reverse: true,
						Summary: "Discard hunk in " + file.Path,
					})
				}, nil)
		},
	})
}

func navigateDiffHunk(state *editor.DiffState, direction int) {
	if state == nil || direction == 0 || len(state.Hunks()) == 0 {
		return
	}
	hunk, _ := state.CurrentHunk()
	target := hunk + direction
	if hunk < 0 {
		// Preserve the existing diff navigation: either hunk key enters the
		// first hunk when the caret is before it.
		target = 0
	}
	if target < 0 || target >= len(state.Hunks()) {
		return
	}
	state.GoToHunk(target)
}

// hunkActionControls is the one-click hunk workflow for the focused Changes
// diff. It shares conflictActionToolbar with conflict Hunk/Apply actions;
// wrapping and narrow-window grouping keep labels reachable without squeezing text.
func (a *app) hunkActionControls() {
	window := ui.Current()
	row := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(5))
	size := row.Size()
	type presentation struct {
		status                     hunkActionStatus
		reason                     string
		previousReason, nextReason string
		compact, narrow, picked    bool
	}
	row.Children(func() {
		ui.DynamicOn(live(func() presentation {
			status, reason := a.hunkMutationAvailability()
			width := size.Get().Width
			compact := normalizeConflictActionStyle(a.settings.ConflictActionStyle) != conflictActionStyleIcons &&
				(width <= 0 || width+30 < conflictCompactPaneWidth)
			return presentation{status, reason, a.hunkNavigationDisabledReason(-1), a.hunkNavigationDisabledReason(1),
				compact, window.Size().Get().Width < 1000, a.linesPicked()}
		}), func(view presentation) {
			textStyle := s.Of(s.TextColor(s.Palette.Text), smallText(2), s.SingleLine(true))
			if view.reason != "" {
				ui.Text(tr(view.reason)).Style(textStyle, s.Width(0), s.Grow(1)).Tooltip(tr(view.reason))
			} else {
				label := ui.Text(trf("Hunk %d/%d", view.status.hunk+1, view.status.count)).Style(textStyle)
				if view.narrow {
					label.Style(s.Width(0), s.Grow(1))
				}
			}
			actions := make([]actionControl, 0, 4)
			disabled := view.reason != ""
			stageKey := a.keyText("diff/Stage or unstage the current diff hunk", "s")
			if a.jjHunks() {
				actions = append(actions, actionControl{
					label: "Move hunk into parent", shortcut: stageKey, description: "Move only the current hunk into the parent change",
					icon: stageIcon, disabled: disabled, disabledReason: view.reason, run: a.beginCurrentHunkAction,
				}, actionControl{
					label: "Split off hunk", description: "Make the current hunk a change of its own",
					icon: branchIcon, disabled: disabled, disabledReason: view.reason,
					run: func() { a.offerJJHunk(repository.JJHunkSplit) },
				}, actionControl{
					label: "Discard hunk", shortcut: a.keyText("diff/Discard the current working-tree diff hunk after confirmation", "d"),
					description: "Discard the current hunk after confirmation", icon: trashIcon,
					disabled: disabled, disabledReason: view.reason, run: a.confirmDiscardCurrentHunk,
				})
			} else if view.status.staged {
				actions = append(actions, actionControl{
					label: "Unstage hunk", shortcut: stageKey, description: "Unstage only the current hunk; leave it in the working tree",
					icon: unstageIcon, disabled: disabled, disabledReason: view.reason, run: a.beginCurrentHunkAction,
				})
			} else {
				actions = append(actions, actionControl{
					label: "Stage hunk", shortcut: stageKey, description: "Stage only the current hunk, leaving other hunks unstaged",
					icon: stageIcon, disabled: disabled, disabledReason: view.reason, run: a.beginCurrentHunkAction,
				}, actionControl{
					label: "Discard hunk", shortcut: a.keyText("diff/Discard the current working-tree diff hunk after confirmation", "d"),
					description: "Discard the current hunk after confirmation; keep the index untouched",
					icon:        trashIcon, disabled: disabled, disabledReason: view.reason, run: a.confirmDiscardCurrentHunk,
				})
			}
			if view.picked {
				// The bar below acts on the picked lines, and so do the keys. A
				// second Stage and Discard with another target would only confuse.
				actions = actions[:0]
			}
			actions = append(actions, actionControl{
				label: "Previous hunk", shortcut: a.keyText("diff/Go to the previous diff hunk", "["),
				description: "Go to the previous diff hunk", icon: chevronUpIcon,
				disabled: view.previousReason != "", disabledReason: view.previousReason, run: func() { navigateDiffHunk(a.diffState, -1) },
			}, actionControl{
				label: "Next hunk", shortcut: a.keyText("diff/Go to the next diff hunk", "]"),
				description: "Go to the next diff hunk", icon: chevronDownIcon,
				disabled: view.nextReason != "", disabledReason: view.nextReason, run: func() { navigateDiffHunk(a.diffState, 1) },
			})
			switch {
			case view.compact:
				renderActionControl(actionControl{
					label: "Diff hunk actions", visibleLabel: "More", icon: moreIcon,
					description: "Show this action group with labels and unavailable reasons", menu: actions,
				}, true)
			case view.narrow:
				a.conflictActionToolbar("Diff hunk actions", actions)
			default:
				split := len(actions) - 2
				a.conflictActionToolbar("Diff hunk navigation", actions[split:])
				if split > 0 {
					toolbarSeparator()
					a.conflictActionToolbar("Diff hunk actions", actions[:split])
				}
				ui.Spacer()
			}
		})
	})
}

// selectionToolGroup is the bordered, softly tinted frame around the tools for
// choosing changes: the hunk actions and the line-selection row.
func selectionToolGroup() ui.Element {
	return ui.Row().Style(s.Padding(3, 6), cockpitRadius(2), s.BorderWidth(1),
		s.BorderColor(s.Palette.Accent.Alpha(0.35)), s.Background(s.Palette.Accent.Alpha(0.05)))
}

// selectionToolsAvailable says the chosen file can be staged or discarded by
// hunk and line. A file in conflict cannot: it is resolved, then staged whole.
func (a *app) selectionToolsAvailable() bool {
	change, ok := a.detailChange()
	if ok && a.jjMode() && (change.file.JJConflict || change.file.PreviousPath != "") {
		return false
	}
	return !ok || !change.file.HasMergeConflicts
}

// toggleSelectionMode is the Select changes button and its keyboard shortcut:
// on shows the hunk actions and starts picking lines; off hides both and drops
// the selection.
func (a *app) toggleSelectionMode() {
	if !a.canPickChanges() || !a.selectionToolsAvailable() {
		return
	}
	if a.hunkMode || a.lineSelectMode {
		a.hunkMode = false
		a.stopLineSelection()
		return
	}
	a.hunkMode = true
	a.startLineSelection()
}
