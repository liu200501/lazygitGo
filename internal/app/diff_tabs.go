package app

import (
	"fmt"
	"path"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Diff tabs keep the files of a commit (or of the working tree) open beside one
// another above their diff. Clicking a file shows it in the one temporary
// ("preview") tab, in italics, which the next file replaces. A kept tab stays
// while others come and go, as in VS Code; double-clicking a tab keeps it or
// makes it the preview again, and double-clicking a file in the list keeps its
// tab. Tabs are not saved: they
// belong to what is on screen and start again with another commit.

const diffTabLimit = 20

type diffTab struct {
	// label is the file's path, which is what names a tab: the same file keeps
	// its tab as it moves between the staged and unstaged lists.
	label  string
	staged bool
	kept   bool
}

type diffTabDrag struct{ label string }

type diffTabsState struct {
	// scope names what the tabs belong to (a commit, the working tree…); a
	// different one starts from no tabs.
	scope string
	tabs  []diffTab
	// scroll is how far the strip is scrolled.
	scroll *ui.ScrollState
}

// diffFileSource is the list of files the page in front reads, cheaply: the
// tabs need to know the chosen file and how to choose another, not the whole
// list built afresh each frame.
type diffFileSource struct {
	scope   string
	count   int
	label   func(i int) string // "" for a row that is not a file
	staged  func(i int) bool
	current int
	choose  func(i int)
	// has says a file is still on the page even when no row lists it, as when a
	// folded folder hides it. Nil means the rows are the whole page.
	has func(label string) bool
	// pinned is the file the pane keeps showing while a folder row is the
	// chosen one: folding or opening a folder does not change the diff.
	pinned string
}

func (s diffFileSource) currentLabel() (string, bool) {
	if s.current >= 0 && s.current < s.count {
		if label := s.label(s.current); label != "" {
			return label, true
		}
	}
	return s.pinned, s.pinned != ""
}

// indexOf finds the row of a file, preferring the staged side when the file is
// listed on both, as the Changes list does.
func (s diffFileSource) indexOf(label string, staged bool) int {
	found := -1
	for i := 0; i < s.count; i++ {
		if s.label(i) != label {
			continue
		}
		if s.staged == nil || s.staged(i) == staged {
			return i
		}
		if found < 0 {
			found = i
		}
	}
	return found
}

// diffFileSource reads the files of the page the diff belongs to.
func (a *app) diffFileSource() (diffFileSource, bool) {
	// The push dialog lies over whatever page is behind it.
	if a.pushReview.open {
		d := &a.pushReview.detail
		return diffFileSource{
			scope: "push\x00" + d.filesHash, count: len(d.files),
			label:   func(i int) string { return d.files[i].Path },
			current: d.selected,
			choose:  func(i int) { d.selected = i },
		}, true
	}
	if a.fileHistoryOpen {
		if a.fileHistorySelected < 0 || a.fileHistorySelected >= len(a.fileHistoryCommits) {
			return diffFileSource{}, false
		}
		commit := a.fileHistoryCommits[a.fileHistorySelected]
		return diffFileSource{
			scope: "file-history\x00" + commit.Hash, count: len(a.fileHistoryFiles),
			label:   func(i int) string { return a.fileHistoryFiles[i].Path },
			current: a.fileHistorySelectedFile,
			choose: func(i int) {
				a.fileHistorySelectedFile = i
				a.loadFileHistoryDiff(commit, a.fileHistoryFiles[i], false)
			},
		}, true
	}
	switch a.workspaceTab {
	case sectionChanges:
		return diffFileSource{
			scope: "changes", count: len(a.changeRows),
			label: func(i int) string {
				if row := a.changeRows[i]; row.isFile() {
					return row.file.Path
				}
				return ""
			},
			staged:  func(i int) bool { return a.changeRows[i].staged },
			current: a.selectedFile,
			choose:  func(i int) { a.selectedFile = i },
			// Folding a folder takes its files off the list, not off the
			// working tree: their tabs stay.
			has:    a.stillChanged,
			pinned: a.pinnedDetailPath(),
		}, true
	case sectionWorktrees:
		state := &a.worktreeChanges
		scope := "worktree"
		if a.selectedWorktree >= 0 && a.selectedWorktree < len(a.snapshot.Worktrees) {
			scope += "\x00" + a.snapshot.Worktrees[a.selectedWorktree].Path
		}
		if commit, ok := a.chosenWorktreeCommit(); ok {
			scope += "\x00" + commit.Hash
		}
		return diffFileSource{
			scope: scope, count: len(state.files),
			label:   func(i int) string { return state.files[i].Path },
			current: state.selected,
			choose:  func(i int) { state.selected = i },
		}, true
	case sectionHistory, sectionGraph, sectionTags, sectionReflog:
		scope := "commit"
		if commit, _, ok := a.fullscreenCommitDetail(); ok {
			scope += "\x00" + commit.Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.commitFiles),
			label:   func(i int) string { return a.commitFiles[i].Path },
			current: a.selectedCommitFile,
			choose:  func(i int) { a.selectedCommitFile = i },
		}, true
	case sectionBranches:
		scope := "branch-commit"
		if a.selectedBranchCommit >= 0 && a.selectedBranchCommit < len(a.branchCommits) {
			scope += "\x00" + a.branchCommits[a.selectedBranchCommit].Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.branchCommitFiles),
			label:   func(i int) string { return a.branchCommitFiles[i].Path },
			current: a.selectedBranchCommitFile,
			choose:  func(i int) { a.selectedBranchCommitFile = i },
		}, true
	case sectionCompare:
		if a.compareEffectiveTab() != compareTabFiles {
			state := &a.compare.commits
			scope := "compare-commit"
			if commit, ok := a.compareCommitsSelected(); ok {
				scope += "\x00" + commit.Hash
			}
			return diffFileSource{
				scope: scope, count: len(state.files),
				label:   func(i int) string { return state.files[i].Path },
				current: state.selectedFile,
				choose:  func(i int) { state.selectedFile = i },
			}, true
		}
		return diffFileSource{
			scope: "compare\x00" + a.compare.from + "\x00" + a.compare.to, count: len(a.compare.files),
			label:   func(i int) string { return a.compare.files[i].Path },
			current: a.compare.selected,
			choose:  func(i int) { a.selectCompareSource(i) },
		}, true
	case sectionJournal:
		v := &a.journal
		return diffFileSource{
			scope: "journal\x00" + journalCommitHash(v.previewOf), count: len(v.files),
			label:   func(i int) string { return v.files[i].Path },
			current: v.selected,
			choose:  func(i int) { v.selected = i },
			// The filter takes files off the list, not out of the entry.
			has: func(label string) bool { _, ok := a.journalFileNamed(label); return ok },
		}, true
	case sectionStash:
		scope := "stash"
		if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) {
			scope += "\x00" + a.snapshot.Stashes[a.selectedStash].Hash
		}
		return diffFileSource{
			scope: scope, count: len(a.stashFiles),
			label:   func(i int) string { return a.stashFiles[i].Path },
			current: a.selectedStashFile,
			choose:  func(i int) { a.selectedStashFile = i },
		}, true
	}
	return diffFileSource{}, false
}

