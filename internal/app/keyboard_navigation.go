package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type keyboardPane struct {
	id     string
	handle *ui.Element
	seq    int
}

// keyboardPane makes e a pane: a region the arrows and Tab move between.
func (a *app) keyboardPane(id string, e ui.Element) ui.Element {
	return a.keyboardPaneRing(id, e, true)
}

// keyboardPaneRing is keyboardPane; ring says whether the pane draws its own
// focus outline, which a bar leaves to its buttons.
func (a *app) keyboardPaneRing(id string, e ui.Element, ring bool) ui.Element {
	return a.addPane(&paneEntry{id: id}, e, ring)
}

func (a *app) addPane(entry *paneEntry, e ui.Element, ring bool) ui.Element {
	id := entry.id
	handle := &e
	entry.el = handle
	a.paneEntries = append(a.paneEntries, entry)
	if a.keyboardHandles == nil {
		a.keyboardHandles = map[string]*ui.Element{}
	}
	a.keyboardHandles[id] = handle
	ui.OnCleanup(safeEvent0(func() {
		a.paneEntries = slices.DeleteFunc(a.paneEntries, func(p *paneEntry) bool { return p == entry })
		if a.keyboardHandles[id] == handle {
			delete(a.keyboardHandles, id)
		}
	}))
	// FocusWithin also reports pointer focus. Track the modality separately.
	e.FocusRing(false).ObserveInput(safeEvent(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			a.keyboardFocusVisible, a.lastInputPointer = true, false
		case ui.InputPointerDown:
			a.keyboardFocusVisible, a.lastInputPointer = false, true
		}
	}))
	if ring {
		e.DrawOver(safeDraw(func(p *ui.Painter, r ui.Rect) {
			if a.keyboardFocusVisible && e.FocusWithin() && (entry.framed == nil || !entry.framed()) {
				p.Border(r, p.Theme().Accent.Alpha(0.8), 1, 4)
			}
		}))
	}
	return e
}

// focusPane gives the pane the keyboard, now if it is on screen and else once
// it is (afterKeyboardFrame).
func (a *app) focusPane(id string) {
	a.showCommitTabOf(id)
	a.keyboardFocus = id
	a.focusPendingPane(false)
}

// focusPaneInPlace is focusPane without scrolling the pane into view.
func (a *app) focusPaneInPlace(id string) {
	a.focusOptions = []ui.FocusOptions{{PreventScroll: true}}
	defer func() { a.focusOptions = nil }()
	a.focusPane(id)
}

// focusPendingPane focuses the pane asked for. After a frame has drawn the page
// (settled), a pane that is not there and not loading is given up for the
// page's first one.
func (a *app) focusPendingPane(settled bool) {
	target := a.keyboardFocus
	if target == "" {
		return
	}
	focus := func(id string) bool {
		// Every column has an editor; the focused column's is the one meant.
		if id == "code-editor" && a.code.columnCount() > 1 {
			element, ok := a.code.editors[a.code.id]
			if !ok || !element.Valid() {
				return false
			}
			element.Focus(a.focusOptions...)
			return element.FocusWithin()
		}
		for _, p := range a.visibleKeyboardPanes() {
			if p.id == id && p.handle != nil {
				p.handle.Focus(a.focusOptions...)
				return p.handle.FocusWithin()
			}
		}
		return false
	}
	if focus(target) {
		a.keyboardFocus = ""
		return
	}
	if !settled || a.keyboardPanesLoading() {
		return
	}
	a.keyboardFocus = ""
	if !a.diffFullscreen && !a.branchFullscreen {
		focus(a.primaryKeyboardPane())
	}
}

func (a *app) keyboardListID(s *listState) string {
	switch s {
	case &a.navList:
		return "sidebar"
	case &a.fileList:
		return "changes"
	case &a.stagedList:
		return "staged"
	case &a.mergeList:
		return "conflicts"
	case &a.commitList:
		return "commits"
	case &a.commitFileList:
		return "commit-files"
	case &a.commitTree.list:
		return "commit-tree"
	case &a.branchList:
		return "branches"
	case &a.branchCommitList:
		return "branch-commits"
	case &a.branchCommitFileList:
		return "branch-files"
	case &a.remoteList:
		return "remotes"
	case &a.remoteBranches, &a.branchRemoteList:
		return "remote-branches"
	case &a.stashList:
		return "stashes"
	case &a.stashFileList:
		return "stash-files"
	case &a.journal.fileList:
		return "journal-files"
	case &a.tagList:
		return "tags"
	case &a.worktreeList:
		return "worktrees"
	case &a.worktreeCommits.list:
		return "worktree-commits"
	case &a.worktreeChanges.fileList:
		return "worktree-files"
	case &a.submoduleList:
		return "submodules"
	case &a.reflogList:
		return "reflog"
	case &a.journal.list:
		return "journal"
	case &a.code.list:
		return "code-files"
	case &a.code.searchList:
		return "code-results"
	case &a.fileHistoryList:
		return "file-history"
	case &a.fileHistoryFileList:
		return "file-history-files"
	case &a.compare.list:
		return "comparison-files"
	case &a.compare.commits.list:
		return "comparison-commits"
	case &a.compare.commits.fileList:
		return "comparison-commit-files"
	case &a.diffFullscreenFileList:
		return "fullscreen-files"
	case &a.actions.list:
		return "actions"
	case &a.releases.list:
		return "releases"
	}
	if id := a.operationList(s); id != "" {
		return id
	}
	return fmt.Sprintf("list:%p", s)
}

