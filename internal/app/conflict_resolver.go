package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The conflict resolver is the merge tool's view of a conflicted file: the
// version chosen with Base / Current / Incoming on the left, the working-tree
// Result with its markers on the right, joined by connector bands, and a
// Keep / Take / Both button on every <<<<<<< line. Every resolution is an edit
// of the Result's own buffer, so typing, the buttons and the toolbar share one
// undo history (Ctrl/Cmd+Z), and the file is written by the same
// syncConflictEdits that saves typed text.
//
// It is a view only: settings.ConflictResolverOff, or the toggle beside the
// review button, returns to the plain markers editor.

// conflictResolverActive reports whether the open conflict shows as the
// resolver. Whole-file conflicts (no markers) and the two-sided review keep
// their own panes.
func (a *app) conflictResolverActive() bool {
	return !a.settings.ConflictResolverOff && !a.conflictReview && a.conflictSides == nil &&
		a.conflictState != nil && a.conflictView != nil && a.conflictView.Buffer != nil
}

// toggleConflictResolver switches between the resolver and the markers editor
// and keeps the choice for the next conflict.
func (a *app) toggleConflictResolver() {
	a.settings.ConflictResolverOff = !a.settings.ConflictResolverOff
	a.saveSettings()
}

// conflictResolverButton is the header toggle: filled while the resolver shows.
func (a *app) conflictResolverButton() {
	type view struct{ active, ready bool }
	ui.DynamicOn(live(func() view {
		return view{a.conflictResolverActive(), a.conflictState != nil && a.conflictView != nil}
	}), func(current view) {
		label, tip := "Resolver view", "Resolve conflicts beside the stage you choose, with buttons on every conflict"
		if current.active {
			label, tip = "Markers editor", "Show the plain file with its conflict markers"
		}
		renderActionControl(actionControl{label: label, tooltip: tip, icon: diffSplitIcon, primary: current.active,
			disabled: !current.ready, run: a.toggleConflictResolver}, false)
	})
}

// conflictResolverRegions finds the conflicts in the Result buffer as it is
// now, reading the buffer rather than conflictState, which catches up with a
// typed edit only on the next sync.
func conflictResolverRegions(buffer *editor.Buffer, markerSize int) []conflictRegion {
	return findConflictRegions(splitConflictLines(buffer.String()), markerSize)
}

// resolveRegionInBuffer replaces conflict index of the Result with the kept
// side as one edit, which Ctrl/Cmd+Z puts back. It reports whether anything
// changed.
func (a *app) resolveRegionInBuffer(index int, side conflictSide) bool {
	if !a.conflictResolverActive() || a.actionBusy {
		return false
	}
	buffer := a.conflictView.Buffer
	regions := conflictResolverRegions(buffer, a.conflictState.markerSize)
	if index < 0 || index >= len(regions) {
		return false
	}
	region := regions[index]
	if side == conflictBase && !region.hasBase() {
		return false
	}
	lineStart := func(line int) int {
		if line >= buffer.LineCount() {
			return buffer.Len()
		}
		return buffer.Offset(editor.Pos{Line: line})
	}
	currentEnd := region.split
	if region.hasBase() {
		currentEnd = region.base
	}
	current := buffer.Slice(lineStart(region.start+1), lineStart(currentEnd))
	incoming := buffer.Slice(lineStart(region.split+1), lineStart(region.end))
	var kept string
	switch side {
	case conflictCurrent:
		kept = current
	case conflictBase:
		kept = buffer.Slice(lineStart(region.base+1), lineStart(region.split))
	case conflictIncoming:
		kept = incoming
	case conflictBoth:
		kept = current + incoming
	}
	buffer.Edit(editor.Edit{Start: lineStart(region.start), End: lineStart(region.end + 1), Text: kept})
	a.conflictState.selected = min(index, max(len(regions)-2, 0))
	if len(regions) > 1 {
		// The next conflict takes the place of the one resolved.
		a.conflictScrollTo = region.start
	}
	return true
}

// resolveSelectedInBuffer is the toolbar's and the keyboard's pick, made on
// the conflict the toolbar has selected.
func (a *app) resolveSelectedInBuffer(side conflictSide) {
	a.resolveRegionInBuffer(a.conflictState.selected, side)
}

// conflictResolverCanUndo and undoConflictInBuffer expose the Result buffer's
// undo history to the toolbar's Undo resolution button and the shortcut.
func (a *app) conflictResolverCanUndo() bool {
	return a.conflictResolverActive() && a.conflictView.Buffer.CanUndo()
}

