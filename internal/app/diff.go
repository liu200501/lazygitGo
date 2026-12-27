package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"sync/atomic"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// diffExpansionLines is how many unchanged lines a click on a separator's
// arrow or its "N unmodified lines" text reveals, as GitHub's does, so a long
// collapsed stretch opens a little at a time. Shift opens all of it.
const diffExpansionLines = 50

// buildDiffState turns a diff into the editor's viewer state, laid out the
// way the diff toggles choose: unified or side by side, and long lines
// wrapped or scrolled sideways.
func buildDiffState(layout editor.DiffLayout, wrap bool, file repository.File, diff repository.Diff, options repository.DiffOptions) (*editor.DiffState, error) {
	state := &editor.DiffState{
		BracketColors: true, Layout: layout,
		ContextLines:   options.ContextLines,
		ExpansionLines: diffExpansionLines,
		Wrap:           wrap,
		Inline:         editor.DiffInlineWordAlt,
		Connectors:     diffConnectors.Load(),
		// The find bar starts with what is selected, not what the caret
		// happens to sit on.
		NoCaretFind: true,
	}
	if diff.Patch != "" {
		patches, err := editor.ParsePatch(diff.Patch)
		if err != nil {
			return nil, fmt.Errorf("parse file diff: %w", err)
		}
		if len(patches) == 0 {
			// A submodule entry or a bare mode change has a line of text from Git
			// but no hunk to draw: that is not a failure, only nothing to show.
			return nil, nil
		}
		// Git prints no lines of a binary change, so there is no viewer for
		// it; the pane says there is no text to show instead of drawing an
		// empty one.
		if patches[0].Binary {
			return nil, nil
		}
		// shown is the patch whose lines are counted as the viewer counts them.
		shown := patches[0]
		if full, ok := singleFilePatch(diff.Whole); ok {
			// With both files at hand the unchanged lines fold into bars that
			// expand them. The viewer takes 0 to mean its usual three.
			if options.ContextLines == 0 {
				state.ContextLines = -1
			}
			oldText, newText := patchTexts(full)
			if err := state.SetPatchFiles(patches[0], oldText, newText); err != nil {
				return nil, fmt.Errorf("show file diff: %w", err)
			}
			shown = full
		} else {
			state.SetPatch(patches[0])
			notePartialDiffLines(state, patches[0])
		}
		// The notes are always worked out and kept on the state, so the toolbar
		// button can show or hide them at once; they draw only while it is on.
		state.Annotations = movedLineAnnotations(shown)
		noteUnrevealedDiff(state, shown)
		if diffMovedLines.Load() && len(state.Annotations) > 0 {
			state.RenderAnnotation = renderMovedLine
		}
	} else {
		state.Old = editor.NewBuffer(diff.OldText)
		state.New = editor.NewBuffer(diff.NewText)
	}

	language := editor.LanguageFor(file.Path)
	state.Old.SetLanguage(language)
	state.New.SetLanguage(language)
	if diffFoldFunctions.Load() {
		foldDiffFunctions(state)
	}
	return state, nil
}

// diffLayout is how every diff viewer lays its two texts out: side by side
// when the layout toggle is on, unified otherwise.
func (a *app) diffLayout() editor.DiffLayout {
	if a.diffSplit {
		return editor.DiffSplit
	}
	return editor.DiffUnified
}

// toggleDiffLayout switches every diff on screen between unified and side by
// side, and the diffs read from now on stay with it.
func (a *app) toggleDiffLayout() {
	a.diffSplit = !a.diffSplit
	a.settings.DiffSplit = a.diffSplit
	a.applyDiffOptions()
	a.saveSettings()
}

// diffConnectors is whether side-by-side diffs draw bands joining each
// change on the old side to the new; diff states read it as they are built.
var diffConnectors atomic.Bool

// diffMovedLines is whether diffs annotate lines that moved within the file.
// It is off by default; Settings turns it on, and diffs built from then on
// carry the notes.
var diffMovedLines atomic.Bool

// The bands show by default, until the settings say otherwise.
func init() { diffConnectors.Store(true) }

// toggleDiffConnectors turns the connecting bands between the sides of a
// side-by-side diff on or off, and the diffs read from now on stay with it.
func (a *app) toggleDiffConnectors() {
	on := !diffConnectors.Load()
	diffConnectors.Store(on)
	a.settings.DiffConnectorsOff = !on
	a.applyDiffOptions()
	a.saveSettings()
}

// toggleDiffMovedLines shows or hides the "Moved to line N" notes under lines
// that moved within a file, on every diff on screen and on those opened later.
func (a *app) toggleDiffMovedLines() {
	on := !diffMovedLines.Load()
	diffMovedLines.Store(on)
	a.settings.ShowMovedLines = on
	a.applyDiffOptions()
	a.saveSettings()
}

// diffMovedLinesButton is the icon beside the fold-by-function toggle that shows or hides
// the moved-line notes; filled while they show. They are off by default.
func (a *app) diffMovedLinesButton() {
	on := func() bool { return diffMovedLines.Load() }
	button := toggleIconButton("Toggle moved-line notes", func() string {
		if on() {
			return "Hide the moved-line notes"
		}
		return "Mark lines that moved within the file (if any)"
	}, on, a.toggleDiffMovedLines)
	button.Children(func() {
		ui.Icon(diffMovedLinesIcon).Style(s.FontSize(14))
	})
}

// toggleIconButton is a diff toolbar toggle: filled with the accent while on
// says so, plain otherwise. tooltip, in English, is read again after every
// change. The caller makes its icon.
func toggleIconButton(label string, tooltip func() string, on func() bool, run func()) ui.Element {
	button := compactIconButton(navButton(""))
	button.Label(tr(label)).Tooltip(live(func() string { return tr(tooltip()) })).OnClick(handler(run))
	active := liveBool(on)
	button.Style(selectedButtonLook(active))
	return button
}

// diffConnectorsButton is the icon beside the layout toggle that shows or
// hides the bands of a side-by-side diff; filled while they show.
func (a *app) diffConnectorsButton() {
	on := func() bool { return diffConnectors.Load() }
	button := toggleIconButton("Toggle diff connectors", func() string {
		if on() {
			return "Hide connecting bands between the sides"
		}
		return "Show connecting bands between the sides"
	}, on, a.toggleDiffConnectors)
	button.Children(func() {
		ui.Icon(diffConnectorsIcon).Style(s.FontSize(14))
	})
}

// toggleDiffWrap switches every diff on screen between wrapping long lines
// and scrolling them sideways, and the diffs read from now on stay with it.
func (a *app) toggleDiffWrap() {
	a.diffWrap = !a.diffWrap
	a.settings.DiffWrap = a.diffWrap
	a.settings.DiffWrapConfigured = true
	a.applyDiffOptions()
	a.saveSettings()
}

// selectedBufferFont leaves the family empty for System, so MyGo uses the
// platform's monospaced family. Size and line spacing stay independent of the
// interface theme's font size and layout spacing.
func selectedBufferFont(family string, fontSize float64, weight int) editor.Font {
	family = strings.TrimSpace(family)
	if family == "System" {
		family = ""
	}
	return editor.Font{Family: family, Size: float32(fontSize), Weight: weight}
}

// applyBufferFonts updates buffers already on screen as well as those a later
// pane chooses. New states loaded in the background receive the same setting
// on the frame that publishes them.
func (a *app) applyBufferFonts() {
	font := selectedBufferFont(a.settings.BufferFont, a.settings.BufferFontSize, a.settings.BufferFontWeight)
	diffFont := selectedBufferFont(a.settings.DiffFont, a.settings.DiffFontSize, a.settings.DiffFontWeight)
	diffLineHeight := float32(a.settings.DiffLineHeight)
	lineHeight := float32(a.settings.BufferLineHeight)
	for _, state := range a.liveDiffs() {
		// The conflict resolver edits code, so it follows the buffers' size.
		want, wantHeight := diffFont, diffLineHeight
		if state == a.conflictResolver {
			want, wantHeight = font, lineHeight
		}
		if state != nil && (state.Font != want || state.LineHeight != wantHeight) {
			state.Font = want
			state.LineHeight = wantHeight
			state.Refresh()
		}
	}
	states := []*editor.State{a.fileEditState, a.conflictView, a.blameState}
	states = append(states, a.conflictStageViews[:]...)
	for _, document := range a.code.documents {
		if document != nil {
			states = append(states, document.state)
		}
	}
	if a.conflictSides != nil {
		states = append(states, a.conflictSides.view)
	}
	for _, state := range states {
		if state != nil && (state.Font != font || state.LineHeight != lineHeight) {
			state.Font = font
			state.LineHeight = lineHeight
			state.Refresh()
		}
	}
}