// keyboardList is appList as a pane of the keyboard's: j and k move, Left and
// Right go between the panes, Enter opens the chosen item, and past its first
// and last rows Up and Down go on to the region there. A caller that sets
// OnActivate replaces Enter, and rows attach their own ContextMenu.
func (a *app) keyboardList[T any, K comparable](s *listState, items func() []T, key func(T) K,
	row func(item T, r ui.ListRow),
) *ui.ListElement[T, K] {
	// Refreshing ordered rows must not dislodge the reader.
	s.KeepOffset = true
	id := a.keyboardListID(s)
	list := appList(s, items, key, row)
	e := a.addPane(&paneEntry{id: id, list: true}, list.Element, true).Label(tr(keyboardPaneLabel(id)))
	n := func() int { return len(ui.Untrack(items)) }
	a.keyboardPanelTabs(id, e)
	// Shift+F10 and a press below the rows open the chosen item's menu. The
	// explorer's list has the workspace's own there.
	if id != "sidebar" && id != "fullscreen-files" && id != "comparison-files" && s != &a.code.list {
		services := currentServices()
		e.PopoverMenu(safeEvent(func(m *ui.Menu) { a.keyboardListMenu(s, m, services) }))
	}
	if s == &a.fileList || s == &a.stagedList || s == &a.mergeList {
		// The Changes page's sections share one chosen file: the list the
		// keyboard enters chooses its row again.
		e.OnFocus(safeEvent(func(focused bool) {
			if focused && a.keyboardLastList != s {
				a.keyboardLastList = s
				if s.Selected != nil && *s.Selected >= 0 && s.Chosen != nil {
					handler(func() { s.Chosen(*s.Selected) })()
				}
			}
		}))
	}
	enabled := func() bool { return !a.settings.DisableShortcuts }
	label := tr(keyboardPaneLabel(id))
	a.onKeyShortcut(e, 0, ui.KeyJ, shortcut("list/"+id+"/next-j", "j", trf("Move down in %s", label)), enabled, func() { a.moveKeyboardList(s, n(), 1) })
	a.onKeyShortcut(e, 0, ui.KeyK, shortcut("list/"+id+"/previous-k", "k", trf("Move up in %s", label)), enabled, func() { a.moveKeyboardList(s, n(), -1) })
	enter := shortcut("list/"+id+"/activate", "Enter", trf("Open the chosen item in %s", label))
	e.DescribeShortcut(ui.ShortcutDescriptor{ID: enter.id, Label: enter.label, AlreadyRecorded: true}, 0, ui.KeyEnter)
	list.OnActivate(safeEvent(func(T) {
		if a.settings.DisableShortcuts {
			return
		}
		handler(func() {
			a.invokeShortcut(enter, shortcutCallback(func() {
				a.layoutKeys()
				a.keyboardEnter(id)
			}))
		})()
	}))
	// The arrows between panes work whether or not the shortcuts are on.
	a.registerPaneSideKeys(e, id, s, n)
	// A list takes Up and Down itself, so past its first and last rows the key
	// is taken first, here.
	a.onKeyShortcut(e, 0, ui.KeyUp, shortcut("page/up-to-bar", "Up", tr("Move up to the buttons above")),
		func() bool {
			if s.Selected == nil || *s.Selected > 0 {
				return false
			}
			a.layoutKeys()
			return a.canRegionMove(id, 0, -1)
		}, func() { a.regionMove(id, 0, -1, -1) })
	a.onKeyShortcut(e, 0, ui.KeyDown, shortcut("page/down-out", "Down", tr("Move down out of the list")),
		func() bool {
			if s.Selected == nil || n() == 0 || *s.Selected != n()-1 || id == "sidebar" {
				return false
			}
			a.layoutKeys()
			return a.canRegionMove(id, 0, 1)
		}, func() { a.regionMove(id, 0, 1, -1) })
	return list
}

// paneReturnsToSidebar are the panes at the top of a page: Left from them goes
// back to the workspace sidebar.
var paneReturnsToSidebar = map[string]bool{
	"commits": true, "branches": true, "remotes": true, "stashes": true,
	"tags": true, "worktrees": true, "submodules": true, "reflog": true, "journal": true,
	"overview": true, "changes-empty": true, "changes": true, "staged": true,
	"conflicts": true, "comparison-files": true,
}

// paneChild is the pane Right (and Enter) leads into from a pane: a list into
// its details, the details into the diff.
var paneChild = map[string]string{
	"changes": "diff", "staged": "diff", "conflicts": "diff",
	"commits": "commit-files", "commit-files": "history-diff",
	"branches": "branch-commits", "branch-commits": "branch-files", "branch-files": "branch-diff",
	"remotes": "remote-branches", "remote-branches": "branch-commits",
	"stashes": "stash-files", "stash-files": "stash-diff",
	"file-history": "file-history-files", "file-history-files": "file-history-diff",
	"comparison-files": "comparison-diff",
	"worktrees":        "worktree-commits", "worktree-commits": "worktree-files", "worktree-files": "worktree-diff",
	"journal": "journal-files", "journal-files": "journal-diff",
	"reflog": "operation-commits", "operation-commits": "operation-files", "operation-files": "operation-diff",
}

// paneParent is the pane Left (and Escape) goes back to. Where two panes lead
// into one (branch-commits), keyboardOrigin remembers which one did.
var paneParent = map[string]string{
	"diff": "changes", "history-diff": "commit-files", "commit-files": "commits",
	"branch-diff": "branch-files", "branch-files": "branch-commits", "branch-commits": "branches",
	"remote-branches": "remotes", "stash-diff": "stash-files", "stash-files": "stashes",
	"file-history-diff": "file-history-files", "file-history-files": "file-history",
	"comparison-diff": "comparison-files", "journal-diff": "journal-files", "journal-files": "journal",
	"worktree-diff": "worktree-files", "worktree-files": "worktree-commits", "worktree-commits": "worktrees",
	"operation-diff": "operation-files", "operation-files": "operation-commits", "operation-commits": "reflog",
}

// keyboardTreePane reports whether the pane's rows can be folders that Left and
// Right close and open.
func keyboardTreePane(id string) bool {
	switch id {
	case "changes", "staged", "conflicts", "commit-files", "branch-files", "stash-files", "journal-files", "worktree-files",
		"code-files", "comparison-files", "comparison-commit-files", "commit-tree":
		return true
	}
	return false
}

// keyboardPanesLoading reports whether a pane the focus is heading for may
// simply not have been drawn yet because its data is still loading.
func (a *app) keyboardPanesLoading() bool {
	return a.worktreeCommits.loading || a.worktreeChanges.filesLoading || a.worktreeChanges.diffLoading || a.commitFilesLoading || a.branchCommitsLoading || a.branchCommitFilesLoading || a.stashFilesLoading || a.fileHistoryLoading || a.commitDiffLoading || a.branchCommitDiffLoading || a.stashDiffLoading || a.journal.loading || a.journal.diff.loading || a.diffLoading || a.compare.filesLoading || a.compare.diffLoading
}

func (a *app) keyboardPaneVisible(id string) bool {
	return slices.ContainsFunc(a.visibleKeyboardPanes(), func(p keyboardPane) bool { return p.id == id })
}