func (s *diffTabsState) index(label string) int {
	return slices.IndexFunc(s.tabs, func(t diffTab) bool { return t.label == label })
}

// sync follows the page: a file that went away loses its tab, and the chosen
// file has one. The chosen file takes the temporary tab's place when it has
// none yet; with every tab kept it opens a new one.
func (s *diffTabsState) sync(src diffFileSource) {
	if s.scope != src.scope {
		s.scope, s.tabs = src.scope, nil
	}
	if len(s.tabs) > 0 {
		present := make(map[string]bool, len(s.tabs))
		wanted := make(map[string]bool, len(s.tabs))
		for _, t := range s.tabs {
			wanted[t.label] = true
		}
		for i := 0; i < src.count && len(present) < len(wanted); i++ {
			if label := src.label(i); label != "" && wanted[label] {
				present[label] = true
			}
		}
		if src.has != nil {
			for label := range wanted {
				if !present[label] && src.has(label) {
					present[label] = true
				}
			}
		}
		s.tabs = slices.DeleteFunc(s.tabs, func(t diffTab) bool { return !present[t.label] })
	}
	label, ok := src.currentLabel()
	if !ok {
		return
	}
	onFileRow := src.current >= 0 && src.current < src.count && src.label(src.current) != ""
	staged := onFileRow && src.staged != nil && src.staged(src.current)
	if i := s.index(label); i >= 0 {
		// While a folder row is chosen the tab keeps the side it already had.
		if onFileRow {
			s.tabs[i].staged = staged
		}
		return
	}
	tab := diffTab{label: label, staged: staged}
	if preview := slices.IndexFunc(s.tabs, func(t diffTab) bool { return !t.kept }); preview >= 0 {
		s.tabs[preview] = tab
		return
	}
	s.tabs = append(s.tabs, tab)
	for len(s.tabs) > diffTabLimit {
		// The oldest tab that is not the one on screen goes.
		drop := 0
		if s.tabs[drop].label == label {
			drop = 1
		}
		s.tabs = slices.Delete(s.tabs, drop, drop+1)
	}
}

