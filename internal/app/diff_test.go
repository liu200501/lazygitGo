package app

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestDiffWhitespaceButtonRendersOnce(t *testing.T) {
	for _, ignore := range []bool{false, true} {
		t.Run(fmt.Sprintf("ignore=%v", ignore), func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.diffOptions.IgnoreWhitespace = ignore
			tester := ui.NewTester(func() { a.diffWhitespaceButton() }, 300, 80)
			t.Cleanup(tester.Close)
			redraw()
			tester.Frame()
			labels := 0
			for _, text := range tester.Texts() {
				switch text {
				case tr("Toggle whitespace-only diff changes"):
					labels++
				case tr("Ignore space"):
					t.Fatalf("text-only whitespace button remains in the icon toolbar: %q", tester.Texts())
				}
			}
			if labels != 1 {
				t.Fatalf("whitespace button rendered %d times, want once: %q", labels, tester.Texts())
			}
		})
	}
}

func TestDiffWrapTogglesEveryDiff(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	if !h.app.diffWrap || !h.app.settings.DiffWrap || !h.app.diffState.Wrap {
		t.Fatal("long diff lines should wrap by default")
	}

	if err := h.tester.Click("Toggle diff line wrapping"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.diffWrap || h.app.settings.DiffWrap {
		t.Fatalf("the icon did not turn wrapping off: app=%v stored=%v",
			h.app.diffWrap, h.app.settings.DiffWrap)
	}
	if h.app.diffState.Wrap {
		t.Fatal("the diff on screen still wraps")
	}
	state, err := buildDiffState(h.app.diffLayout(), h.app.diffWrap,
		repository.File{Path: "later.go"}, repository.Diff{NewText: "package later\n"}, h.app.diffOptions)
	if err != nil {
		t.Fatal(err)
	}
	if state.Wrap {
		t.Fatal("a diff read after the toggle still wraps")
	}

	if err := h.tester.Click("Toggle diff line wrapping"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.diffWrap || !h.app.settings.DiffWrap || !h.app.diffState.Wrap {
		t.Fatalf("the second click did not turn wrapping on: app=%v stored=%v state=%v",
			h.app.diffWrap, h.app.settings.DiffWrap, h.app.diffState.Wrap)
	}
}

// A wrap click can be built after the viewer it changes, as controls in an
// overlay are. The click must ask for another frame: changing DiffState alone
// is too late for the editor options already captured by the current frame.
func TestDiffWrapClickImmediatelyRebuildsAnAlreadyDrawnDiff(t *testing.T) {
	a := newApp(fakeOpener{})
	state, err := buildDiffState(editor.DiffUnified, true,
		repository.File{Path: "long.go"},
		repository.Diff{NewText: strings.Repeat("a very long line ", 30) + "\n"},
		repository.DiffOptions{ContextLines: 3})
	if err != nil {
		t.Fatal(err)
	}
	a.diffState = state
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			editor.DiffView(state).Style(s.Width(s.Fill), s.Height(110))
			a.diffWrapButton()
		})
	}, 280, 160)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	before := append([]byte(nil), tester.Image().Pix[:tester.Image().Stride*110]...)

	if err := tester.Click("Toggle diff line wrapping"); err != nil {
		t.Fatal(err)
	}
	after := tester.Image().Pix[:tester.Image().Stride*110]
	if bytes.Equal(before, after) {
		t.Fatal("the click changed Wrap but left the drawn diff unchanged until another frame")
	}
}

func TestDiffWrapReachesEverySpecializedDiffPage(t *testing.T) {
	a := newApp(fakeOpener{})
	a.diffWrap = false
	a.settings.DiffWrap = false
	states := map[string]*editor.DiffState{
		"worktree changes":   {},
		"compared commit":    {},
		"compared refs file": {},
	}
	a.worktreeChanges.diffState = states["worktree changes"]
	a.compare.commits.diffState = states["compared commit"]
	a.compare.diffState = states["compared refs file"]

	a.toggleDiffWrap()
	for page, state := range states {
		if !state.Wrap {
			t.Errorf("%s kept scrolling long lines sideways after wrapping was enabled", page)
		}
	}
}

// The setting does the same as the icon, for a user who finds it in the
// settings modal first.
func TestDiffWrapSettingReachesTheOpenDiff(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings.DiffWrap = true
	state, err := buildDiffState(a.diffLayout(), false,
		repository.File{Path: "open.go"}, repository.Diff{NewText: "package open\n"}, a.diffOptions)
	if err != nil {
		t.Fatal(err)
	}
	a.diffState = state
	a.applySettingsChange()
	if !a.diffWrap || !a.diffState.Wrap {
		t.Fatalf("the setting did not reach the open diff: app=%v state=%v",
			a.diffWrap, a.diffState.Wrap)
	}
}