// keyboardParent is the pane to go back to from id, or "" for a page's first
// pane. The pane that led into id wins when it is still on screen.
func (a *app) keyboardParent(id string) string {
	if from := a.keyboardOrigin[id]; from != "" && from != id && a.keyboardPaneVisible(from) {
		return from
	}
	return paneParent[id]
}

// keyboardGo moves the focus from one pane to another and remembers where it
// came from, so going back returns there.
func (a *app) keyboardGo(from, to string) {
	if a.keyboardOrigin == nil {
		a.keyboardOrigin = map[string]string{}
	}
	a.keyboardOrigin[to] = from
	a.keyboardFocusVisible = true
	a.focusPane(to)
}

// keyboardRight opens a closed folder; otherwise it goes on into the pane the
// chosen row leads to. An open folder steps onto its first row.
func (a *app) keyboardRight(id string, s *listState, n int) {
	if scope, dir := a.keyboardDirectory(id); dir != "" {
		if a.fileTreeCollapsed[fileTreeCollapseKey(scope, dir)] {
			a.toggleFileTreeDirectory(scope, dir)
		} else if s != nil {
			a.moveKeyboardList(s, n, 1)
		}
		return
	}
	child := paneChild[id]
	if child == "" || !a.keyboardPaneVisible(child) && !a.keyboardPanesLoading() {
		// No pane the row leads into: the region to the right.
		a.regionMove(id, 1, 0, -1)
		return
	}
	if s != nil && s.Selected != nil && *s.Selected < 0 && n > 0 {
		s.chooseRow(0)
	}
	a.keyboardGo(id, child)
}

// keyboardLeft closes an open folder; otherwise it goes back to the pane that
// led here, or to the workspace sidebar from a page's first pane.
func (a *app) keyboardLeft(id string) {
	if scope, dir := a.keyboardDirectory(id); dir != "" && !a.fileTreeCollapsed[fileTreeCollapseKey(scope, dir)] {
		a.toggleFileTreeDirectory(scope, dir)
		return
	}
	if parent := a.keyboardParent(id); parent != "" && a.keyboardPaneVisible(parent) {
		a.keyboardGo("", parent)
		return
	}
	if paneReturnsToSidebar[id] && !a.navPaneCollapsed && !a.editorOnlyWorkspace() {
		a.keyboardGo("", "sidebar")
		return
	}
	// No pane that led here: the region to the left.
	a.regionMove(id, -1, 0, -1)
}

// registerPaneSideKeys makes the arrows move between panes: Right goes into
// the page from the sidebar and on into the details, Left goes back.
func (a *app) registerPaneSideKeys(e ui.Element, id string, s *listState, n func() int) {
	count := func() int {
		if n == nil {
			return 0
		}
		return n()
	}
	if id == "sidebar" {
		a.onKeyShortcut(e, 0, ui.KeyRight, shortcut("sidebar/enter-page", "Right", tr("Move into the page")), nil, func() {
			a.layoutKeys()
			a.sidebarIntoPage()
		})
		return
	}
	tree := keyboardTreePane(id)
	a.onKeyShortcut(e, 0, ui.KeyRight, shortcut("page/into-details", "Right", tr("Open the folder or move into the details")),
		func() bool {
			a.layoutKeys()
			return paneChild[id] != "" || tree || a.canRegionMove(id, 1, 0)
		}, func() { a.keyboardRight(id, s, count()) })
	a.onKeyShortcut(e, 0, ui.KeyLeft, shortcut("page/back", "Left", tr("Close the folder or move back to the list")),
		func() bool {
			a.layoutKeys()
			return paneParent[id] != "" || paneReturnsToSidebar[id] || tree || a.canRegionMove(id, -1, 0)
		}, func() { a.keyboardLeft(id) })
}

// sidebarIntoPage is Right from the workspace sidebar: into the page's main
// pane; on a page without one, as Compare refs before a comparison, into the
// page's first region in reading order, its first field or row of buttons;
// and else to the region to the right. Never past the page, to the window's
// toolbar or status bar.
func (a *app) sidebarIntoPage() {
	if primary := a.primaryKeyboardPane(); primary != "" && primary != "sidebar" && a.keyboardPaneVisible(primary) {
		a.keyboardGo("sidebar", primary)
		return
	}
	panes := a.visibleKeyboardPanes()
	at := slices.IndexFunc(panes, func(p keyboardPane) bool { return p.id == "sidebar" })
	if at < 0 {
		a.regionMove("sidebar", 1, 0, -1)
		return
	}
	after := panes[at].seq
	frames := []ui.Rect{a.keyboardRects["toolbar"], a.keyboardRects["status"]}
	inFrame := func(r ui.Rect) bool {
		for _, f := range frames {
			if f.W > 0 && contains(f, r) {
				return true
			}
		}
		return false
	}
	// The first stop read after the sidebar: the page's content comes after the
	// sidebar and before the status bar.
	first, firstSeq := "", 0
	for _, p := range panes[at+1:] {
		if !frameRegions[p.id] && (first == "" || p.seq < firstSeq) {
			first, firstSeq = p.id, p.seq
		}
	}
	for n, r := range a.buttonRows {
		if r.seq > after && !inFrame(r.rect) && (first == "" || r.seq < firstSeq) {
			first, firstSeq = rowKey(n), r.seq
		}
	}
	switch n, isRow := parseRowKey(first); {
	case isRow:
		a.focusButton(a.rowEntryButton(n, 1), 1)
	case first != "":
		a.keyboardGo("sidebar", first)
	default:
		a.regionMove("sidebar", 1, 0, -1)
	}
}