// setKept keeps a tab, or makes it the temporary one again. It stays where it
// is.
func (s *diffTabsState) setKept(label string, kept bool) {
	i := s.index(label)
	if i < 0 || s.tabs[i].kept == kept {
		return
	}
	s.tabs[i].kept = kept
	if kept {
		return
	}
	// Only one tab is temporary, as a second would never be replaced: the one
	// there was closes.
	for j := range s.tabs {
		if j != i && !s.tabs[j].kept {
			s.tabs = slices.Delete(s.tabs, j, j+1)
			break
		}
	}
}

// move puts the dragged tab where the target is.
func (s *diffTabsState) move(from, to string) {
	i, j := s.index(from), s.index(to)
	if i < 0 || j < 0 || i == j {
		return
	}
	tab := s.tabs[i]
	s.tabs = slices.Delete(s.tabs, i, i+1)
	s.tabs = slices.Insert(s.tabs, j, tab)
}

// close removes tabs by what the menu asked for. A bulk close is an explicit
// request, so it closes kept tabs too; the file on screen keeps a temporary
// tab, as the strip always shows it.
func (s *diffTabsState) close(kind, label string) {
	keep := func(i int, t diffTab) bool {
		at := s.index(label)
		switch kind {
		case "one":
			return t.label != label
		case "others":
			return t.label == label
		case "right":
			return i <= at
		default: // all
			return false
		}
	}
	kept := make([]diffTab, 0, len(s.tabs))
	for i, t := range s.tabs {
		if keep(i, t) {
			kept = append(kept, t)
		}
	}
	s.tabs = kept
}

// keepDiffTabOnDoubleClick keeps the file's diff tab when its row is double
// clicked. It only observes the input: a pointer handler would take the press
// from the list, which then could not choose the row. An element observes with
// one function, so what else the row watches for comes in also.
func (a *app) keepDiffTabOnDoubleClick(row ui.Element, path string, also ...func(ui.InputEvent)) {
	row.ObserveInput(safeEvent(func(event ui.InputEvent) {
		for _, observe := range also {
			observe(event)
		}
		if event.Kind != ui.InputPointerDown || event.Button != 0 || event.Clicks != 2 {
			return
		}
		if src, ok := a.diffFileSource(); ok {
			a.diffTabs.sync(src)
		}
		a.diffTabs.setKept(path, true)
		redraw()
	}))
}

// setDiffTabKept is setKept for a tab of the page in front. A file with unsaved
// text stays kept.
func (a *app) setDiffTabKept(label string, kept bool) {
	if !kept && a.diffTabHeld(label) {
		return
	}
	a.diffTabs.setKept(label, kept)
	redraw()
}

// diffTabHeld says a tab cannot be released: replacing it would hide text that
// is not saved.
func (a *app) diffTabHeld(label string) bool {
	return a.workspaceTab == sectionChanges && a.unsavedFile(label)
}

// toggleDiffTabOnDoubleClick keeps or releases a tab that is double clicked.
func (a *app) toggleDiffTabOnDoubleClick(tab ui.Element, label string) {
	tab.ObserveInput(safeEvent(func(event ui.InputEvent) {
		if event.Kind != ui.InputPointerDown || event.Button != 0 || event.Clicks != 2 {
			return
		}
		if i := a.diffTabs.index(label); i >= 0 {
			a.setDiffTabKept(label, !a.diffTabs.tabs[i].kept)
		}
	}))
}