// applyDiffOptions gives every diff the app already holds the current layout
// and wrapping, so a toggle shows at once in the pane on screen.
func (a *app) applyDiffOptions() {
	for _, state := range a.liveDiffs() {
		if state != nil {
			before := state.Layout
			state.Layout = a.diffLayout()
			state.Wrap = a.diffWrap
			state.Connectors = diffConnectors.Load()
			if diffMovedLines.Load() && len(state.Annotations) > 0 {
				state.RenderAnnotation = renderMovedLine
			} else {
				state.RenderAnnotation = nil
			}
			// A viewer whose layout changed is made anew (hostDiffView).
			if state.Layout == before {
				state.Refresh()
			}
		}
	}
	// The markers of a conflicted file are not a diff, but they wrap with
	// them: the header's wrap control sits beside the review of the sides.
	if a.conflictView != nil {
		a.conflictView.SoftWrap = a.diffWrap
		a.conflictView.Refresh()
	}
}

// liveDiffs are the diff viewers the app keeps, one per section that shows a
// diff, plus the file-history drawer's.
func (a *app) liveDiffs() []*editor.DiffState {
	states := []*editor.DiffState{
		a.diffState,
		a.stashDiffState,
		a.journal.diff.state,
		a.commitDiffState,
		a.branchCommitDiffState,
		a.fileHistoryDiffState,
		a.worktreeChanges.diffState,
		a.conflictDiffState,
		a.conflictResolver,
		a.compare.diffState,
		a.compare.commits.diffState,
		a.changeRequests.diffState,
		a.lineHistory.diff,
		a.diffEdit.diff,
	}
	for _, entry := range a.changeRequests.diffCache {
		states = append(states, entry.state)
	}
	return states
}

// diffLayoutButton is the icon above a diff that toggles its layout. As the
// wrap toggle beside it, it shows the state on screen: the side-by-side icon,
// filled with the accent, while the diff is split, and the unified icon on a
// plain button otherwise. Its tooltip names the layout a click gives.
func (a *app) diffLayoutButton() {
	split := func() bool { return a.diffSplit }
	button := toggleIconButton("Toggle diff layout", func() string {
		if split() {
			return "Switch to unified diff"
		}
		return "Switch to side-by-side diff"
	}, split, a.toggleDiffLayout)
	button.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if split() {
				return diffSplitIcon
			}
			return diffUnifiedIcon
		})).Style(s.FontSize(14))
	})
	ui.Show(liveBool(split), a.diffConnectorsButton)
}

// diffWrapButton is the icon above a diff that toggles wrapping, for reading
// long lines without scrolling sideways. It sits beside the layout toggle and,
// as that one, shows the state on and the other state in its tooltip.
func (a *app) diffWrapButton() {
	wrapped := func() bool { return a.diffWrap }
	button := toggleIconButton("Toggle diff line wrapping", func() string {
		if wrapped() {
			return "Long lines are wrapped — click to scroll them sideways"
		}
		return "Long lines scroll sideways — click to wrap them"
	}, wrapped, a.toggleDiffWrap)
	button.Children(func() {
		ui.Icon(diffWrapIcon).Style(s.FontSize(14))
	})
	a.diffFoldFunctionsButton()
	a.diffMovedLinesButton()
}

// shownDiff is the diff a pane is showing, with what the full-window view
// calls it.
type shownDiff struct {
	title    string
	subtitle string
	// path is the file the diff changes, as the download names its file, and
	// patch is the diff itself, as it was read, for saving.
	path  string
	patch string
	state *editor.DiffState
	media *mediaReview
}

// activeDiff is the diff the active section shows, so the expand button and
// the full-window view follow the pane the user is looking at. It names the
// file even while the diff is being read, so the full-window header stays put
// as another file is chosen; state is nil until that read lands.
func (a *app) activeDiff() (shownDiff, bool) {
	if a.pushReview.open {
		d := &a.pushReview.detail
		if d.diffPath == "" {
			return shownDiff{}, false
		}
		commit, _ := a.pushChosen()
		return shownDiff{title: d.diffPath, subtitle: commit.Subject, path: d.diffPath,
			patch: d.diffPatch, state: d.diffState, media: d.diffMedia}, true
	}
	if a.fileHistoryOpen {
		if a.fileHistoryDiffPath == "" {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.fileHistoryDiffPath,
			subtitle: fileHistorySubtitle(a.fileHistoryCommits, a.fileHistoryFilesHash),
			path:     a.fileHistoryDiffPath,
			patch:    a.fileHistoryDiffPatch,
			state:    a.fileHistoryDiffState,
			media:    a.fileHistoryDiffMedia,
		}, true
	}
	switch a.workspaceTab {
	case sectionChanges:
		change, ok := a.detailChange()
		if !ok {
			return shownDiff{}, false
		}
		if change.file.HasMergeConflicts {
			// A conflicted file is reviewed as the two sides of its merge:
			// the current branch's version against the incoming one.
			if a.conflictDiffState == nil {
				return shownDiff{}, false
			}
			return shownDiff{
				title:    change.file.Path,
				subtitle: tr("Merge conflict"),
				path:     change.file.Path,
				patch:    a.conflictDiffPatch,
				state:    a.conflictDiffState,
			}, true
		}
		subtitle := trf("%s changes", tr(a.diffKind))
		if a.diffKind == "" {
			// The diff is still being read: say which side of the file
			// this is from the section it sits in.
			side := tr("Unstaged")
			if change.staged {
				side = tr("Staged")
			}
			subtitle = trf("%s changes", side)
		}
		return shownDiff{
			title:    change.file.Path,
			subtitle: subtitle,
			path:     change.file.Path,
			patch:    a.diffPatch,
			state:    a.diffState,
			media:    a.diffMedia,
		}, true
	case sectionHistory, sectionGraph, sectionTags:
		if a.commitDiffPath == "" {
			return shownDiff{}, false
		}
		subject := a.commitSubject(a.selectedCommit)
		if a.workspaceTab == sectionTags {
			if detail := a.tagDetails.detail; detail.Name != "" {
				subject = detail.Commit.Subject
			}
		}
		return shownDiff{
			title:    a.commitDiffPath,
			subtitle: subject,
			path:     a.commitDiffPath,
			patch:    a.commitDiffPatch,
			state:    a.commitDiffState,
			media:    a.commitDiffMedia,
		}, true
	case sectionReflog:
		// A reflog entry is a commit, shown with the History detail's own reads.
		if a.commitDiffPath == "" || a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.commitDiffPath,
			subtitle: a.snapshot.Reflog[a.selectedReflog].Subject,
			path:     a.commitDiffPath,
			patch:    a.commitDiffPatch,
			state:    a.commitDiffState,
			media:    a.commitDiffMedia,
		}, true
	case sectionWorktrees:
		state := &a.worktreeChanges
		if state.diffPath == "" || a.selectedWorktree < 0 || a.selectedWorktree >= len(a.snapshot.Worktrees) {
			return shownDiff{}, false
		}
		subtitle := a.snapshot.Worktrees[a.selectedWorktree].Name
		if commit, ok := a.chosenWorktreeCommit(); ok {
			subtitle = commit.Subject
		}
		return shownDiff{
			title:    state.diffPath,
			subtitle: subtitle,
			path:     state.diffPath,
			patch:    state.diffPatch,
			state:    state.diffState,
			media:    state.diffMedia,
		}, true
	case sectionBranches:
		if a.branchCommitDiffPath == "" {
			return shownDiff{}, false
		}
		subject := ""
		if a.selectedBranchCommit >= 0 && a.selectedBranchCommit < len(a.branchCommits) {
			subject = a.branchCommits[a.selectedBranchCommit].Subject
		}
		return shownDiff{
			title:    a.branchCommitDiffPath,
			subtitle: subject,
			path:     a.branchCommitDiffPath,
			patch:    a.branchCommitDiffPatch,
			state:    a.branchCommitDiffState,
			media:    a.branchCommitDiffMedia,
		}, true
	case sectionCompare:
		return a.compareShownDiff()
	case sectionJournal:
		entry, ok := a.journalEntry()
		diff := &a.journal.diff
		if !ok || diff.path == "" {
			return shownDiff{}, false
		}
		return shownDiff{title: diff.path, subtitle: entry.title, path: diff.path, patch: diff.patch, state: diff.state, media: diff.media}, true
	case sectionStash:
		if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) ||
			a.selectedStashFile < 0 || a.selectedStashFile >= len(a.stashFiles) {
			return shownDiff{}, false
		}
		return shownDiff{
			title:    a.snapshot.Stashes[a.selectedStash].Name,
			subtitle: a.stashFiles[a.selectedStashFile].Path,
			path:     a.stashFiles[a.selectedStashFile].Path,
			patch:    a.stashDiffPatch,
			state:    a.stashDiffState,
			media:    a.stashDiffMedia,
		}, true
	}
	return shownDiff{}, false
}