func (a *app) moveKeyboardList(s *listState, n, delta int) {
	if s.Selected == nil || n == 0 {
		return
	}
	selected := max(0, min(n-1, *s.Selected+delta))
	if selected == *s.Selected {
		return
	}
	*s.Selected = selected
	// Several views derive their row index from a source selection before they
	// build the list. Update that source now, so the next build cannot undo j/k.
	switch s {
	case &a.fileList, &a.stagedList, &a.mergeList:
		sections := splitChangeRows(a.changeRows)
		base := sections.changesBase
		if s == &a.stagedList {
			base = sections.stagedBase
		}
		if s == &a.mergeList {
			base = sections.mergeBase
		}
		if base >= 0 {
			a.selectedFile = base + selected
		}
	case &a.navList:
		if section, ok := a.navRow(selected); ok {
			a.setWorkspaceTab(section)
		}
	case &a.branchList:
		a.selectBranchRow(selected)
	case &a.branchRemoteList:
		a.selectBranchRemoteRow(selected)
	case &a.remoteList:
		a.selectRemoteRow(selected)
	case &a.remoteBranches:
		a.selectRemoteBranchRow(selected)
	case &a.stashList:
		a.selectStashRow(selected)
	case &a.stashFileList:
		a.selectStashFileRow(selected)
	case &a.journal.fileList:
		a.selectJournalFileRow(selected)
	case &a.tagList:
		a.selectTagRow(selected)
	case &a.worktreeList:
		a.selectWorktreeRow(selected)
	case &a.worktreeCommits.list:
		a.chooseWorktreeCommit(selected)
	case &a.worktreeChanges.fileList:
		a.selectWorktreeFileRow(selected)
	case &a.submoduleList:
		a.selectSubmoduleRow(selected)
	case &a.reflogList:
		a.selectReflogRow(selected)
	case &a.code.list:
		a.selectCodeRow(selected)
	case &a.diffFullscreenFileList:
		if selected < len(a.diffFullscreenRows) {
			a.diffFullscreenRows[selected].choose()
		}
	case &a.commitFileList:
		a.selectCommitFileRow(selected)
	case &a.commitTree.list:
		a.selectCommitTreeRow(selected)
	case &a.branchCommitFileList:
		a.selectBranchCommitFileRow(selected)
	case &a.compare.list:
		a.selectCompareFileRow(selected)
	default:
		if a.operationList(s) != "" {
			s.Chosen(selected)
		}
	}
	s.ScrollIntoView(selected)
	if s.Chosen != nil {
		s.Chosen(selected)
	}
}

func (a *app) visibleKeyboardPanes() []keyboardPane {
	panes := a.keyboardPanes
	if !a.diffFullscreen && !a.branchFullscreen {
		return panes
	}
	visible := make([]keyboardPane, 0, len(panes))
	for _, pane := range panes {
		shown := false
		switch {
		case a.diffFullscreen:
			shown = strings.HasPrefix(pane.id, "fullscreen-")
		case a.branchFullscreen:
			shown = strings.HasPrefix(pane.id, "branch-")
		}
		if shown {
			visible = append(visible, pane)
		}
	}
	return visible
}

func (a *app) focusedKeyboardPane() string {
	for _, p := range a.visibleKeyboardPanes() {
		if p.handle != nil && p.handle.FocusWithin() {
			return p.id
		}
	}
	return ""
}

// cycleKeyboardPane is F6: it moves between the panels, not along their rows
// of buttons, which Tab visits as well.
func (a *app) cycleKeyboardPane(delta int) {
	a.layoutKeys()
	current := a.focusedKeyboardPane()
	if current == "" {
		for i := range a.buttons {
			if a.buttons[i].handle.FocusWithin() {
				if row := a.rowIndexOf(i); row >= 0 {
					current = rowKey(row)
				}
				break
			}
		}
	}
	a.cycleKeyboardStops(current, delta, true)
}

func (a *app) cycleKeyboardPaneFrom(current string, delta int) {
	a.cycleKeyboardStops(current, delta, false)
}

// primaryKeyboardPane is where the keyboard starts on a page. The terminal's
// dock beside a page is not that place: the shell would take every key.
func (a *app) primaryKeyboardPane() string {
	if a.onCard == nil && a.terminalPageShown() {
		if active := a.activeTerminal(); active != nil {
			if active.searchOpen {
				return ""
			}
			return fmt.Sprintf("terminal-%d", active.id)
		}
	}
	return a.pagePrimaryPane()
}

// pagePrimaryPane is the page's main pane, whether or not the terminal shows.
func (a *app) pagePrimaryPane() string {
	switch a.workspaceTab {
	case sectionChanges:
		if !slices.ContainsFunc(a.changeRows, func(r changeRow) bool { return r.isFile() }) {
			return "changes-empty"
		}
		if len(a.mergeRows) > 0 && a.mergeExpanded {
			return "conflicts"
		}
		if len(a.stagedRows) > 0 && a.stagedExpanded {
			return "staged"
		}
		return "changes"
	case sectionHistory, sectionGraph:
		return "commits"
	case sectionBranches:
		return "branches"
	case sectionStash:
		return "stashes"
	case sectionTags:
		return "tags"
	case sectionWorktrees:
		return "worktrees"
	case sectionSubmodules:
		return "submodules"
	case sectionTerminal:
		return "terminal-page"
	case sectionActions:
		return "actions"
	case sectionReleases:
		return "releases"
	case sectionReflog:
		return "reflog"
	case sectionJournal:
		return "journal"
	case sectionCode:
		if a.code.sidebar == codeSidebarSearch {
			return "code-results"
		}
		return "code-files"
	case sectionCompare:
		return "comparison-files"
	case sectionOverview:
		for _, p := range a.visibleKeyboardPanes() {
			if strings.HasPrefix(p.id, "overview-") {
				return p.id
			}
		}
	}
	return "sidebar"
}

// afterKeyboardFrame keeps the keyboard somewhere sensible as the page
// changes. The app's root view has it run after every frame (ui.AfterFrame).
func (a *app) afterKeyboardFrame() {
	a.scrollToMovedChange()
	buttonSink = a
	a.layoutKeys()
	a.finishKeyboardJump()
	if a.blankFocus.Valid() && !a.blankFocus.FocusWithin() {
		a.blankFocus = ui.Element{}
	}
	vanished, lost := a.trackFocusedButton()
	a.regionFocused = a.focusedRegion()
	paneModal := a.diffFullscreen || a.branchFullscreen
	if a.modalOpen() && !paneModal {
		return
	}
	a.keyboardCurrentGroup = a.keyboardActionGroup()
	current := a.focusedKeyboardPane()
	switch {
	case current != "":
		a.keyboardLastPane = current
		if handle := a.keyboardHandles[current]; handle != nil {
			a.keyboardLastPaneElement = *handle
		}
	case a.keyboardFocus == "" && a.keyboardLastPaneElement != (ui.Element{}) && !a.keyboardLastPaneElement.Valid():
		// The focused pane was made anew, as a diff is once an action reads
		// it again: the new one takes the focus when it is there.
		a.keyboardLastPaneElement = ui.Element{}
		if !a.focusButtonHad && !a.clickPending && !a.textFocused() && strings.HasSuffix(a.keyboardLastPane, "diff") {
			a.keyboardFocus = a.keyboardLastPane
		}
	}
	if !paneModal && (!a.keyboardSectionKnown || a.keyboardSection != a.workspaceTab) {
		a.keyboardSectionKnown = true
		a.keyboardSection = a.workspaceTab
		if current != "sidebar" && !a.terminalFocused() {
			a.keyboardFocus = a.primaryKeyboardPane()
		}
	}
	a.restoreChangesListFocus(current)
	if vanished && a.keyboardFocusVisible && a.keyboardFocus == "" && !a.clickPending {
		// The button that had the focus went away with what it did, as Restore
		// diff view does with the whole-window diff: the stop nearest to where
		// it was takes the focus, so Tab goes on from there rather than from
		// the window's first control. Only after a keyboard press: a click
		// leaves the focus to what it opened.
		a.clickX, a.clickY = lost.X+lost.W/2, lost.Y+lost.H/2
		a.focusNearestToClick()
		// This focus came from a keyboard action, not a click on plain
		// space, so it is ordinary text focus if it takes text.
		a.blankFocus = ui.Element{}
		a.keyboardFocusVisible = true
		a.restoreQuietRing()
	}
	a.focusPendingPane(true)
}