// diffTabNames gives each tab its file name, with the folder added where two
// open tabs share a name.
func diffTabNames(tabs []diffTab) []string {
	count := map[string]int{}
	for _, t := range tabs {
		count[path.Base(t.label)]++
	}
	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = path.Base(t.label)
		if count[names[i]] > 1 {
			if dir := path.Base(path.Dir(t.label)); dir != "." && dir != "/" {
				names[i] += " · " + dir
			}
		}
	}
	return names
}

// diffTabsVisible says a strip names the file above the diff in a pane, so the
// pane need not print the file's path again.
func (a *app) diffTabsVisible() bool {
	if a.diffFullscreen || a.settings.HideDiffTabs {
		return false
	}
	src, ok := a.diffFileSource()
	return ok && src.count > 0
}

// diffTabStrip is the strip in a pane. While the diff is shown over the whole
// window, the strip in front (zen mode's) is the one that exists.
func (a *app) diffTabStrip() { a.diffTabStripWith(nil) }

// diffTabStripWith adds a control at the strip's right end, where a pane puts
// its expand button rather than spend a row of its own on it. The strip shows
// and hides itself: make it once above the diff.
func (a *app) diffTabStripWith(trailing func()) {
	ui.Show(liveBool(func() bool { return !a.diffFullscreen }), func() {
		a.drawDiffTabStripWith(trailing)
	})
}

// diffTabStripInCorner is diffTabStripWith for a strip at the top of a card
// padded by inset: it reaches the card's edges, the first tab in its corner.
func (a *app) diffTabStripInCorner(inset float32, trailing func()) {
	ui.Show(liveBool(func() bool { return !a.diffFullscreen }), func() {
		a.drawDiffTabStripWith(trailing, inset)
	})
}

// drawDiffTabStrip draws the open files above a diff. It draws nothing for a
// page with no files.
func (a *app) drawDiffTabStrip() { a.drawDiffTabStripWith(nil) }

// shownDiffTabs follows the page's files and returns what the strip shows, as
// one comparable value: "" when it shows nothing.
func (a *app) shownDiffTabs() string {
	src, ok := a.diffFileSource()
	// Turned off, the panes go without; a diff over the whole window keeps
	// the strip, which carries its file's name and its close button.
	if !ok || src.count == 0 || a.settings.HideDiffTabs && !a.diffFullscreen {
		return ""
	}
	// Nothing to show, as when a filter lists no file, has no tabs over it.
	// The Changes page chooses rows, folders among them, and keeps its own.
	if a.workspaceTab != sectionChanges && src.current < 0 {
		return ""
	}
	st := &a.diffTabs
	st.sync(src)
	if len(st.tabs) == 0 {
		return ""
	}
	var shown strings.Builder
	shown.WriteString(src.scope)
	for _, tab := range st.tabs {
		fmt.Fprintf(&shown, "\x00%s\x00%t%t", tab.label, tab.staged, tab.kept)
	}
	return shown.String()
}

func (a *app) drawDiffTabStripWith(trailing func(), corner ...float32) {
	ui.DynamicOn(func() string { trackUI(); return a.shownDiffTabs() }, func(shown string) {
		if shown != "" {
			a.diffTabStripBody(trailing, corner...)
		}
	})
}