// activeDiffLoading reports whether the section on screen is still reading
// the diff the full-window view shows.
func (a *app) activeDiffLoading() bool {
	if a.pushReview.open {
		return a.pushReview.detail.diffLoading
	}
	if a.fileHistoryOpen {
		return a.fileHistoryDiffLoading
	}
	switch a.workspaceTab {
	case sectionChanges:
		return a.diffLoading
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		return a.commitDiffLoading
	case sectionWorktrees:
		return a.worktreeChanges.diffLoading
	case sectionBranches:
		return a.branchCommitDiffLoading
	case sectionStash:
		return a.stashDiffLoading
	case sectionJournal:
		return a.journal.diff.loading
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			return a.compare.commits.diffLoading
		}
		return a.compare.diffLoading
	}
	return false
}

// activeDiffError is why the section on screen has no diff to show, "" when
// the read has not failed.
func (a *app) activeDiffError() string {
	if a.pushReview.open {
		return a.pushReview.detail.diffError
	}
	if a.fileHistoryOpen {
		return a.fileHistoryDiffError
	}
	switch a.workspaceTab {
	case sectionChanges:
		return a.diffError
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		return a.commitDiffError
	case sectionWorktrees:
		return a.worktreeChanges.diffError
	case sectionBranches:
		return a.branchCommitDiffError
	case sectionStash:
		return a.stashDiffError
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			return a.compare.commits.diffError
		}
		return a.compare.diffError
	}
	return ""
}

func (a *app) commitSubject(index int) string {
	commits := a.visibleCommits()
	if index < 0 || index >= len(commits) {
		return ""
	}
	commit := commits[index]
	subject := commit.ShortHash
	if commit.Subject != "" {
		subject += " · " + commit.Subject
	}
	return subject
}

const (
	diffFullscreenDetailsMinHeight  = float32(60)
	diffFullscreenDetailsSplitInset = float32(2)
	diffRegionMinHeight             = float32(200 + diffTabHeight + 2) // 200 for the diff plus the tab strip above it
)

// openDiffFullscreen shows the active diff over the whole window, for reading
// a large change without the panes around it.
func (a *app) openDiffFullscreen() {
	if _, ok := a.activeDiff(); !ok {
		return
	}
	a.diffFullscreenDetailsHeight = diffFullscreenDetailsMinHeight
	scrollToTop(a.diffFullscreenDetailsScroll)
	scrollToTop(a.diffFullscreenMessageScroll)
	a.diffFullscreen = true
}

// expandDiffButton is the icon every diff header carries to review the diff
// full size; it is disabled while the pane shows no diff.
func (a *app) expandDiffButton() {
	a.maximizePaneButton()
}

// paneMaximize remembers what maximizing the details pane folded away, so the
// same panes come back when it is restored.
type paneMaximize struct {
	on      bool
	section int
	nav     bool // the sidebar was already collapsed
	list    bool // the section's list pane was already collapsed
	// commits is the Branches page's second list, the branch's commits, which
	// was already collapsed.
	commits bool
	// drawer is set when the file history drawer was open: then only the
	// drawer's own commit and file columns folded, and these two remember
	// whether each was already collapsed.
	drawer                     bool
	drawerCommits, drawerFiles bool
}

// paneMaximizes says which sections fold their list column away when the
// details pane is maximized; the others fold only the sidebar.
func paneMaximizes(section int) bool {
	switch section {
	case sectionChanges, sectionHistory, sectionGraph, sectionBranches, sectionStash, sectionTags,
		sectionReflog, sectionWorktrees, sectionJournal:
		return true
	}
	return false
}

// listPaneCollapsed is the flag that folds a section's list column: Changes
// keeps its own, as its list is the file list.
func (a *app) listPaneCollapsed(section int) *bool {
	if section == sectionChanges {
		return &a.filePaneCollapsed
	}
	return &a.workspacePaneCollapsed[section]
}

// toggleMaximizePane gives the details pane the whole content area by folding
// away the sidebar and the section's list column, and puts them back.
func (a *app) toggleMaximizePane() {
	m := &a.paneMax
	if m.on {
		a.restoreMaximizedPane()
		// What was remembered can itself be all shut, when the panes were folded by
		// hand before the button was pressed: then the button opens them.
		if a.sidePanesShut() {
			a.openSidePanes()
		}
		return
	}
	if a.sidePanesShut() {
		// Shut by hand, there is nothing left to maximize: the button opens them.
		a.openSidePanes()
		return
	}
	if a.fileHistoryOpen {
		// The drawer sits over the page: maximizing its diff folds the drawer's
		// own columns, and leaves the sidebar and the page's lists alone.
		*m = paneMaximize{on: true, section: a.workspaceTab, drawer: true,
			drawerCommits: a.fileHistoryCommitsCollapsed, drawerFiles: a.fileHistoryFilesCollapsed}
		a.fileHistoryCommitsCollapsed, a.fileHistoryFilesCollapsed = true, true
		return
	}
	*m = paneMaximize{on: true, section: a.workspaceTab, nav: a.navPaneCollapsed}
	a.navPaneCollapsed = true
	if paneMaximizes(a.workspaceTab) {
		flag := a.listPaneCollapsed(a.workspaceTab)
		m.list, *flag = *flag, true
	}
	if a.workspaceTab == sectionBranches {
		m.commits, a.branchCommitsCollapsed = a.branchCommitsCollapsed, true
	}
}

// sidePanesShut says every pane beside the details is folded away, whoever
// folded them: the maximize button's own press, or the user's by hand.
func (a *app) sidePanesShut() bool {
	if a.fileHistoryOpen {
		return a.fileHistoryCommitsCollapsed && a.fileHistoryFilesCollapsed
	}
	if !a.navPaneCollapsed {
		return false
	}
	if paneMaximizes(a.workspaceTab) && !*a.listPaneCollapsed(a.workspaceTab) {
		return false
	}
	return a.workspaceTab != sectionBranches || a.branchCommitsCollapsed
}

// openSidePanes unfolds them all.
func (a *app) openSidePanes() {
	if a.fileHistoryOpen {
		a.fileHistoryCommitsCollapsed, a.fileHistoryFilesCollapsed = false, false
		return
	}
	a.navPaneCollapsed = false
	if paneMaximizes(a.workspaceTab) {
		*a.listPaneCollapsed(a.workspaceTab) = false
	}
	if a.workspaceTab == sectionBranches {
		a.branchCommitsCollapsed = false
	}
}