func (a *app) keyboardEnter(id string) {
	a.keyboardFocusVisible = true
	if a.keyboardToggleDirectory(id) {
		return
	}
	switch id {
	case "sidebar":
		if section, ok := a.navRow(a.navSelected); ok {
			a.setWorkspaceTab(section)
			a.focusPane(a.primaryKeyboardPane())
		}
	case "changes", "staged", "conflicts":
		a.keyboardGo(id, "diff")
	case "commit-files":
		a.focusPane("history-diff")
	case "branch-files":
		a.focusPane("branch-diff")
	case "worktrees":
		a.focusPane("worktree-commits")
	case "worktree-commits":
		a.focusPane("worktree-files")
	case "worktree-files":
		a.focusPane("worktree-diff")
	case "stash-files":
		a.focusPane("stash-diff")
	case "journal":
		a.focusPane("journal-files")
	case "journal-files":
		a.focusPane("journal-diff")
	case "operation-commits":
		a.focusPane("operation-files")
	case "operation-files":
		a.focusPane("operation-diff")
	case "comparison-files":
		a.focusPane("comparison-diff")
	case "file-history-files":
		a.focusPane("file-history-diff")
	case "fullscreen-files":
		a.focusPane("fullscreen-diff")
	case "commits":
		a.focusPane("commit-files")
	case "branches":
		a.keyboardGo(id, "branch-commits")
	case "branch-commits":
		a.focusPane("branch-files")
	case "remotes":
		a.focusPane("remote-branches")
	case "remote-branches":
		a.keyboardGo(id, "branch-commits")
	case "stashes":
		a.focusPane("stash-files")
	case "file-history":
		a.focusPane("file-history-files")
	case "code-files":
		a.openSelectedCodeFile()
		a.focusPane("code-editor")
	case "code-results":
		if a.code.searchSelectedRow < 0 || a.code.searchSelectedRow >= len(a.code.searchRows) {
			return
		}
		item := a.code.searchRows[a.code.searchSelectedRow]
		if item.isFile() {
			a.toggleCodeSearchFile(item.path)
			return
		}
		if item.match >= 0 && item.match < len(a.code.searchResults) {
			a.openCodeSearchMatch(a.code.searchResults[item.match])
			a.focusPane("code-editor")
		}
	}
}

func (a *app) keyboardDiffViewer(state *editor.DiffState) ui.Element {
	return a.keyboardDiffViewerWithID(state, "")
}

// keyboardDiffViewerWithID draws a diff. A diff the pane shows (not the one in
// the full-window or zen view) carries the zen button floating at its top right.
func (a *app) keyboardDiffViewerWithID(state *editor.DiffState, override string) ui.Element {
	if override != "" {
		column := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0))
		column.Children(func() {
			a.hostDiffView(state, nil, func() { a.keyboardDiffViewerBody(state, override) })
			a.diffResetButton(state, 18)
		})
		return column
	}
	column := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0))
	column.Children(func() {
		// The whole-window and zen views take the state over while they show it.
		a.hostDiffView(state, func() bool {
			if !a.diffFullscreen {
				return true
			}
			target, ok := a.activeDiff()
			return !ok || target.state != state
		}, func() { a.keyboardDiffViewerBody(state, override) })
		// Left of the zen button, or in its place where that one is hidden.
		ui.DynamicOn(live(func() bool { return a.diffFullscreen }), func(full bool) {
			right := float32(50)
			if full || a.zenInToolbar() {
				right = 18
			}
			a.diffResetButton(state, right)
		})
		ui.Show(liveBool(func() bool {
			target, ok := a.activeDiff()
			// The find bar takes the same corner.
			return !a.diffFullscreen && !a.zenInToolbar() && ok && target.state == state && !state.BarOpen()
		}), a.diffZenButton)
	})
	return column
}