func (a *app) undoConflictInBuffer() {
	if a.conflictResolverActive() {
		a.conflictView.Buffer.Undo()
	}
}

// conflictResolverOldText is the version the left side shows. The Result tab
// has no version of its own, so it shows the current branch's, as HEAD.
func (a *app) conflictResolverOldText() (title, text string) {
	switch a.conflictStageTab {
	case 0:
		return "Base (common ancestor)", a.conflictStages.Base.Content
	case 2:
		return a.conflictWord("Incoming"), a.conflictStages.Incoming.Content
	}
	return a.conflictWord("HEAD"), a.conflictStages.Current.Content
}

// conflictResolverPane draws the resolver for the open conflict.
func (a *app) conflictResolverPane() {
	a.conflictSaveStatus()
	state, title := a.conflictResolverState(a.conflictState.path, a.conflictView.Buffer, true)
	buffer := state.New
	updateLines := func() {
		regions := conflictResolverRegions(buffer, a.conflictState.markerSize)
		state.LineActions = state.LineActions[:0]
		for index, region := range regions {
			state.LineActions = append(state.LineActions, editor.DiffLineAction{
				Side: editor.DiffNew, Line: region.start, Key: index,
			})
		}
		state.RenderLineActions = func(bar ui.Element, action editor.DiffLineAction) {
			a.conflictResolverActions(bar, action.Key.(int), regions)
		}
	}
	updateLines()
	applied := buffer.Version()
	ui.AfterFrame(safeEvent0(func() {
		if version := buffer.Version(); version != applied {
			applied = version
			updateLines()
			state.Refresh()
		}
		if a.conflictScrollTo >= 0 && state.ViewportHeight() > 0 {
			state.SetScrollY(state.LineTop(editor.DiffNew, a.conflictScrollTo))
			a.conflictScrollTo = -1
		}
	}))
	a.conflictResolverColumns(state, title, "conflict-editor")
}

// conflictResolverActions builds the pills on a conflict's <<<<<<< line.
func (a *app) conflictResolverActions(bar ui.Element, index int, regions []conflictRegion) {
	bar.Style(themed(func(theme *ui.Theme) s.Attr { return s.Gap(theme.Space(1)) }))
	type pick struct {
		label string
		side  conflictSide
	}
	picks := []pick{{"Keep HEAD", conflictCurrent}}
	if index < len(regions) && regions[index].hasBase() {
		picks = append(picks, pick{"Keep Base", conflictBase})
	}
	picks = append(picks, pick{"Take Incoming", conflictIncoming}, pick{"Both", conflictBoth})
	bar.Children(func() {
		pillBadge(trf("Hunk %d / %d", index+1, len(regions))).Label(trf("Conflict %d of %d", index+1, len(regions))).
			Style(s.Dynamic(func() s.Attr {
				trackUI()
				if a.conflictState != nil && index == a.conflictState.selected {
					return s.Of(s.Background(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")))
				}
				return s.Attr{}
			}))
		for _, choice := range picks {
			label := tr(a.conflictWord(choice.label))
			navButtonBase().Key(fmt.Sprint("resolve ", index, " ", choice.side)).Label(label).Tooltip(label).
				Disabled(live(func() bool { return a.actionBusy })).
				Style(cornerRadius(999), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
					s.Cursor(s.CursorPointer), themed(func(t *ui.Theme) s.Attr { return s.Padding(0, t.Space(1.5)) })).
				OnClick(handler(func() {
					if a.conflictState != nil && a.resolveRegionInBuffer(index, choice.side) {
						a.conflictResolver.Focus()
					}
				})).Children(func() {
				ui.Text(label).Style(s.TextColor(s.Palette.Accent), s.SingleLine(true),
					themed(func(t *ui.Theme) s.Attr { return s.FontSize(max(11, t.FontSize-3)) }))
			})
		}
	})
}

// resolveAllInBuffer keeps one side of every conflict left in the Result as a
// single edit, so one Undo brings them all back.
func (a *app) resolveAllInBuffer(side conflictSide) {
	if !a.conflictResolverActive() || a.actionBusy {
		return
	}
	buffer := a.conflictView.Buffer
	count := len(conflictResolverRegions(buffer, a.conflictState.markerSize))
	buffer.Transact(func() {
		// The first conflict goes each time, so no index moves under the next.
		for range count {
			if !a.resolveRegionInBuffer(0, side) {
				return
			}
		}
	})
	a.conflictState.selected = 0
}

// confirmResolveAll asks before one side replaces every remaining conflict.
func (a *app) confirmResolveAll(side conflictSide, confirmLabel string) {
	if !a.conflictResolverActive() || a.actionBusy {
		return
	}
	count := len(conflictResolverRegions(a.conflictView.Buffer, a.conflictState.markerSize))
	if count == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Resolve all hunks",
		message:      trf("Resolve all %d conflicts in %s the same way?", count, a.conflictState.path),
		detail:       tr("Every conflict that is left takes this side. One Undo brings them all back."),
		confirmLabel: confirmLabel,
		run:          func() { a.resolveAllInBuffer(side) },
	})
}