// diffTabStripBody makes the strip of the tabs there are now.
// corner, when given, is the padding of the card whose top the strip is at.
func (a *app) diffTabStripBody(trailing func(), corner ...float32) {
	st := &a.diffTabs
	tabs := slices.Clone(st.tabs)
	names := diffTabNames(tabs)
	// The tabs and the line under them are one unit: a pane that spaces its
	// children apart must not put its own gap between them.
	strip := ui.Column().Style(s.Width(s.Fill), s.Gap(0), s.NoShrink(true)).Role(ui.RoleGroup).Label(tr("Open diffs"))
	flush := len(corner) > 0
	if flush {
		strip.Style(s.Margin(-corner[0], -corner[0], 0, -corner[0]), s.Width(s.Auto), s.Align(s.Stretch))
	}
	strip.Children(func() {
		row := ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(6))
		// The control at the right end stands off the edge of the pane, or of
		// the window.
		if trailing != nil {
			row.Style(s.Padding(0, 8, 0, 0))
		}
		// At its card's top the strip rounds as the card does; further down, as
		// its tabs do.
		paintTabStripRounded(row, func(t *ui.Theme) float32 {
			if flush {
				return chromeRadius(t.Radius + 3)
			}
			return chromeRadius(tabRadius)
		})
		a.keyboardBar("tabs", row, func() {
			tabScroller(&st.scroll).Style(s.Overflow(s.ScrollX), s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0)).Children(func() {
				selected := bindFunc(func() int {
					src, ok := a.diffFileSource()
					if !ok {
						return 0
					}
					current, _ := src.currentLabel()
					return max(st.index(current), 0)
				}, func(index int) {
					// The arrows chose a tab: show its file.
					if index >= 0 && index < len(tabs) {
						a.showDiffTab(tabs[index])
					}
				})
				parts := ui.TabsBase(selected)
				parts.List.Style(s.Direction(s.Horizontal), s.Gap(0), s.Padding(0, tabFoot, 0, 0))
				made := make([]ui.Element, len(tabs))
				parts.List.Children(func() {
					for index, tab := range tabs {
						made[index] = parts.Tab()
						a.diffTabView(made[index], index, selected, tab, names[index], flush)
						a.blameTabView(index, selected, tab)
					}
				})
				revealChosenTab(selected, made)
			})
			if trailing != nil {
				// Halfway up the tabs beside it.
				ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Height(diffTabHeight)).Children(trailing)
			}
		})
	})
}

// showDiffTab shows the file of a tab, unless it is on screen already.
func (a *app) showDiffTab(tab diffTab) {
	src, ok := a.diffFileSource()
	if !ok {
		return
	}
	if current, _ := src.currentLabel(); current == tab.label {
		return
	}
	i := src.indexOf(tab.label, tab.staged)
	if i < 0 && src.scope == "changes" && src.has != nil && src.has(tab.label) {
		// A folded folder hides the file: open the folders above it.
		a.openChangeAncestors(tab.label, tab.staged)
		if src, ok = a.diffFileSource(); ok {
			i = src.indexOf(tab.label, tab.staged)
		}
	}
	if i < 0 && a.workspaceTab == sectionJournal && src.has != nil && src.has(tab.label) {
		// The journal's filter hides the file: show every file again.
		a.journal.show = journalEveryFile
		a.listJournalFiles(tab.label)
		return
	}
	if i >= 0 {
		src.choose(i)
	}
}

// stillChanged says a path is among the working tree's changes, whichever of
// the list's rows are folded away.
func (a *app) stillChanged(path string) bool {
	if a.changedPaths == nil || a.changedPathsSeq != a.snapshotSeq || len(a.changedPaths) == 0 && len(a.snapshot.Files) > 0 {
		a.changedPaths = make(map[string]bool, len(a.snapshot.Files))
		for _, file := range a.snapshot.Files {
			a.changedPaths[file.Path] = true
		}
		a.changedPathsSeq = a.snapshotSeq
	}
	return a.changedPaths[path]
}

// openChangeAncestors unfolds the folders above a changed file, in the section
// that lists it, so its row is there to choose.
func (a *app) openChangeAncestors(file string, staged bool) {
	row := changeRow{staged: staged}
	for directory := path.Dir(file); directory != "." && directory != "/"; directory = path.Dir(directory) {
		delete(a.fileTreeCollapsed, fileTreeCollapseKey(row.treeScope(), directory))
	}
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
}

// diffTabHeight is a tab's height, the same as an editor tab's: the close
// button's 26 and the padding around it, kept when a lone tab has no button.
const diffTabHeight = 35