func (a *app) restoreMaximizedPane() {
	m := &a.paneMax
	if !m.on {
		return
	}
	if m.drawer {
		a.fileHistoryCommitsCollapsed, a.fileHistoryFilesCollapsed = m.drawerCommits, m.drawerFiles
		*m = paneMaximize{}
		return
	}
	a.navPaneCollapsed = m.nav
	if paneMaximizes(m.section) {
		*a.listPaneCollapsed(m.section) = m.list
	}
	if m.section == sectionBranches {
		a.branchCommitsCollapsed = m.commits
	}
	*m = paneMaximize{}
}

func (a *app) maximizePaneButton() {
	window := ui.Current()
	// The button reads what the panes are, not only whether it shut them.
	on := func() bool { return a.paneMax.on || a.sidePanesShut() }
	button := compactIconButton(navButton(""))
	button.Label(live(func() string {
		if on() {
			return tr("Restore panel")
		}
		return tr("Maximize panel")
	})).Tooltip(live(func() string {
		if on() {
			return tr("Show the side panes again")
		}
		return tr("Give this panel the whole window")
	}))
	// The layout changes around the button, so the page may be made anew and
	// the focus would be lost with the old button: after a press, by keyboard
	// or pointer, the focus goes on to the button in its other state, where it
	// now sits, so it stays in the panel. A click leaves it without a ring.
	button.OnClick(handler(func() {
		a.paneMaxRefocus, a.paneMaxRing = true, a.keyboardFocusVisible
		// The click is answered here: the focus is not left to the stop
		// nearest the spot the button moved away from.
		a.clickPending = false
		a.toggleMaximizePane()
		// Runs after the page was made anew, if it was.
		window.Post(safeEvent0(func() { a.paneMaxRefocus = false }))
	}))
	button.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if on() {
				return narrowIcon
			}
			return widenIcon
		})).Style(s.FontSize(14))
	})
	if a.paneMaxRefocus {
		a.paneMaxRefocus = false
		ring := a.paneMaxRing
		window.Post(safeEvent0(func() {
			if !button.Valid() {
				return
			}
			if !ring {
				a.restoreQuietRing()
				button.FocusRing(false)
				a.quietStop = button
			}
			button.Focus()
			a.keyboardFocusVisible = ring
		}))
	}
}

// diffViewOptions draws the diff-wide controls on the row a pane shows above
// its diff: the layout and wrapping toggles and the expand control. Keeping
// them with the diff they change, instead of the window's top bar, puts them
// where the user looks while reading the diff.
func (a *app) diffViewOptions() {
	a.diffViewOptionsWith(nil, true)
}

// diffViewOptionsWith adds pane-specific controls before the ordinary diff
// actions and optionally includes their expand control. Commit details lead
// with the file/diff orientation switch; their resizable message/file panes
// use middle dividers instead of a maximize control.
func (a *app) diffViewOptionsWith(leading func(), includeExpand bool) {
	// Own the gap here rather than inheriting each pane's header spacing. Text
	// buttons keep their natural width, so translations never collide with the
	// fixed-width icon controls beside them.
	a.keyboardBar("options", ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)), func() {
		if leading != nil {
			leading()
		}
		a.diffWhitespaceButton()
		a.wholeFileButton()
		a.diffLayoutButton()
		a.diffWrapButton()
		a.exportDiffButton()
		if includeExpand {
			a.expandDiffButton()
		}
	})
}

// compareDiffControlsActive says the diff options on screen are Compare's own:
// its file diffs read with them. A commit chosen on the commit tabs is an
// ordinary commit diff, read with the options every other commit shares.
func (a *app) compareDiffControlsActive() bool {
	return a.workspaceTab == sectionCompare && !a.fileHistoryOpen && a.compareEffectiveTab() == compareTabFiles
}

// toggleDiffWhitespace changes the patch, rather than just its presentation.
// Compare owns independent options; every ordinary diff shares the others.
func (a *app) toggleDiffWhitespace() {
	if a.compareDiffControlsActive() {
		a.compare.options.IgnoreWhitespace = !a.compare.options.IgnoreWhitespace
		a.refreshAppliedCompare()
		return
	}
	a.diffOptions.IgnoreWhitespace = !a.diffOptions.IgnoreWhitespace
	a.reloadOrdinaryDiffs()
}

// cycleDiffContext keeps the control compact in six diff headers while
// offering the useful no-context, narrow, default and generous readings.
func (a *app) cycleDiffContext() {
	choices := []int{0, 1, 3, 5, 10}
	current := a.diffOptions.ContextLines
	if a.compareDiffControlsActive() {
		current = a.compare.options.ContextLines
	}
	next := 3
	for i, choice := range choices {
		if current == choice {
			next = choices[(i+1)%len(choices)]
			break
		}
	}
	// Choosing a number of lines is asking for that many again.
	whole := a.diffWholeFile
	a.diffWholeFile = false
	if a.compareDiffControlsActive() {
		if whole {
			a.reloadOrdinaryDiffs()
		}
		a.compare.options.ContextLines = next
		a.compare.context = fmt.Sprintf("%d", next)
		a.refreshAppliedCompare()
		return
	}
	a.diffOptions.ContextLines = next
	a.reloadOrdinaryDiffs()
}

func canonicalDiffOptions(options repository.DiffOptions) bool {
	return !options.IgnoreWhitespace && options.ContextLines == 3
}

// reloadOrdinaryDiffs drops only patches, never the file/commit lists around
// them. Existing identity checks and tokens reject every superseded response.
func (a *app) reloadOrdinaryDiffs() {
	a.lineSelectMode = false
	if change, ok := a.detailChange(); !ok || !change.file.HasMergeConflicts {
		a.beginDiff()
	}
	a.commitDiffHash, a.commitDiffPath = "", ""
	a.commitDiffPatch, a.commitDiffError = "", ""
	a.commitDiffState = nil
	a.commitDiffMedia = nil
	a.commitDiffLoading = false

	a.branchCommitToken++
	a.branchCommitDiffHash, a.branchCommitDiffPath = "", ""
	a.branchCommitDiffPatch, a.branchCommitDiffError = "", ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffLoading = false

	a.resetCompareCommitDiff()

	a.worktreeChanges.token++
	a.worktreeChanges.diffHash, a.worktreeChanges.diffPath, a.worktreeChanges.diffPatch = "", "", ""
	a.worktreeChanges.diffState, a.worktreeChanges.diffMedia = nil, nil
	a.worktreeChanges.diffLoading, a.worktreeChanges.diffError = false, ""

	a.dropPushDiff()
	a.dropJournalDiff()

	a.stashDiffHash, a.stashDiffPath = "", ""
	a.stashDiffPatch, a.stashDiffError = "", ""
	a.stashDiffState = nil
	a.stashDiffMedia = nil
	a.stashDiffLoading = false

	if a.fileHistoryOpen && a.fileHistorySelected >= 0 &&
		a.fileHistorySelected < len(a.fileHistoryCommits) &&
		a.fileHistorySelectedFile >= 0 && a.fileHistorySelectedFile < len(a.fileHistoryFiles) {
		a.loadFileHistoryDiff(a.fileHistoryCommits[a.fileHistorySelected],
			a.fileHistoryFiles[a.fileHistorySelectedFile], true)
	}
}

func (a *app) diffWhitespaceButton() {
	button := toggleIconButton("Toggle whitespace-only diff changes",
		func() string { return "Alt+W · Hide or show whitespace-only changes" },
		func() bool { return a.shownDiffOptions().IgnoreWhitespace }, a.toggleDiffWhitespace)
	button.Children(func() {
		ui.Icon(diffWhitespaceIcon).Style(s.FontSize(14))
	})
}

// shownDiffOptions are the options the diff controls on screen change.
func (a *app) shownDiffOptions() repository.DiffOptions {
	if a.compareDiffControlsActive() {
		return a.compare.options
	}
	return a.diffOptions
}