// The whole-window diff lists the files of the pane it reads, and choosing one
// reads it there, without closing the diff: the header names the new file and
// the diff below is its own.
func TestWholeWindowDiffSwitchesFiles(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.waitFor(t, "the first file's diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()
	requireClean(t, h.tester)
	if !h.app.diffFullscreen {
		t.Fatal("the restored maximize icon did not open the whole-window diff")
	}
	if len(h.app.diffFullscreenRows) != len(h.app.commitFiles) {
		t.Fatalf("the whole-window diff lists %d files, the commit changed %d",
			len(h.app.diffFullscreenRows), len(h.app.commitFiles))
	}
	if h.app.diffFullscreenFile != 0 || h.app.commitDiffPath != "one.txt" {
		t.Fatalf("the whole-window diff started on row %d, file %q",
			h.app.diffFullscreenFile, h.app.commitDiffPath)
	}

	// The rows sit under the list's heading, a row being the height of a
	// file row at the default theme: a line of text and its two paddings.
	heading, ok := h.tester.Find("Changed files")
	if !ok {
		t.Fatalf("the whole-window diff has no file list: %q", h.texts())
	}
	const rowHeight = 32
	rowCenter := func(i int) float32 {
		return heading.Y + heading.H + 8 + float32(i)*rowHeight + rowHeight/2
	}
	h.tester.ClickAt(ui.Point{X: heading.X + 60, Y: rowCenter(1)})
	h.refresh()
	h.waitFor(t, "the second file's diff", func() bool {
		return h.app.commitDiffPath == "two.txt" && h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	if h.app.selectedCommitFile != 1 {
		t.Fatalf("choosing the file left row %d chosen", h.app.selectedCommitFile)
	}
	if h.app.diffFullscreenFile != 1 {
		t.Fatalf("the list still marks row %d", h.app.diffFullscreenFile)
	}

	// Escape still closes it, and the pane under it shows the file chosen
	// here, so the two are one selection.
	h.press(t, ui.KeyEscape)
	if h.app.diffFullscreen {
		t.Fatal("Escape left the whole-window diff open")
	}
	if h.app.selectedCommitFile != 1 {
		t.Fatalf("the commit pane lost the file chosen in the diff: row %d", h.app.selectedCommitFile)
	}
}

func TestWholeWindowDiffDetailsExpandBelowHeader(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()
	if h.app.diffFullscreenDetailsHeight != diffFullscreenDetailsMinHeight {
		t.Fatalf("fullscreen details opened at %v, want the compact %v DIP",
			h.app.diffFullscreenDetailsHeight, diffFullscreenDetailsMinHeight)
	}
	if _, found := h.tester.Find("Commit details"); found {
		t.Fatal("whole-window diff opened with its commit details already expanded")
	}

	// The top island keeps its compact title-only height until this horizontal
	// sash is dragged down. The expanded region is the shared commit renderer.
	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 160)
	details, found := h.tester.Find("Commit details")
	if !found || details.H <= 0 {
		t.Fatalf("dragging the fullscreen middle divider did not reveal commit details: %+v", details)
	}
	if !h.reads("Existing body") || !h.tester.HasText("Show raw commit message") {
		t.Fatalf("the expanded pane did not reuse commit message rendering: %q", h.texts())
	}
	if !h.tester.HasText("Changed files") {
		t.Fatal("the original fullscreen file list disappeared when details opened")
	}

	h.press(t, ui.KeyEscape)
	h.app.openDiffFullscreen()
	h.refresh()
	if h.app.diffFullscreenDetailsHeight != diffFullscreenDetailsMinHeight {
		t.Fatalf("reopening retained %v DIP instead of the compact details height", h.app.diffFullscreenDetailsHeight)
	}
	if _, found := h.tester.Find("Commit details"); found {
		t.Fatal("reopening the fullscreen diff did not restore the minimum details height")
	}
}

func TestWholeWindowDiffDividerUsesUserChosenHeight(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()

	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 160)
	h.refresh()
	first := h.app.diffFullscreenDetailsHeight
	if first <= diffFullscreenDetailsMinHeight {
		t.Fatalf("the user could not expand the compact details card: %v", first)
	}
	if details, found := h.tester.Find("Commit details"); !found || details.H <= 0 {
		t.Fatalf("the user's expanded details are missing: %+v", details)
	}

	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 160)
	h.refresh()
	chosen := h.app.diffFullscreenDetailsHeight
	if chosen <= first {
		t.Fatalf("the user could not keep resizing beyond complete content: before=%v after=%v", first, chosen)
	}
	for range 3 {
		h.refresh()
		if h.app.diffFullscreenDetailsHeight != chosen {
			t.Fatalf("the settled divider changed the user's height without further input: chosen=%v after=%v", chosen, h.app.diffFullscreenDetailsHeight)
		}
	}
}