func (a *app) keyboardDiffViewerBody(state *editor.DiffState, override string) ui.Element {
	id := a.diffViewerID(state)
	if override != "" {
		id = override
	}
	configure := func() (changed bool) {
		// A maximized diff scrolls past its last line, so the end stays
		// reachable even when wrapped lines are measured only as they come
		// into view and the height the diff reports is short by a few rows.
		past, theme := a.diffFullscreen, a.panelTheme(a.diffEditorTheme())
		changed = state.ScrollPastEnd != past || state.Theme != theme
		state.ScrollPastEnd, state.Theme = past, theme
		if state == a.diffState || state == a.diffEdit.diff {
			changed = a.configureHunkActions(state) || changed
		}
		return changed
	}
	configure()
	ui.Watch(func() int { return uiRevision().Get() }, func(_, _ int) {
		if configure() {
			state.Refresh()
		}
	})
	e := editor.DiffView(state).Style(s.Grow(1))
	a.noteDiffWidth(state, e)
	a.keyboardPane(id, e).Label(tr("Diff"))
	a.keyboardPanelTabs(id, e)

	selectable := func() bool {
		return state == a.diffState && state.LineSelection ||
			state == a.commitDiffState && a.customPatchLineSelectionAvailable()
	}
	changesHunks := func() bool { return a.workspaceTab == sectionChanges && state == a.diffState }
	lastRange, hadRange := state.SelectedLines()
	lastHunk, _ := state.CurrentHunk()
	lastExpanded := ui.Untrack(state.Expanded)
	lastBarOpen := ui.Untrack(state.BarOpen)
	ui.AfterFrame(safeEvent0(func() {
		// The corner buttons make way for the find bar.
		if open := state.BarOpen(); open != lastBarOpen {
			lastBarOpen = open
			a.changed()
		}
		// The reset button comes and goes with the expanded lines.
		if expanded := state.Expanded(); expanded != lastExpanded {
			lastExpanded = expanded
			a.changed()
		}
		lines, hasLines := state.SelectedLines()
		hunk, _ := state.CurrentHunk()
		if (lines != lastRange || hasLines != hadRange) && selectable() || hunk != lastHunk && changesHunks() {
			lastRange, hadRange, lastHunk = lines, hasLines, hunk
			a.changed()
		}
		if e.FocusWithin() {
			a.keyboardDiffCanSelect = selectable()
			a.keyboardDiffCanMutateHunks = changesHunks()
		}
		a.resumeDiff(state, e)
		a.restoreReadingPlace(state, e)
		// A line asked for by name, below, takes the place of the first change.
		if state == a.commitDiffState && a.historyDiffTarget != nil {
			leaveDiffScrolled(state)
		}
		revealChange(state, e)
		if state != a.commitDiffState {
			return
		}
		if target := a.historyDiffTarget; target != nil && target.hash == a.commitDiffHash && target.path == a.commitDiffPath && state.ViewportHeight() > 0 {
			if target.change != nil {
				scrollToHistoryChange(state, *target.change)
			} else if target.line > 0 {
				// The first paint has supplied the viewport and line
				// geometry. Reveal the commit-local blamed line once.
				state.SetScrollY(state.LineTop(editor.DiffNew, target.line-1))
			}
			a.historyDiffTarget = nil
			e.Repaint()
		}
	}))

	// Left goes back to the list only from the first column, where it has
	// no caret move to make; elsewhere it keeps moving the caret.
	a.onKeyShortcut(e, 0, ui.KeyLeft, shortcut("diff/back-to-list", "Left", tr("Move back to the list")),
		func() bool {
			a.layoutKeys()
			return a.keyboardParent(id) != "" && state.CursorPos().Col == 0
		}, func() { a.keyboardGo("", a.keyboardParent(id)) })
	a.onKeyShortcut(e, 0, ui.KeyUp, shortcut("diff/up-to-bar", "Up", tr("Move up to the buttons above")),
		func() bool {
			if state.CursorPos().Line > 1 {
				return false
			}
			a.layoutKeys()
			return a.canRegionMove(id, 0, -1)
		}, func() { a.regionMove(id, 0, -1, -1) })
	patching := func() bool {
		return !a.settings.DisableShortcuts && state == a.commitDiffState && a.customPatchActive()
	}
	a.onKeyShortcut(e, 0, ui.KeyA, shortcut("diff/add-custom-patch-hunk", "A", tr("Add hunk")), patching, a.addCustomPatchCurrentHunk)
	a.onKeyShortcut(e, ui.Shift, ui.KeyB, shortcut("diff/review-custom-patch", "Shift+B", tr("Review Custom Patch")), patching, a.openCustomPatchBuilder)
	// The rebindable commands, looked up as a key is pressed.
	diffCommand := func(event ui.KeyEvent) (shortcutDefinition, func(), bool) {
		if a.settings.DisableShortcuts || state == a.diffState && a.typingInLockedDiff() {
			return shortcutDefinition{}, nil, false
		}
		keys := a.keyResolution()
		for i, command := range diffKeyboardCommands() {
			if command.selection && !selectable() || command.changesHunk && !changesHunks() {
				continue
			}
			ref := keyCommandRefs()[keyRefsGit+i]
			for _, b := range keys.byID[ref.id] {
				if b.mods == event.Mods && b.key == event.Key {
					return shortcut("diff/"+command.label, keyDefinitionChord(ref, b), tr(command.label)), func() { command.run(a, state) }, true
				}
			}
		}
		return shortcutDefinition{}, nil, false
	}
	e.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		def, run, ok := diffCommand(event)
		// A held key stages or discards one change, not one for each repeat.
		if ok && !(event.Repeat && (event.Key == ui.KeyS || event.Key == ui.KeyD || event.Key == ui.KeySpace || event.Key == ui.KeyT)) {
			handler(func() { a.invokeShortcut(def, shortcutCallback(run)) })()
		}
		return ok
	}))
	// The log records these itself; tell the observer of shortcuts so.
	bound := a.keyResolution()
	for i, command := range diffKeyboardCommands() {
		for _, b := range bound.byID[keyCommandRefs()[keyRefsGit+i].id] {
			e.DescribeShortcut(ui.ShortcutDescriptor{ID: "diff/" + command.label, AlreadyRecorded: true}, b.mods, b.key)
		}
	}
	return e
}

func keyboardPaneLabel(id string) string {
	switch id {
	case "sidebar":
		return "Workspace"
	case "changes":
		return "Changes"
	case "staged":
		return "Staged Changes"
	case "conflicts":
		return "Merge Changes"
	case "fullscreen-files":
		return "Changed files"
	case "commits", "branch-commits", "worktree-commits", "file-history", "comparison-commits", "operation-commits":
		return "Commits"
	case "commit-files", "branch-files", "stash-files", "comparison-files", "file-history-files", "comparison-commit-files", "journal-files", "worktree-files", "operation-files":
		return "Commit files"
	case "commit-tree":
		return "Files at this commit"
	case "branches":
		return "Branches"
	case "remotes":
		return "Remotes"
	case "remote-branches":
		return "Remote branches"
	case "stashes":
		return "Stash"
	case "tags":
		return "Tags"
	case "worktrees":
		return "Worktrees"
	case "submodules":
		return "Submodules"
	case "reflog":
		return "Reflog"
	case "journal":
		return "Safety Journal"
	case "code-files":
		return "Files"
	case "code-results":
		return "Search results"
	case "overview":
		return "Overview"
	case "changes-empty":
		return "Changes"
	case "actions":
		return "Workflow runs"
	case "releases":
		return "Releases"
	}
	return "Workspace"
}

