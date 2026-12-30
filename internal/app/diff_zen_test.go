package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiffMiddleClickClosesKeptTabAndLastZenPreview(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	src, _ := h.app.diffFileSource()
	src.choose(src.indexOf("one.txt", true))
	h.refresh()
	h.app.diffTabs.setKept("one.txt", true)
	src.choose(src.indexOf("two.txt", false))
	h.refresh()
	middleClickTab(t, h.tester, "Diff tab one.txt")
	if _, visible := h.tester.Find("Diff tab one.txt"); visible {
		t.Fatalf("closed diff tab still visible after release (frame pending: %v)", h.tester.FrameRequested())
	}
	src, _ = h.app.diffFileSource()
	if path, _ := src.currentLabel(); path != "two.txt" || len(h.app.diffTabs.tabs) != 1 || h.app.diffTabs.index("one.txt") >= 0 {
		t.Fatalf("closing the inactive kept diff left %v, showing %q", h.app.diffTabs.tabs, path)
	}
	h.app.openDiffZen()
	h.refresh()
	if !h.app.diffZen {
		t.Fatal("zen diff did not open")
	}
	middleClickTab(t, h.tester, "Diff tab two.txt")
	if _, visible := h.tester.Find("Close zen mode"); visible {
		t.Fatal("the closed zen view is still visible after release")
	}
	if h.app.diffZen || h.app.diffFullscreen {
		t.Fatal("middle-clicking the last preview left the fullscreen diff open")
	}
}

// Every pane that shows a diff carries a zen button; it opens the diff alone in
// a large modal whose X (and Escape) bring the pane back.
func TestZenButtonOpensTheDiffAloneAndEscapeCloses(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	if err := h.tester.Click("Zen mode"); err != nil {
		t.Fatalf("the diff has no zen button: %v", err)
	}
	h.refresh()
	if !h.app.diffZen || !h.app.diffFullscreen {
		t.Fatalf("zen = %v fullscreen = %v", h.app.diffZen, h.app.diffFullscreen)
	}
	if !containsText(h.texts(), "Close zen mode") {
		t.Fatalf("zen mode has no X: %q", h.texts())
	}
	// Nothing of the old full-window chrome: no file list heading, no toolbar.
	if containsText(h.texts(), "Restore diff view") {
		t.Fatalf("zen mode shows the full-window toolbar: %q", h.texts())
	}
	h.press(t, ui.KeyEscape)
	if h.app.diffZen || h.app.diffFullscreen {
		t.Fatal("Escape left zen mode open")
	}
}

func TestZenXClosesAndTheExpandButtonStillOpensTheWholeWindowDiff(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffZen()
	h.refresh()
	if err := h.tester.Click("Close zen mode"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.diffZen || h.app.diffFullscreen {
		t.Fatal("the X left zen mode open")
	}
	h.app.openDiffFullscreen()
	h.refresh()
	if !h.app.diffFullscreen || h.app.diffZen {
		t.Fatalf("expand opened fullscreen=%v zen=%v, want a plain full-window diff", h.app.diffFullscreen, h.app.diffZen)
	}
	// The zen button is not drawn over the full-window diff.
	if _, shown := h.tester.Find("Zen mode"); shown {
		t.Fatal("the full-window diff carries the zen button")
	}
}

// Zen mode takes the whole window: no margin is left around the diff.
func TestZenModeFillsTheWholeWindow(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffZen()
	h.refresh()
	zen, found := h.tester.AccessByRole(ui.RoleDialog, "Zen mode")
	if !found {
		t.Fatal("zen mode is not open")
	}
	if zen.Bounds.X > 1 || zen.Bounds.Y > 1 || zen.Bounds.W < 1278 || zen.Bounds.H < 798 {
		t.Fatalf("zen mode leaves a margin around the diff: %+v", zen.Bounds)
	}
}

// The tabs above a diff stand on the foot of their strip, where the chosen one
// opens into what it shows: a pane that spaces its children apart adds nothing
// under them.
func TestDiffTabsStandOnTheFootOfTheStrip(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	var tab, strip *ui.AccessInfo
	for _, info := range h.tester.AccessAll() {
		info := info
		if info.Role == ui.RoleTab && strings.HasPrefix(info.Name, "Diff tab ") {
			tab = &info
		}
		if info.Role == ui.RoleGroup && info.Name == "Open diffs" {
			strip = &info
		}
	}
	if tab == nil || strip == nil {
		t.Fatalf("no diff tab strip: tab=%v strip=%v", tab != nil, strip != nil)
	}
	gap := strip.Bounds.Y + strip.Bounds.H - (tab.Bounds.Y + tab.Bounds.H)
	if gap < 0 || gap > 1 {
		t.Fatalf("%.1f DIP from the tab to the foot of the strip (tab %+v, strip %+v)", gap, tab.Bounds, strip.Bounds)
	}
}

func TestZenFilesToggleOpensTheFileListOnTheLeft(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffZen()
	h.refresh()
	h.refresh()
	if err := h.tester.Click("Show files"); err != nil {
		t.Fatalf("zen mode has no files toggle: %v", err)
	}
	h.refresh()
	if !h.app.diffZenFiles {
		t.Fatal("the toggle did not open the list")
	}
	if err := h.tester.Click("Hide files"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.diffZenFiles {
		t.Fatal("the toggle did not close the list")
	}
}

// The diff keeps drawing in zen mode, with the file list shut or open.
func TestZenStillDrawsTheDiffBesideTheFileList(t *testing.T) {
	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.openDiffZen()
	for _, open := range []bool{false, true} {
		h.app.diffZenFiles = open
		h.refresh()
		h.refresh()
		if !containsText(h.texts(), "Close zen mode") || len(h.texts()) < 8 {
			t.Fatalf("zen mode drew too little with the list open=%v: %q", open, h.texts())
		}
	}
}

// On macOS zen mode still lies under the traffic lights AppKit draws, so its
// first control starts clear of the room they take.
func TestZenModeLeavesTheMacOSTrafficLightsTheirRoom(t *testing.T) {
	was := systemWindowControls
	systemWindowControls = true
	defer func() { systemWindowControls = was }()

	h := menuTestApp(t)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.tester.SetTitleBar(ui.TitleBar{Height: 40, Left: 72})
	h.app.openDiffZen()
	h.refresh()
	for _, label := range []string{"Show files", "Close zen mode"} {
		control, found := h.tester.Find(label)
		if !found {
			t.Fatalf("zen mode has no %q control", label)
		}
		if control.X < 72 {
			t.Errorf("%q starts at x=%v, under the traffic lights ending at 72", label, control.X)
		}
	}
}

// The find bar opens in the corner of the zen button, which makes way for it.
func TestZenButtonMakesWayForTheDiffFindBar(t *testing.T) {
	h := menuTestApp(t)
	if h.app.zenInToolbar() {
		t.Skip("on Changes the zen button sits in the toolbar, clear of the find bar")
	}
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	if _, shown := h.tester.Find("Zen mode"); !shown {
		t.Fatal("the diff has no zen button")
	}
	h.app.diffState.Find("one")
	h.refresh()
	h.refresh()
	if _, shown := h.tester.Find("Zen mode"); shown {
		t.Fatal("the zen button is drawn over the find bar")
	}
}