func TestWholeWindowDiffKeepsTwoHundredDIPForDiff(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()
	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 10000)
	diff, found := h.tester.Find("Diff")
	if !found || diff.H < 199 {
		t.Fatalf("fullscreen dragging gave the diff %.1f DIP, want at least 200: %+v", diff.H, diff)
	}
}

func TestWholeWindowDiffLongDetailsShowTheWholeMessage(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.commitDetailMessage.message.Description = strings.Repeat("A long release note paragraph.\n\n", 80)
	h.app.openDiffFullscreen()
	h.refresh()
	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 10000)
	h.refresh()
	h.refresh()
	if h.app.diffFullscreenDetailsHeight <= diffFullscreenDetailsMinHeight {
		t.Fatal("a long body was collapsed to the compact header instead of using available space")
	}
	// The maximized details scroll as a whole, so a long message takes the
	// height it needs instead of the narrow pane's cap, and is not cut short
	// behind an inner scroll of its own.
	body, found := h.tester.Find("Commit message")
	if !found || body.H <= commitDescriptionMaxAutoHeight {
		t.Fatalf("a long body was held to %v DIP, the narrow pane's cap of %v", body.H, commitDescriptionMaxAutoHeight)
	}
	if h.app.diffFullscreenMessageScroll.MaxY() > 0 {
		t.Fatalf("the maximized message still scrolls inside itself: maxY=%v",
			h.app.diffFullscreenMessageScroll.MaxY())
	}
}