// trackFocusedButton notes the button that has the focus at the end of each
// frame. It reports whether the one that had it at the last frame has gone,
// leaving nothing on the page focused: no button is drawn where it was, so the
// focus did not move away from it but lost its element. lost is where it was.
func (a *app) trackFocusedButton() (vanished bool, lost ui.Rect) {
	had, was, held := a.focusButtonHad, a.focusButtonRect, a.focusButtonElement
	a.focusButtonHad = false
	// The innermost: a button inside another, as a repository's actions in
	// its row, is read after it.
	for i := len(a.buttons) - 1; i >= 0; i-- {
		if b := a.buttons[i]; b.handle.FocusWithin() {
			a.focusButtonHad, a.focusButtonRect, a.focusButtonElement = true, b.rect, *b.handle
			a.rememberRegionButton(i)
			return false, ui.Rect{}
		}
	}
	if !had || a.keyWindow != nil && a.keyWindow.FocusTakesText() {
		return false, ui.Rect{}
	}
	if a.focusedKeyboardPane() != "" {
		return false, ui.Rect{}
	}
	for _, b := range a.buttons {
		if b.rect == was {
			// A button made anew in the place of the focused one, as Restore
			// panel is for Maximize panel, takes the focus over.
			if !held.Valid() {
				b.handle.FocusRing(a.keyboardFocusVisible)
				b.handle.Focus()
				a.focusButtonHad, a.focusButtonRect, a.focusButtonElement = true, b.rect, *b.handle
			}
			return false, ui.Rect{}
		}
	}
	return true, was
}

func (a *app) keyboardBack() {
	// A highlight on the Graph is what Escape undoes first.
	if a.workspaceTab == sectionGraph && a.graphTracing() {
		a.clearGraphTrace()
		return
	}
	a.layoutKeys()
	a.keyboardFocusVisible = true
	if parent := a.keyboardParent(a.focusedKeyboardPane()); parent != "" {
		a.focusPane(parent)
		return
	}
	a.focusPane(a.primaryKeyboardPane())
}

func (a *app) selectKeyboardDiffLines(state *editor.DiffState, delta int, extend bool) {
	custom := state == a.commitDiffState && a.customPatchLineSelectionAvailable()
	if !custom && !(state == a.diffState && state.LineSelection) {
		return
	}
	if !a.lineSelectMode {
		a.startLineSelection()
	}
	selection, ok := state.SelectedLines()
	if delta > 0 {
		state.Run(editor.MoveDown)
	} else if delta < 0 {
		state.Run(editor.MoveUp)
	}
	line, side := state.CursorPos().Line, state.ActiveSide()
	if !extend || !ok || selection.Side != side {
		a.keyboardLineAnchor = line
	}
	selected := editor.DiffLineRange{Side: side, Start: min(a.keyboardLineAnchor, line), End: max(a.keyboardLineAnchor, line)}
	state.SetSelectedLines(selected, true)
	a.lineSelectRanges = []editor.DiffLineRange{selected}
	a.lineSelectRange, a.lineSelectHas = selected, true
}

// keyboardDirectory is the folder the chosen row of a tree pane stands for, and
// the scope that remembers whether it is closed; "" when the row is a file.
func (a *app) keyboardDirectory(id string) (scope, dir string) {
	switch id {
	case "changes", "staged", "conflicts":
		if a.selectedFile >= 0 && a.selectedFile < len(a.changeRows) && a.changeRows[a.selectedFile].isDirectory() {
			return a.changeRows[a.selectedFile].treeScope(), a.changeRows[a.selectedFile].directory
		}
	case "commit-tree":
		return fileTreeAllScope, selectedFileTreeDirectory(a.commitTree.rows, a.commitTree.selected)
	case "commit-files":
		return fileTreeCommitScope, selectedFileTreeDirectory(a.commitFileRows, a.selectedCommitFileRow)
	case "branch-files":
		return fileTreeBranchScope, selectedFileTreeDirectory(a.branchCommitFileRows, a.selectedBranchCommitFileRow)
	case "worktree-files":
		return fileTreeWorktreeScope, selectedFileTreeDirectory(a.worktreeChanges.fileRows, a.worktreeChanges.selectedRow)
	case "stash-files":
		return fileTreeStashScope, selectedFileTreeDirectory(a.stashFileRows, a.selectedStashFileRow)
	case "journal-files":
		return fileTreeJournalScope, selectedFileTreeDirectory(a.journal.fileRows, a.journal.fileRow)
	case "code-files":
		return codeFileTreeScope, selectedFileTreeDirectory(a.code.rows, a.code.selectedRow)
	case "comparison-files":
		return fileTreeCompareScope, selectedFileTreeDirectory(a.compare.fileRows, a.compare.selectedRow)
	case "comparison-commit-files":
		state := &a.compare.commits
		return fileTreeCompareCommitScope, selectedFileTreeDirectory(state.fileRows, state.selectedFileRow)
	}
	return "", ""
}

func (a *app) keyboardToggleDirectory(id string) bool {
	scope, dir := a.keyboardDirectory(id)
	if dir == "" {
		return false
	}
	a.toggleFileTreeDirectory(scope, dir)
	return true
}

// Tab leaves data panels as one unit instead of walking every virtual row's
// checkbox and action button. This is deliberately scoped to lists and
// read-only diffs: toolbars, forms, and editable text retain native Tab behavior.
func (a *app) keyboardPanelTabs(id string, e ui.Element) ui.Element {
	enabled := func() bool {
		if a.settings.DisableShortcuts {
			return false
		}
		// Never let a background list claim a dialog's native Tab key.
		if !a.modalOpen() {
			return true
		}
		if a.confirm != nil || a.settingsUI.open || a.keybindingsOpen || a.commandLogOpen || a.anyFormOpen() {
			return false
		}
		return !(a.diffFullscreen && !strings.HasPrefix(id, "fullscreen-") ||
			a.branchFullscreen && !strings.HasPrefix(id, "branch-"))
	}
	e.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if event.Key != ui.KeyTab || event.Mods != 0 && event.Mods != ui.Shift || !enabled() {
			return false
		}
		delta := 1
		if event.Mods == ui.Shift {
			delta = -1
		}
		handler(func() {
			a.layoutKeys()
			a.cycleKeyboardPaneFrom(id, delta)
		})()
		return true
	}))
	return e
}