// fullscreenCommitDetail returns the selected commit and its existing
// detail state for the metadata pane above a commit's whole-window diff.
func (a *app) fullscreenCommitDetail() (repository.Commit, commitDetailViewState, bool) {
	if a.fileHistoryOpen {
		return repository.Commit{}, commitDetailViewState{}, false
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph, sectionReflog:
		commit, ok := a.selectedVisibleCommit()
		return commit, a.historyCommitDetailViewState(), ok
	case sectionTags:
		if detail := a.tagDetails.detail; detail.Name != "" {
			return detail.Commit, a.historyCommitDetailViewState(), true
		}
		return repository.Commit{}, commitDetailViewState{}, false
	case sectionBranches:
		if a.selectedBranchCommit < 0 || a.selectedBranchCommit >= len(a.branchCommits) {
			return repository.Commit{}, commitDetailViewState{}, false
		}
		return a.branchCommits[a.selectedBranchCommit], a.branchCommitDetailViewState(), true
	case sectionCompare:
		if commit, ok := a.compareCommitsSelected(); ok {
			return commit, a.compareCommitDetailViewState(), true
		}
		return repository.Commit{}, commitDetailViewState{}, false
	default:
		return repository.Commit{}, commitDetailViewState{}, false
	}
}

// diffFullscreenView draws the active diff over the workspace, with the way
// back at its top right and, beside the diff, the files it can switch between.
// Commit diffs also have a compact details card above a draggable middle
// divider; pulling it down reveals the shared metadata/Markdown renderer.
func (a *app) diffFullscreenView(overlayTopInset s.Attr) {
	const (
		closed = iota
		whole
		zen
	)
	ui.DynamicOn(func() int {
		trackUI()
		switch {
		case !a.diffFullscreen:
			return closed
		case a.diffZen:
			return zen
		}
		return whole
	}, func(mode int) {
		switch mode {
		case whole:
			ui.Overlay(func() { a.diffFullscreenPanel(overlayTopInset) })
		case zen:
			ui.Overlay(a.diffZenView)
		}
	})
}

// diffFullscreenPanel is the whole-window diff, while it is open.
func (a *app) diffFullscreenPanel(overlayTopInset s.Attr) {
	panel := ui.Column().Modal().Style(s.Position(s.Absolute), s.Left(0), overlayTopInset, s.Right(0), s.Bottom(0),
		s.Padding(islandGap/2), s.Gap(0), themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) }))
	modalEnterGrow(panel)
	a.registerTerminalModalShortcuts(panel)
	a.registerPaletteModalShortcuts(panel)
	if !a.settings.DisableShortcuts {
		panel.OnShortcut(0, ui.KeyF6, handler(func() { a.cycleKeyboardPane(1) }))
		panel.OnShortcut(ui.Shift, ui.KeyF6, handler(func() { a.cycleKeyboardPane(-1) }))
	}
	panel.OverlayShortcut(0, ui.KeyEscape, handler(a.closeDiffFullscreen))
	panel.Children(func() {
		a.headerViewWithID("fullscreen-toolbar")
		ui.DynamicOn(func() bool {
			trackUI()
			_, ok := a.activeDiff()
			_, _, hasDetails := a.fullscreenCommitDetail()
			return ok && hasDetails
		}, func(showCommitDetails bool) {
			if showCommitDetails {
				if a.diffFullscreenDetailsHeight < diffFullscreenDetailsMinHeight {
					a.diffFullscreenDetailsHeight = diffFullscreenDetailsMinHeight
				}
				paneSplitVerticalReserve(&a.diffFullscreenDetailsHeight, diffRegionMinHeight, diffFullscreenDetailsSplitInset, func() {
					ui.DynamicOn(func() bool {
						trackUI()
						return a.diffFullscreenDetailsHeight > diffFullscreenDetailsMinHeight+1
					}, func(expanded bool) { a.diffFullscreenHeader(true, expanded) })
				}, a.diffFullscreenBody).Style(s.Grow(1))
				return
			}
			a.diffFullscreenHeader(false, false)
			// The file actions sit in an island of their own rather than on
			// the drawer's bare backdrop, matching the island language
			// every other pane uses.
			ui.Show(liveBool(func() bool { return a.workspaceTab == sectionChanges }), a.diffFullscreenSelectionTools)
			a.diffFullscreenBody()
		})
	})
}

// diffFullscreenHeader is the card that names the file, with the diff's
// controls and, when asked, the commit's details under them.
func (a *app) diffFullscreenHeader(showCommitDetails, expanded bool) {
	target := func() shownDiff {
		shown, _ := a.activeDiff()
		return shown
	}
	card := ui.Column().Style(s.Gap(10), s.Padding(10, 14))
	if showCommitDetails {
		card.Style(s.Grow(1))
	}
	islandCard(card).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Icon(diffSplitIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					title := live(func() string { return target().title })
					ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(title)
					ui.Show(liveBool(func() bool { return target().path != "" }), func() {
						services := currentServices()
						flatIconButton("Copy file path", "Copy the file path", copyIcon, 14, 3, nil,
							func() { a.notifyCopied(services, "relative path", target().path) })
					})
				})
				subtitle := live(func() string { return target().subtitle })
				ui.Text(subtitle).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true)).
					Hidden(liveBool(func() bool { return target().subtitle == "" }))
			})
			ui.DynamicOn(func() bool { trackUI(); return a.compareDiffControlsActive() }, func(compare bool) {
				if compare {
					a.compareDiffViewOptions(true)
					return
				}
				a.diffWhitespaceButton()
				a.wholeFileButton()
				a.diffLayoutButton()
				a.diffWrapButton()
				a.exportDiffButton()
				iconButton("Restore diff view", "Restore diff view", shrinkIcon, nil, a.closeDiffFullscreen)
			})
		})
		if !expanded {
			return
		}
		scroll := lazyScroll(&a.diffFullscreenDetailsScroll)
		details := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Label(tr("Commit details"))
		details.TrackScroll(scroll)
		ui.Watch(func() bool { return scroll.MaxY() > 0 }, func(keep, _ bool) { details.KeepScrollbars(keep) })
		details.Children(func() {
			ui.DynamicOn(func() string {
				trackUI()
				commit, _, _ := a.fullscreenCommitDetail()
				return commit.Hash
			}, func(string) {
				_, state, ok := a.fullscreenCommitDetail()
				if !ok {
					return
				}
				a.commitDetailMetadataBody(func() (repository.Commit, bool) {
					commit, _, ok := a.fullscreenCommitDetail()
					return commit, ok
				}, state, lazyScroll(&a.diffFullscreenMessageScroll))
			})
		})
	})
}

// diffFullscreenSelectionTools are the hunk and line actions of the Changes
// section, above its whole-window diff.
func (a *app) diffFullscreenSelectionTools() {
	islandCard(ui.Column().Style(s.Padding(8, 10), s.Gap(4))).Children(func() {
		type tools struct{ available, hunks, lines bool }
		ui.DynamicOn(func() tools {
			trackUI()
			return tools{a.selectionToolsAvailable(), a.hunkMode, a.lineSelectionAvailable()}
		}, func(show tools) {
			if !show.available {
				return
			}
			if show.hunks {
				selectionToolGroup().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					a.hunkModeButton()
					a.hunkActionControls()
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(a.hunkModeButton)
			}
			if show.lines {
				a.syncLineSelection()
				a.lineSelectionControls(false)
			}
		})
	})
}

// diffFullscreenBody is what is under the header: the diff, beside the files
// it can switch between when there are any.
func (a *app) diffFullscreenBody() {
	const (
		nothing = iota
		alone
		withFiles
	)
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() int {
			trackUI()
			if _, ok := a.activeDiff(); !ok {
				return nothing
			}
			if len(a.fullscreenDiffFiles()) == 0 {
				return alone
			}
			return withFiles
		}, func(kind int) {
			switch kind {
			case nothing:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(tr("There is no diff to show.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			case alone:
				a.diffFullscreenDiff()
			default:
				a.diffFullscreenFilesView()
			}
		})
	})
}

// fullscreenFile is one row of the whole-window diff's file list: what the row
// shows and what choosing it does. id tells apart the same path on both sides
// of a file, which the Changes section lists twice.
type fullscreenFile struct {
	id       string
	label    string
	status   string
	previous string
	staged   bool
	current  bool
	choose   func()
}