// conflictResolveAllAction is the All menu of the Resolve group.
func (a *app) conflictResolveAllAction(count int) actionControl {
	reason := a.conflictMutationReason()
	if reason == "" && count == 0 {
		reason = conflictNoMarkersReason()
	}
	return actionControl{
		label: "All hunks", visibleLabel: "All", textOnly: true, keepIcon: true, icon: chevronDownIcon, disabled: reason != "", disabledReason: reason,
		description: "Resolve every remaining conflict the same way, after confirmation",
		menu: []actionControl{
			{label: a.conflictWord("Keep HEAD in all hunks"), run: func() { a.confirmResolveAll(conflictCurrent, a.conflictWord("Keep HEAD")) }},
			{label: a.conflictWord("Take Incoming in all hunks"), run: func() { a.confirmResolveAll(conflictIncoming, a.conflictWord("Take Incoming")) }},
			{label: "Both in all hunks", run: func() { a.confirmResolveAll(conflictBoth, "Both") }},
		},
	}
}

// conflictViewGroupLabel names the toolbar's tab group: in the resolver the
// tabs choose the version on the left, not a view of the file.
func (a *app) conflictViewGroupLabel() string {
	if a.conflictLeftTabs() {
		return "Left side"
	}
	return "View"
}

// conflictLeftTabs reports whether the Base / HEAD / Incoming tabs choose the
// version on the left of a diff: in the resolver, and for a whole-file
// conflict, which shows the same diff without markers to resolve.
func (a *app) conflictLeftTabs() bool {
	return !a.settings.ConflictResolverOff && !a.conflictReview &&
		(a.conflictResolverActive() || a.conflictSides != nil)
}

// conflictSidesDiff shows a whole-file conflict as the resolver does: the
// version chosen on the left against what the working tree holds, read-only,
// since the buttons above resolve the file as a whole.
func (a *app) conflictSidesDiff() {
	sides := a.conflictSides
	state, title := a.conflictResolverState(sides.file.Path, sides.viewState().Buffer, false)
	state.RenderLineActions, state.LineActions = nil, nil
	a.conflictResolverColumns(state, title, "conflict-sides")
}

func (a *app) conflictResolverState(path string, result *editor.Buffer, editable bool) (*editor.DiffState, string) {
	state := a.conflictResolver
	if state == nil {
		state = &editor.DiffState{BracketColors: true, Inline: editor.DiffInlineWordAlt, Indicators: editor.DiffNoIndicators}
		a.conflictResolver = state
	}
	title, text := a.conflictResolverOldText()
	if state.Old == nil || a.conflictResolverOldTitle != title || a.conflictResolverOldValue != text || a.conflictResolverPath != path {
		state.Old = editor.NewBuffer(text)
		state.Old.SetLanguage(editor.LanguageFor(path))
		a.conflictResolverOldTitle, a.conflictResolverOldValue, a.conflictResolverPath = title, text, path
	}
	state.New = result
	state.Layout = editor.DiffSplit
	state.Editable = editable
	state.Connectors = diffConnectors.Load()
	state.ExpandUnchanged = true
	state.Wrap = a.diffWrap
	state.KeepScrollbars = true
	state.ScrollPastEnd = editable
	state.Font = selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize, a.settings.BufferFontWeight)
	state.LineHeight = float32(a.settings.BufferLineHeight)
	return state, title
}

func (a *app) conflictResolverColumns(state *editor.DiffState, title, pane string) {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Padding(0, 8)).Children(func() {
			text := s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
			ui.Text(tr(title)).Style(text)
			ui.Spacer()
			ui.Text(tr("Result (Working Tree)")).Style(text)
		})
		a.followPanelTheme(&state.Theme, state.Refresh)
		a.keyboardPane(pane, editor.DiffView(state).Style(s.Grow(1))).Label(tr("Conflict resolver"))
	})
}