// showOtherDiffSide switches between the chosen file's staged and unstaged
// diffs, when it has both.
func (a *app) showOtherDiffSide() {
	if row := a.otherChangesDiffRow(); row >= 0 && !a.actionBusy {
		a.selectedFile = row
		a.keyboardFocus = "diff"
		a.beginDiff()
	}
}

func (a *app) otherChangesDiffRow() int {
	change, ok := a.selectedChange()
	if !ok || change.merge {
		return -1
	}
	row := changeRowIndex(a.changeRows, change.file.Path, !change.staged)
	if row < 0 || a.changeRows[row].staged == change.staged {
		return -1
	}
	return row
}

// changesEmptyPane makes the Changes page's empty state a pane of its own, so
// the focus can enter the page by keyboard whether or not there are files.
func (a *app) changesEmptyPane(column ui.Element) ui.Element {
	e := a.keyboardPane("changes-empty", column.Focusable().Label(tr("Changes")))
	a.keyboardPanelTabs("changes-empty", e)
	a.registerPaneSideKeys(e, "changes-empty", nil, nil)
	return e
}

// changesListPanes are the lists of the Changes page, which rows move between
// as files are staged, unstaged or resolved.
func changesListPane(id string) bool {
	return id == "changes" || id == "staged" || id == "conflicts"
}

// restoreChangesListFocus gives the keyboard back to a Changes list that lost
// it to its own rows moving. Stage All empties the changes list, and Unstage All
// the staged one; the list that held the keyboard is then not drawn, and the
// focus is left on nothing, where Down and the page's shortcuts reach no one
// until a click. The list that had it is focused again when it is still there,
// otherwise the page's first one. current is the pane that holds the focus now.
func (a *app) restoreChangesListFocus(current string) {
	had := a.keyboardHadChangesList
	a.keyboardHadChangesList = ""
	if changesListPane(current) {
		a.keyboardHadChangesList = current
	}
	if had == "" || current != "" || a.workspaceTab != sectionChanges {
		return
	}
	if a.keyboardFocus != "" || a.clickPending || a.focusButtonHad {
		return
	}
	if c := a.keyWindow; c != nil && (c.FocusTakesText() || c.FocusSelectsText() || c.FocusInOverlay()) {
		return
	}
	a.keyboardFocus = had
}

// keyboardListMenu fills m with the menu of the item chosen in s.
func (a *app) keyboardListMenu(s *listState, m *ui.Menu, services uiServices) {
	if s.Selected == nil || *s.Selected < 0 {
		return
	}
	// A folder of a list that only shows files has nothing to offer.
	switch id := a.keyboardListID(s); id {
	case "commit-files", "branch-files", "stash-files", "comparison-commit-files", "journal-files":
		if _, folder := a.keyboardDirectory(id); folder != "" {
			return
		}
	}
	index := *s.Selected
	switch s {
	case &a.commitList:
		if commit, ok := a.selectedVisibleCommit(); ok {
			a.commitRowMenu(m, commit, services)
		}
	case &a.fileList, &a.stagedList, &a.mergeList:
		sections := splitChangeRows(a.changeRows)
		base := sections.changesBase
		if s == &a.stagedList {
			base = sections.stagedBase
		}
		if s == &a.mergeList {
			base = sections.mergeBase
		}
		if base >= 0 {
			a.fileRowMenu(m, base+index, services)
		}
	case &a.branchList:
		a.branchRowMenu(m, index, services)
	case &a.branchRemoteList:
		if entry, ok := a.branchRemoteAt(index); ok {
			a.remoteBranchMenu(m, entry, services)
		}
	case &a.remoteList:
		a.remoteRowMenu(m, index, services)
	case &a.remoteBranches:
		if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
			a.remoteBranchRowMenu(m, index, services, remote, branch)
		}
	case &a.stashList:
		a.stashRowMenu(m, index)
	case &a.tagList:
		a.tagRowMenu(m, index, services)
	case &a.worktreeList:
		a.worktreeRowMenu(m, index, services)
	case &a.submoduleList:
		a.submoduleRowMenu(m, index)
	case &a.reflogList:
		if entry, ok := sourceRow(a.visibleReflog(), a.snapshot.Reflog, index); ok {
			a.reflogRowMenu(m, entry, services)
		}
	case &a.journal.list:
		if rows := a.journalRows(); index < len(rows) {
			a.journalRowMenu(m, rows[index], services)
		}
	case &a.commitTree.list:
		if t := &a.commitTree; index < len(t.rows) && !t.rows[index].isDirectory() {
			a.commitTreeFileMenu(m, t.rows[index].path, services)
		}
	case &a.commitFileList, &a.branchCommitFileList, &a.fileHistoryFileList, &a.worktreeChanges.fileList:
		if commit, file, ok := a.selectedHistoricalFile(); ok {
			a.commitFileMenu(m, &commit, file, services)
		}
	case &a.branchCommitList:
		if index < len(a.branchCommits) {
			a.commitRowMenuWithHistory(m, a.branchCommits[index], services, a.currentBranchName() == a.branchCommitsBranch)
		}
	case &a.worktreeCommits.list:
		if rows := a.worktreeCommits.rows; index > 0 && index < len(rows) {
			current := a.selectedWorktree >= 0 && a.selectedWorktree < len(a.snapshot.Worktrees) && a.snapshot.Worktrees[a.selectedWorktree].Current
			a.commitRowMenuWithHistory(m, rows[index], services, current)
		}
	case &a.fileHistoryList:
		if index < len(a.fileHistoryRows) && a.fileHistoryRows[index] < len(a.fileHistoryCommits) {
			a.commitRowMenu(m, a.fileHistoryCommits[a.fileHistoryRows[index]], services)
		}
	case &a.compare.commits.fileList:
		state := &a.compare.commits
		if commit, ok := a.compareCommitsSelected(); ok && state.selectedFile >= 0 && state.selectedFile < len(state.files) {
			a.commitFileMenu(m, &commit, state.files[state.selectedFile], services)
		}
	case &a.journal.fileList:
		if v := &a.journal; v.selected >= 0 && v.selected < len(v.files) {
			a.journalFileMenu(m, v.files[v.selected], services)
		}
	case &a.stashFileList:
		if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) && a.selectedStashFile >= 0 && a.selectedStashFile < len(a.stashFiles) {
			a.stashFileMenu(m, a.snapshot.Stashes[a.selectedStash], a.stashFiles[a.selectedStashFile], services)
		}
	}
}