// fullscreenDiffFiles are the files the whole-window diff can switch between:
// the ones the pane it reads lists, with the choice that shows each. Choosing
// a row moves that pane's own selection, so reading another file there and
// here is the same act.
func (a *app) fullscreenDiffFiles() []fullscreenFile {
	if a.fileHistoryOpen {
		if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
			return nil
		}
		commit := a.fileHistoryCommits[a.fileHistorySelected]
		files := make([]fullscreenFile, 0, len(a.fileHistoryFiles))
		for i, file := range a.fileHistoryFiles {
			files = append(files, fullscreenFile{
				id:       "file-history\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.fileHistorySelectedFile,
				choose: func() {
					a.fileHistorySelectedFile = i
					a.loadFileHistoryDiff(commit, file, false)
				},
			})
		}
		return files
	}
	switch a.workspaceTab {
	case sectionChanges:
		files := make([]fullscreenFile, 0, len(a.changeRows))
		for i, row := range a.changeRows {
			if !row.isFile() {
				continue
			}
			files = append(files, fullscreenFile{
				id:       row.sideKey() + "\x00" + row.file.Path,
				label:    row.file.Path,
				status:   row.file.Status,
				previous: row.file.PreviousPath,
				staged:   row.staged,
				current:  i == a.selectedFile,
				choose:   func() { a.selectedFile = i },
			})
		}
		return files
	case sectionWorktrees:
		state := &a.worktreeChanges
		files := make([]fullscreenFile, 0, len(state.files))
		for i, file := range state.files {
			files = append(files, fullscreenFile{
				id:       "worktree\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == state.selected,
				choose:   func() { state.selected = i },
			})
		}
		return files
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		files := make([]fullscreenFile, 0, len(a.commitFiles))
		for i, file := range a.commitFiles {
			files = append(files, fullscreenFile{
				id:      "commit\x00" + file.Path,
				label:   file.Path,
				status:  file.Status,
				current: i == a.selectedCommitFile,
				choose:  func() { a.selectedCommitFile = i },
			})
		}
		return files
	case sectionBranches:
		files := make([]fullscreenFile, 0, len(a.branchCommitFiles))
		for i, file := range a.branchCommitFiles {
			files = append(files, fullscreenFile{
				id:      "branch-commit\x00" + file.Path,
				label:   file.Path,
				status:  file.Status,
				current: i == a.selectedBranchCommitFile,
				choose:  func() { a.selectedBranchCommitFile = i },
			})
		}
		return files
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			state := &a.compare.commits
			files := make([]fullscreenFile, 0, len(state.files))
			for i, file := range state.files {
				files = append(files, fullscreenFile{
					id:      "compare-commit\x00" + file.Path,
					label:   file.Path,
					status:  file.Status,
					current: i == state.selectedFile,
					choose:  func() { state.selectedFile = i },
				})
			}
			return files
		}
		files := make([]fullscreenFile, 0, len(a.compare.files))
		for i, file := range a.compare.files {
			files = append(files, fullscreenFile{
				id:       "compare\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.compare.selected,
				choose:   func() { a.selectCompareSource(i) },
			})
		}
		return files
	case sectionJournal:
		files := make([]fullscreenFile, 0, len(a.journal.files))
		for i, file := range a.journal.files {
			files = append(files, fullscreenFile{
				id:      "journal\x00" + file.Path,
				label:   file.Path,
				status:  file.Status,
				current: i == a.journal.selected,
				choose:  func() { a.journal.selected = i },
			})
		}
		return files
	case sectionStash:
		files := make([]fullscreenFile, 0, len(a.stashFiles))
		for i, file := range a.stashFiles {
			files = append(files, fullscreenFile{
				id:       "stash\x00" + file.Path,
				label:    file.Path,
				status:   file.Status,
				previous: file.PreviousPath,
				current:  i == a.selectedStashFile,
				choose:   func() { a.selectedStashFile = i },
			})
		}
		return files
	}
	return nil
}

// diffFullscreenFilesView draws the whole-window diff beside the files it
// reads: the pane's files on the left, the diff on the right, and a line
// between them the user drags to give one more room than the other.
func (a *app) diffFullscreenFilesView() {
	// The rows are what the list compares, so they leave out the closure that
	// chooses a file, which is looked up as it is used.
	type fileRow struct {
		id, label, status, previous string
		staged                      bool
	}
	var files []fullscreenFile
	matching := func() []fullscreenFile {
		all := a.fullscreenDiffFiles()
		query := strings.ToLower(a.fullscreenFileFinderQuery())
		if query == "" {
			return all
		}
		kept := make([]fullscreenFile, 0, len(all))
		for _, file := range all {
			if strings.Contains(strings.ToLower(file.label+"\n"+file.previous), query) {
				kept = append(kept, file)
			}
		}
		return kept
	}
	items := func() []fileRow {
		files = matching()
		a.diffFullscreenRows = files
		// The list's choice follows the file the diff shows, so the accent
		// marks the one being read.
		a.diffFullscreenFile = -1
		rows := make([]fileRow, len(files))
		for i, file := range files {
			rows[i] = fileRow{file.id, file.label, file.status, file.previous, file.staged}
			if file.current {
				a.diffFullscreenFile = i
			}
		}
		return rows
	}
	// The keys move the list too, and the row they land on is the file to read.
	a.diffFullscreenFileList.Chosen = func(row int) {
		if row >= 0 && row < len(files) {
			files[row].choose()
		}
	}
	collapsiblePaneSplit(&a.diffFullscreenFilesWidth, &a.diffFullscreenFilesCollapsed,
		"Expand changed files", func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10))).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(folderIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Changed files")).Style(s.FontWeight(s.Bold))
					pillBadge(live(func() string { return fmt.Sprintf("%d", len(a.fullscreenDiffFiles())) }))
					ui.Spacer()
					a.fullscreenFileFinderButton()
					paneCollapseButton(&a.diffFullscreenFilesCollapsed, "Collapse changed files")
				})
				a.fullscreenFileFinderRow(func() int { return len(matching()) },
					func() int { return len(a.fullscreenDiffFiles()) })
				ui.Show(liveBool(func() bool { return len(matching()) == 0 && len(a.fullscreenDiffFiles()) > 0 }), func() {
					listSearchEmpty("No files match this filter")
				}, func() {
					a.keyboardList(&a.diffFullscreenFileList, items, func(row fileRow) string { return row.id },
						func(file fileRow, row ui.ListRow) {
							ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 8)).Children(func() {
								secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
								fileTypeMark(file.label, 13, row.Selected)
								ui.Text(file.label).Style(s.Grow(1), s.SingleLine(true), s.MinWidth(0)).Tooltip(file.label)
								switch {
								case file.staged:
									ui.Text(tr("Staged")).Style(secondary, smallText(1))
								case file.previous != "":
									ui.Text("← "+file.previous).Style(secondary, smallText(1), s.SingleLine(true))
								}
								statusSlot(statusLetter(file.status), themed(func(t *ui.Theme) s.Attr {
									if row.Selected() {
										return statusLetterOnHighlight(statusLetter(file.status))
									}
									return s.TextColor(diffFileStyle(t, file.status))
								}))
							})
						}).Style(s.Grow(1), s.MinHeight(0))
				})
			})
		}, func() {
			islandCard(ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10))).Children(a.diffFullscreenDiff)
		})
}