func (a *app) diffTabView(tab ui.Element, index int, selected *ui.Signal[int], shown diffTab, name string, flush bool) {
	label, staged, kept := shown.label, shown.staged, shown.kept
	closeTab := func() {
		if src, ok := a.diffFileSource(); ok {
			a.closeDiffTab(src, "one", label, staged)
		}
	}
	over := ui.NewSignal(false)
	tab.Label(tr("Diff tab") + " " + label)
	// A lone tab has no close button to stand off its right edge.
	end := float32(4)
	if len(a.diffTabs.tabs) <= 1 {
		end = 10
	}
	tab.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true), s.Gap(6), s.MinHeight(diffTabHeight),
		tabPadding(index == 0, 4, end, 5, 10),
		s.Dynamic(func() s.Attr {
			trackUI()
			face := stripTabFace(selected.Get() == index && !a.blameTabShown)
			if over.Get() {
				return s.Of(face, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			return face
		}))
	var atCorner func() bool
	if flush {
		atCorner = func() bool { return true }
	}
	drawShapedTab(tab, index == 0, func() bool { return selected.Get() == index && !a.blameTabShown }, atCorner)
	barTab(tab)
	// This takes the place of the tabs' own click handler, so it chooses the
	// file itself.
	tab.OnClick(handler(func() {
		a.blameTabShown = false
		a.showDiffTab(shown)
	}))
	tab.Drag(diffTabDrag{label: label})
	tab.OnDragOver(safeEvent2(func(dragged diffTabDrag, is bool) { over.Set(is && dragged.label != label) }))
	tab.OnDrop(safeEvent2(func(dragged diffTabDrag, _ ui.Point) {
		a.diffTabs.move(dragged.label, label)
		redraw()
	}))
	a.toggleDiffTabOnDoubleClick(tab, label)
	services := currentServices()
	tab.PopoverMenu(safeEvent(func(m *ui.Menu) { a.diffTabMenu(m, label, services) }))
	hint := "Preview tab. Double-click to keep it open."
	if kept {
		hint = "Kept tab. Double-click to make it a preview again."
	}
	richTooltip(tab, richTip{Title: name, Body: tr(hint), Mono: []string{label}, Font: a.settings.BufferFont})
	tab.Children(func() {
		fileTypeMark(label, 12, nil)
		title := ui.Text(name).Style(s.SingleLine(true), s.MaxWidth(180))
		if !kept {
			title.Style(s.Italic(true))
		}
		dirty := live(func() bool { return a.workspaceTab == sectionChanges && a.unsavedFile(label) })
		dot := func() {
			ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Text)).Label(tr("Unsaved changes"))
		}
		if len(a.diffTabs.tabs) <= 1 {
			// The only tab is not closed: the file on screen would just open
			// another, so it has no button to offer. A middle click still
			// closes it, as it leaves the zen view.
			ui.Show(dirty, dot)
			onMiddleClick(nil, closeTab, tab)
			return
		}
		closeButton := tabCloseButton().Label(tr("Close") + " " + label).Tooltip(tr("Close tab")).
			OnClick(handler(closeTab)).Style(tabCloseFace())
		hovered := ui.NewSignal(false)
		closeButton.OnHover(safeEvent(hovered.Set))
		closeButton.Children(func() {
			ui.DynamicOn(live(func() bool { return dirty() && !hovered.Get() }), func(marked bool) {
				if marked {
					dot()
					return
				}
				ui.Icon(closeIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
		onMiddleClick(nil, closeTab, tab, closeButton)
	})
}

// closeDiffTab closes tabs; when the one on screen goes, a neighbour's file is
// shown in its place.
func (a *app) closeDiffTab(src diffFileSource, kind, label string, staged bool) {
	if a.workspaceTab == sectionChanges {
		// Closing a file with unsaved text asks first.
		closing := &diffTabsState{tabs: slices.Clone(a.diffTabs.tabs)}
		closing.close(kind, label)
		var edited, unsaved []string
		for _, tab := range a.diffTabs.tabs {
			if closing.index(tab.label) >= 0 {
				continue
			}
			if a.diffEdit.on[tab.label] || a.unsavedFile(tab.label) {
				edited = append(edited, tab.label)
			}
			if a.unsavedFile(tab.label) {
				unsaved = append(unsaved, tab.label)
			}
		}
		finish := func() {
			for _, path := range edited {
				a.revertUnsavedFile(path)
				delete(a.diffEdit.on, path)
			}
			a.dropDiffTabs(src, kind, label, staged)
		}
		if len(unsaved) > 0 {
			a.confirmCodeChanges(unsaved, finish)
			return
		}
		finish()
		return
	}
	a.dropDiffTabs(src, kind, label, staged)
}

func (a *app) dropDiffTabs(src diffFileSource, kind, label string, staged bool) {
	st := &a.diffTabs
	current, _ := src.currentLabel()
	before := slices.Clone(st.tabs)
	at := st.index(label)
	st.close(kind, label)
	if a.diffFullscreen && (kind == "all" || len(st.tabs) == 0) {
		// Nothing is left open to read, so the full-window view has no purpose.
		a.closeDiffFullscreen()
		return
	}
	if st.index(current) >= 0 || len(st.tabs) == 0 {
		return
	}
	// The file on screen lost its tab: show the nearest tab that is left.
	neighbour := st.tabs[len(st.tabs)-1]
	for i := at; i >= 0 && i < len(before); i++ {
		if j := st.index(before[i].label); j >= 0 {
			neighbour = st.tabs[j]
			break
		}
	}
	if i := src.indexOf(neighbour.label, neighbour.staged); i >= 0 {
		src.choose(i)
	}
}

func (a *app) diffTabMenu(m *ui.Menu, label string, services uiServices) {
	st := &a.diffTabs
	src, _ := a.diffFileSource()
	index := st.index(label)
	staged := index >= 0 && st.tabs[index].staged
	m.Item(tr("Close Tab")).OnClick(handler(func() {
		a.closeDiffTab(src, "one", label, staged)
	}))
	m.Item(tr("Close Other Tabs")).Disabled(len(st.tabs) <= 1).OnClick(handler(func() {
		a.closeDiffTab(src, "others", label, staged)
	}))
	m.Item(tr("Close Tabs to the Right")).Disabled(index < 0 || index >= len(st.tabs)-1).OnClick(handler(func() {
		a.closeDiffTab(src, "right", label, staged)
	}))
	m.Item(tr("Close All Tabs")).OnClick(handler(func() {
		a.closeDiffTab(src, "all", label, staged)
	}))
	m.Separator()
	a.openInEditorItems(m, label)
	m.Separator()
	m.Item(tr("Copy relative path")).OnClick(handler(func() {
		a.notifyCopied(services, "relative path", label)
	}))
}

// blameTabView is the Blame tab of the file whose diff tab is on screen, drawn
// beside that tab as its peer: the file's tab shows the diff, this one the
// file's blame.
func (a *app) blameTabView(index int, selected *ui.Signal[int], shown diffTab) {
	label := shown.label
	ui.Show(liveBool(func() bool {
		if a.blameTabPath != label || selected.Get() != index || !a.blameTabDocumentLive() {
			return false
		}
		source, ok := a.diffFileSource()
		return ok && source.scope == a.blameTabScope
	}), func() {
		name := "Blame-" + path.Base(label)
		// Rebuilt as the tab is chosen or not, so its face is always the one of
		// the file tabs beside it: the pane's color while it is the one shown.
		ui.DynamicOn(liveBool(func() bool { return a.blameTabShown }), func(chosen bool) {
			row := ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Gap(4), s.MinHeight(diffTabHeight),
				tabPadding(false, 1, 4, 2, 8), stripTabFace(chosen)).
				Role(ui.RoleTab).Checked(chosen).Label(tr("Blame tab") + " " + label)
			drawShapedTab(row, false, func() bool { return chosen }, nil)
			row.Children(func() {
				pick := navButtonBase().Label(name).Tooltip(trf("The blame of %s", label)).
					Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))
				pick.OnClick(handler(func() { a.blameTabShown = true }))
				pick.Children(func() {
					ui.Icon(blameIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(name).Style(s.SingleLine(true), s.MaxWidth(200))
				})
				closeButton := tabCloseButton().Label(tr("Close blame")).Tooltip(tr("Close blame")).
					OnClick(handler(a.closeBlameTab)).Style(tabCloseFace())
				closeButton.Children(func() {
					ui.Icon(closeIcon).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		})
	})
}

// pinnedDetailPath is the file the detail pane keeps showing while a folder
// row is chosen, "" when a file row is, or nothing is kept.
func (a *app) pinnedDetailPath() string {
	onFolder := a.selectedFile >= 0 && a.selectedFile < len(a.changeRows) && a.changeRows[a.selectedFile].isDirectory()
	if !onFolder && !(a.detailHidden && a.selectedFile < 0) {
		return ""
	}
	if change, ok := a.detailChange(); ok {
		return change.file.Path
	}
	return ""
}