func TestWholeWindowDiffDetailsUseBranchCommit(t *testing.T) {
	h := branchPageHarness(t)
	h.waitFor(t, "the branch commit diff", func() bool {
		return h.app.branchCommitDiffState != nil && !h.app.branchCommitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()
	dragVerticalPaneGrip(t, h.tester, ui.Rect{W: 1280}, 0, 160)
	if details, found := h.tester.Find("Commit details"); !found || details.H <= 0 {
		t.Fatalf("branch commit details did not expand above the fullscreen diff: %+v", details)
	}
	if !h.reads("Existing body") || !h.tester.HasText("Changed files") {
		t.Fatalf("branch fullscreen details lost the shared body or file list: %q", h.texts())
	}
}

// The enlarged diff can give its whole width to the patch without losing the
// selected file or the list's remembered width. Its restore rail remains
// usable when the window is narrow, just like the other collapsible panes.
func TestWholeWindowDiffFileListCollapsesAndRestores(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.waitFor(t, "the first file's diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()

	width := h.app.diffFullscreenFilesWidth
	diff := h.app.commitDiffState
	if err := h.tester.Click("Collapse changed files"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.diffFullscreenFilesCollapsed {
		t.Fatal("the collapse control did not hide the whole-window file list")
	}
	if h.tester.HasText("Changed files") || !h.tester.HasText("Expand changed files") {
		t.Fatalf("the collapsed list did not leave only its restore rail: %q", h.texts())
	}
	if h.app.commitDiffState != diff || h.app.commitDiffPath != "one.txt" || h.app.selectedCommitFile != 0 {
		t.Fatal("collapsing the file list changed or unloaded the selected diff")
	}

	// A narrow frame must not move the restore action off screen or reload
	// the diff, and restoring must use the width from before the collapse.
	h.tester.Resize(720, 800)
	h.refresh()
	if err := h.tester.Click("Expand changed files"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.diffFullscreenFilesCollapsed || !h.tester.HasText("Changed files") {
		t.Fatal("the restore rail did not bring the file list back")
	}
	if h.app.diffFullscreenFilesWidth != width {
		t.Fatalf("restoring changed the list width from %v to %v", width, h.app.diffFullscreenFilesWidth)
	}
	if h.app.commitDiffState != diff || h.app.commitDiffPath != "one.txt" || h.app.selectedCommitFile != 0 {
		t.Fatal("restoring the file list changed or unloaded the selected diff")
	}
}

// The line beside the whole-window diff's file list is dragged, so a long path
// gets the room it needs and the diff gets it back.
func TestWholeWindowDiffResizesItsFileList(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.waitFor(t, "the first file's diff", func() bool {
		return h.app.commitDiffState != nil && !h.app.commitDiffLoading
	})
	h.app.openDiffFullscreen()
	h.refresh()

	before := h.app.diffFullscreenFilesWidth
	heading, ok := h.tester.Find("Changed files")
	if !ok {
		t.Fatalf("the whole-window diff has no file list: %q", h.texts())
	}
	// The split starts at the panel's padding, so the line is its width in.
	lineX := islandGap/2 + before
	dragTo(t, h.tester, lineX, heading.Y+120, 80, 0)
	if h.app.diffFullscreenFilesWidth < before+60 {
		t.Fatalf("dragging the line right left the list %v wide, was %v",
			h.app.diffFullscreenFilesWidth, before)
	}
	grown := h.app.diffFullscreenFilesWidth
	dragTo(t, h.tester, islandGap/2+grown, heading.Y+120, -80, 0)
	if h.app.diffFullscreenFilesWidth > grown-60 {
		t.Fatalf("dragging the line left left the list %v wide, was %v",
			h.app.diffFullscreenFilesWidth, grown)
	}
}

// The maximize button folds the side panes away and the restore button brings
// them back, leaving the panes as they were.
func TestMaximizePanelFoldsAndRestoresTheSidePanes(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	before := h.app.navPaneCollapsed
	if err := h.tester.Click("Maximize panel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.paneMax.on || !h.app.navPaneCollapsed {
		t.Fatalf("maximize did not fold the sidebar: %+v nav=%v", h.app.paneMax, h.app.navPaneCollapsed)
	}
	if err := h.tester.Click("Restore panel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.paneMax.on || h.app.navPaneCollapsed != before {
		t.Fatalf("restore did not bring the panes back: %+v nav=%v", h.app.paneMax, h.app.navPaneCollapsed)
	}
}

// With the side panes folded by hand the button reads Restore and opens them,
// whichever way they were shut; it does not do nothing.
func TestMaximizePanelFollowsPanesFoldedByHand(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.navPaneCollapsed = true
	if paneMaximizes(h.app.workspaceTab) {
		*h.app.listPaneCollapsed(h.app.workspaceTab) = true
	}
	redraw()
	h.refresh()
	if err := h.tester.Click("Restore panel"); err != nil {
		t.Fatalf("with every side pane shut by hand the button should read Restore: %v", err)
	}
	h.refresh()
	if h.app.navPaneCollapsed || (paneMaximizes(h.app.workspaceTab) && *h.app.listPaneCollapsed(h.app.workspaceTab)) {
		t.Fatalf("the button did not open the panes shut by hand: nav=%v", h.app.navPaneCollapsed)
	}
	// Maximized by the button after they were shut by hand, then pressed again:
	// the remembered state is all shut, and it still opens them.
	h.app.navPaneCollapsed = true
	h.app.paneMax = paneMaximize{on: true, section: h.app.workspaceTab, nav: true, list: true}
	redraw()
	h.refresh()
	if err := h.tester.Click("Restore panel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.navPaneCollapsed {
		t.Fatal("restoring to an all-shut memory left the panes shut")
	}
}

// A commit with too many files to count shows a dash that explains itself on
// its changed files, never "+0 −0".
func TestChangedFilesOfAHugeCommitShowNoZeroCounts(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.refresh()
	if !h.tester.HasText("+0") && !h.tester.HasText("+1") && !h.tester.HasText("+2") {
		t.Log("the fixture has no counted lines to compare with")
	}
	for i := range h.app.commitFiles {
		h.app.commitFiles[i].LinesAdded, h.app.commitFiles[i].LinesDeleted = 0, 0
		h.app.commitFiles[i].LinesSkipped = true
	}
	h.refresh()
	if h.tester.HasText("+0") || h.tester.HasText("−0") {
		t.Fatalf("lines that were not counted are shown as zeros: %q", h.texts())
	}
	if !h.tester.HasText("—") {
		t.Fatalf("the rows have no dash for the uncounted lines: %q", h.texts())
	}
}

// A commit row with uncounted lines shows neutral squares and says why, where a
// counted one claims its additions and deletions.
func TestACommitRowWithUncountedLinesExplainsItself(t *testing.T) {
	a := newApp(fakeOpener{})
	skipped := repository.Commit{Hash: strings.Repeat("a", 40), ShortHash: "aaaaaaa", Subject: "Huge import", StatsSkipped: true}
	counted := repository.Commit{Hash: strings.Repeat("b", 40), ShortHash: "bbbbbbb", Subject: "Small fix", LinesAdded: 3, LinesDeleted: 1}
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			a.commitDiffStatBlocks(skipped, nil)
			a.commitDiffStatBlocks(counted, nil)
		})
	}, 400, 200)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if _, found := tester.AccessNamed("The lines of aaaaaaa are not counted"); !found {
		t.Fatal("an uncounted commit row does not say so")
	}
	if _, found := tester.AccessNamed("Diff statistics for aaaaaaa: 0 additions, 0 deletions"); found {
		t.Fatal("an uncounted commit row still claims zero additions and deletions")
	}
	if _, found := tester.AccessNamed("Diff statistics for bbbbbbb: 3 additions, 1 deletions"); !found {
		t.Fatal("a counted commit row lost its statistics")
	}
}