// diffFullscreenDiff is the body of the whole-window diff: the file, the
// spinner of a read still running, why the read failed, or the word that there
// is no text.
func (a *app) diffFullscreenDiff() {
	type body struct {
		state   *editor.DiffState
		media   *mediaReview
		path    string
		loading bool
		fault   string
	}
	ui.DynamicOn(func() body {
		trackUI()
		target, _ := a.activeDiff()
		switch {
		case target.state != nil:
			return body{state: target.state}
		case target.media != nil:
			return body{media: target.media, path: target.path}
		case a.activeDiffLoading():
			return body{loading: true}
		}
		return body{fault: a.activeDiffError()}
	}, func(show body) {
		switch {
		case show.state != nil:
			// Scroll bars of a diff appear only while the pointer is over it, which
			// leaves a whole-window diff of thousands of lines with no sign of its
			// length or position. Keep them showing here.
			show.state.KeepScrollbars = true
			show.state.Refresh()
			a.keyboardDiffViewerWithID(show.state, "fullscreen-diff")
		case show.media != nil:
			mediaReviewView(show.media, show.path)
		case show.loading:
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label(tr("Loading diff"))
				ui.Text(tr("Loading diff…")).Style(s.TextColor(s.Palette.TextMuted))
			})
		case show.fault != "":
			ui.Text(show.fault).Style(s.TextColor(s.Palette.Danger)).Selectable()
		default:
			// In the middle of the pane, as the in-window view puts it.
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(tr("There is no diff to show.")).Style(s.TextColor(s.Palette.TextMuted))
			})
		}
	})
}

func (a *app) closeDiffFullscreen() {
	a.diffFullscreen = false
	a.diffZen = false
}

// openDiffZen opens the diff the pane shows as a focused modal, for reading it
// with nothing else on screen.
func (a *app) openDiffZen() {
	if _, ok := a.activeDiff(); !ok {
		return
	}
	a.openDiffFullscreen()
	a.diffZen = true
	// The file list starts folded; the icon at the tabs' left opens it.
	a.diffZenFiles = false
	a.closeFullscreenFileFinder()
}

// zenInToolbar is true on Changes, where the zen button sits in the bar beside
// the file arrows: floating over the diff it would cover the hunk's buttons.
func (a *app) zenInToolbar() bool { return a.workspaceTab == sectionChanges }

// diffZenButton floats at the top right of an in-pane diff, above its content
// and clear of its scrollbar, so one click enters zen mode.
func (a *app) diffZenButton() {
	button := navButtonBase().Label(tr("Zen mode")).Tooltip(tr("Read this diff on its own in a large window")).
		OnClick(handler(a.openDiffZen))
	button.Style(s.Position(s.Absolute), s.Top(6), s.Right(18), iconButtonSize(), classicBevel(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Of(s.Radius(t.Radius), s.Background(t.Surface.Alpha(0.88))) }))
	button.Children(func() {
		ui.Icon(zenIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
	})
}

// diffZenView is the zen modal: a large panel with the diff alone and the X
// that closes it at its top right.
func (a *app) diffZenView() {
	bar := ui.Current().TitleBar()
	// Zen mode takes the whole window: no margin, so no backdrop shows
	// around the diff.
	back := ui.Column().Modal().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(s.Palette.Background))
	modalEnterGrow(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeDiffFullscreen))
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Zen mode")).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Gap(6), s.Background(s.Palette.Background))
		hasFiles := func() bool {
			src, found := a.diffFileSource()
			return found && src.count > 0
		}
		panel.Children(func() {
			// The tabs name the file, so the close button rides at their right
			// end; with no files there is no strip and the button has a row.
			closeButton := func() {
				iconButton("Close zen mode", "Escape", closeIcon, nil, a.closeDiffFullscreen)
			}
			ui.Show(liveBool(hasFiles), func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6), s.NoShrink(true)).Children(func() {
					// Zen mode covers the title bar, but on macOS AppKit still
					// draws its traffic lights above it: the top row starts
					// clear of them, as the title bar's own row does.
					if systemWindowControls {
						ui.Box().Style(s.NoShrink(true), s.Dynamic(func() s.Attr { return s.Width(max(bar.Get().Left-8, 0)) }))
					}
					// Halfway up the tabs beside it, as the close button is.
					ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Height(diffTabHeight)).Children(a.diffZenFilesToggle)
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						a.drawDiffTabStripWith(closeButton)
					})
				})
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.NoShrink(true), s.Padding(0, 8, 0, 0)).Children(closeButton)
				ui.Divider()
			})
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Gap(6), s.Align(s.Stretch)).Children(func() {
				ui.Show(liveBool(func() bool { return a.diffZenFiles && hasFiles() }), func() {
					a.diffZenFileList()
					ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border), s.NoShrink(true))
				})
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0)).Children(func() {
					ui.Show(liveBool(func() bool {
						_, ok := a.activeDiff()
						return ok
					}), a.diffFullscreenDiff)
				})
			})
		})
	})
}

// diffEditorTheme tunes what a changed line is tinted with under the high
// contrast themes, whose grounds are pure black and pure white. The toolkit
// tints a line by mixing a fifth of the added or deleted color into the ground:
// on black that is too dark to see with the usual colors, so the dark one gets
// brighter greens and reds and its lines show clearly; on white the usual
// colors are vivid enough to be heavy, so the light one takes them halfway to
// the ground. Other themes keep the defaults.
func (a *app) diffEditorTheme() *editor.Theme {
	// The window of the page: this also runs as the app's state changes,
	// where no window is current.
	if a.keyWindow == nil {
		return a.diffTheme
	}
	dark := a.settings.Theme == "High Contrast"
	// configure is re-evaluated by keyboardDiffViewerBody's uiRevision Watch;
	// it must not make the viewer's construction depend on Window.Theme too.
	theme := ui.Untrack(a.keyWindow.Theme)
	highContrast := dark || a.settings.Theme == "High Contrast Light"
	if _, profile := themeProfiles[a.settings.Theme]; profile || !highContrast && theme.Dark {
		return a.syntaxTheme()
	}
	syntax := a.syntaxTheme()
	key := a.settings.Theme + fmt.Sprint(theme.Background) + fmt.Sprintf("%p", syntax)
	if a.diffTheme != nil && a.diffThemeFor == key {
		return a.diffTheme
	}
	var added, deleted, modified s.Color
	if !highContrast {
		// The editor tints a changed line with a small share of these colors, so
		// the toolkit's bright light-theme greens and reds all but vanish on a
		// pale page. Deeper hues keep the same share clearly visible.
		added, deleted, modified = s.Hex("#118c3f"), s.Hex("#d01d33"), s.Hex("#0a6fd6")
	} else if dark {
		added, deleted, modified = s.Hex("#6dffa8"), s.Hex("#ff8a8a"), s.Hex("#9fe0ff")
	} else {
		base := editor.DefaultTheme(theme)
		toward := func(color s.Color) s.Color { return theme.Background.Mix(color, 0.5) }
		added, deleted, modified = toward(base.Added), toward(base.Deleted), toward(base.Modified)
	}
	a.diffThemeFor = key
	a.diffTheme = &editor.Theme{Added: added, Deleted: deleted, Modified: modified}
	if syntax != nil {
		a.diffTheme.Tokens = syntax.Tokens
	}
	if dark {
		// Changed lines are the page mixed with a fixed share of the change color,
		// so on pure black they stay almost black. A page one step above black
		// lifts every tint, connector and gutter while text keeps full contrast.
		a.diffTheme.Background = s.Hex("#161616")
	}
	return a.diffTheme
}

// diffZenFilesToggle is the icon at the left of zen mode's tab strip that opens
// and closes the list of the page's files beside the diff.
func (a *app) diffZenFilesToggle() {
	open := func() bool { return a.diffZenFiles }
	button := paneToggle(navButtonBase()).Label(live(func() string {
		if open() {
			return tr("Hide files")
		}
		return tr("Show files")
	})).Tooltip(live(func() string {
		if open() {
			return tr("Hide the list of files")
		}
		return tr("Show the list of files on the left")
	})).OnClick(handler(func() { a.diffZenFiles = !a.diffZenFiles }))
	button.Style(s.NoShrink(true), s.Margin(5, 0, 0, 0))
	button.Children(func() {
		ui.Icon(live(func() *ui.SVG {
			if open() {
				return paneExpandedIcon
			}
			return paneCollapsedIcon
		})).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
	})
}

// zenTreeMemo keeps the tree rows of the file list beside a diff while the
// paths, the folds and the layout stay as they were, so a frame of scrolling
// the diff does not build the tree again.
type zenTreeMemo struct {
	scope     string
	sum       uint64
	count     int
	mode      bool
	collapsed uint64
	rows      []fileTreeRow
	valid     bool
}

func (m *zenTreeMemo) get(a *app, scope string, paths []string) []fileTreeRow {
	h := fnv.New64a()
	for _, p := range paths {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	sum, collapsed := h.Sum64(), collapsedSignature(a.fileTreeCollapsed)
	if m.valid && m.scope == scope && m.sum == sum && m.count == len(paths) && m.mode == a.fileTreeMode && m.collapsed == collapsed {
		return m.rows
	}
	*m = zenTreeMemo{scope: scope, sum: sum, count: len(paths), mode: a.fileTreeMode, collapsed: collapsed,
		rows: a.fileTreeRows(scope, paths), valid: true}
	return m.rows
}

// diffZenFileList lists the files of the page the diff belongs to as the same
// folder tree the Commit files pane draws; choosing a file shows its diff, as
// choosing its tab does.
func (a *app) diffZenFileList() {
	// A row is made again only when what it shows changes, so it carries the
	// fold and the counts it draws.
	type zenRow struct {
		fileTreeRow
		scope           string
		origin          int
		file            repository.CommitFile
		counted, folded bool
	}
	// list reads the page's files as they are now.
	type listed struct {
		src          diffFileSource
		scope, title string
		paths        []string
		origin       []int
		total        int
		files        []repository.CommitFile
	}
	list := func() listed {
		src, ok := a.diffFileSource()
		if !ok {
			return listed{title: "Files"}
		}
		out := listed{src: src, scope: "zen\x00" + src.scope, title: "Files"}
		for i := 0; i < src.count; i++ {
			if src.label(i) != "" {
				out.total++
			}
		}
		// The finder narrows the list by path, as in the Commit files pane.
		for _, i := range filteredSourceRows(src.count, a.fullscreenFileFinderQuery(), src.label) {
			if label := src.label(i); label != "" {
				out.paths = append(out.paths, label)
				out.origin = append(out.origin, i)
			}
		}
		// A commit's files carry their line counts and status, as the Commit
		// files pane shows them.
		if _, state, ok := a.fullscreenCommitDetail(); ok && state.files != nil && len(*state.files) == src.count {
			out.files, out.title = *state.files, "Commit files"
		}
		return out
	}
	items := func() []zenRow {
		now := list()
		tree := a.diffZenTreeMemo.get(a, now.scope, now.paths)
		rows := make([]zenRow, len(tree))
		for i, item := range tree {
			rows[i] = zenRow{fileTreeRow: item, scope: now.scope, origin: -1}
			if item.isDirectory() {
				rows[i].folded = a.fileTreeCollapsed[fileTreeCollapseKey(now.scope, item.path)]
				continue
			}
			source := now.origin[item.source]
			rows[i].origin = source
			if now.files != nil {
				rows[i].file, rows[i].counted = now.files[source], true
			}
		}
		return rows
	}
	title := live(func() string { return tr(list().title) })
	ui.Column().Style(s.Width(300), s.NoShrink(true), s.Height(s.Fill), s.Gap(6), s.Padding(4, 6, 0, 2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Icon(folderIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(title).Style(s.FontWeight(s.Bold))
			pillBadge(live(func() string { return fmt.Sprintf("%d", list().total) }))
			ui.Spacer()
			a.fullscreenFileFinderButton()
			a.fileTreeModeButton()
		})
		a.fullscreenFileFinderRow(func() int { return len(list().paths) }, func() int { return list().total })
		// Only the rows in view are built: a commit of hundreds of files would
		// otherwise lay out every row.
		key := func(row zenRow) string {
			if row.isDirectory() {
				return "d\x00" + row.scope + "\x00" + row.path
			}
			return "f\x00" + row.scope + "\x00" + row.path + "\x00" + fmt.Sprint(row.origin)
		}
		appList(&a.diffZenFileTree, items, key, func(item zenRow, _ ui.ListRow) {
			if item.isDirectory() {
				a.fileTreeDirectoryRow(item.scope, item.fileTreeRow, false, foldOnly)
				return
			}
			selected := liveBool(func() bool {
				src, ok := a.diffFileSource()
				return ok && src.current == item.origin
			})
			row := navButtonBase().Label(item.path)
			row.Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
				s.Padding(6, 8, 6, float32(8+treeIndentStep*item.depth)),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
				s.Dynamic(func() s.Attr {
					if selected() {
						return s.Background(onFill())
					}
					return s.Hover(s.Background(s.Palette.SurfaceHover))
				}))
			row.OnClick(handler(func() {
				if src, ok := a.diffFileSource(); ok && item.origin < src.count {
					src.choose(item.origin)
				}
			}))
			// As in the other file lists, a double click keeps the tab.
			a.keepDiffTabOnDoubleClick(row, item.path)
			row.Children(func() {
				fileTypeMark(item.path, 13, selected)
				ui.Text(item.name).Style(s.Grow(1), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0),
					s.Dynamic(func() s.Attr {
						if selected() {
							return s.TextColor(s.Palette.AccentText)
						}
						return s.Attr{}
					})).Tooltip(item.path)
				if item.counted {
					ui.DynamicOn(selected, func(on bool) {
						commitFileDiffStat(item.file, on)
						statusSlot(statusLetter(item.file.Status), themed(func(t *ui.Theme) s.Attr {
							if on {
								return statusLetterOnHighlight(statusLetter(item.file.Status))
							}
							return s.TextColor(fileStatusColor(t, item.file.Status))
						}))
					})
				}
			})
		}).Label(title).Style(s.Grow(1), s.MinHeight(0))
	})
}

// diffViewers counts the viewers a diff state is mounted in, which is never
// more than one: the editor keeps its view in the state.
var diffViewers = map[*editor.DiffState]int{}

// hostDiffView is the box a diff's viewer lives in. mount makes the viewer
// (editor.DiffView and what goes with it) while wanted says so (nil is
// always) and no other box holds the state; a box that has to wait mounts once
// the other lets go, and the viewer is made anew when the layout turns between
// unified and side by side, which editor.DiffView fixes as it is made.
//
// Every editor.DiffView of a state the app keeps must be made through it (or
// through keyboardDiffViewer, which does): a page, the whole-window view and
// zen mode all show the same state.
func (a *app) hostDiffView(state *editor.DiffState, wanted func() bool, mount func()) ui.Element {
	window := ui.Current()
	host := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0))
	want := func() bool { return wanted == nil || wanted() }
	layout := func() editor.DiffLayout {
		a.fitDiffLayoutToWidth(state)
		return state.Layout
	}
	ui.Untrack(layout)
	shown := ui.NewSignal(ui.Untrack(want) && diffViewers[state] == 0)
	show := func() {
		if ui.Untrack(want) && diffViewers[state] == 0 {
			shown.Set(true)
		}
	}
	ui.Watch(func() bool { trackUI(); return want() }, func(v, _ bool) {
		if !v {
			shown.Set(false)
		}
	})
	ui.Watch(func() editor.DiffLayout { trackUI(); return layout() }, func(_, _ editor.DiffLayout) { shown.Set(false) })
	// The viewer builds its separator bars once, in the colors of the theme it
	// mounted under, so a new theme mounts it again rather than leaving them
	// in the old ones.
	ui.Watch(window.Theme, func(_, _ *ui.Theme) { shown.Set(false) })
	ui.Watch(func() bool { trackUI(); return a.effectBehindCode() }, func(_, _ bool) { shown.Set(false) })
	// Mounting waits for the next turn, after whatever else held the state
	// has been taken down.
	ui.Watch(func() bool { trackUI(); return !shown.Get() && want() && diffViewers[state] == 0 }, func(v, _ bool) {
		if v {
			window.Post(safeEvent0(show))
		}
	})
	if !ui.Untrack(shown.Get) {
		window.Post(safeEvent0(show))
	}
	host.Children(func() {
		ui.Show(shown, func() {
			diffViewers[state]++
			ui.OnCleanup(safeEvent0(func() {
				if diffViewers[state]--; diffViewers[state] <= 0 {
					delete(diffViewers, state)
				}
				window.Post(safeEvent0(redraw))
			}))
			mount()
		})
	})
	return host
}
