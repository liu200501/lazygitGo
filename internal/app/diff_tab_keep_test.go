package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitTabs is the diff tab strip of a commit's details, over three files.
func commitTabs(t *testing.T) (*app, *ui.Tester, func(int)) {
	t.Helper()
	a := newApp(nil)
	a.workspaceTab = sectionHistory
	a.commitFiles = []repository.CommitFile{{Path: "a.go"}, {Path: "b.go"}, {Path: "c.go"}}
	a.selectedCommitFile = 0
	tt := ui.NewTester(a.drawDiffTabStrip, 800, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt, func(file int) {
		a.selectedCommitFile = file
		redraw()
		tt.Frame()
	}
}

func shownTabs(a *app) []string {
	var tabs []string
	for _, tab := range a.diffTabs.tabs {
		if tab.kept {
			tabs = append(tabs, tab.label+" kept")
		} else {
			tabs = append(tabs, tab.label)
		}
	}
	return tabs
}

// doubleClickTab makes both presses, as the first one chooses the tab.
func doubleClickTab(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click("Diff tab " + label); err != nil {
		t.Fatal(err)
	}
	doubleClickAt(t, tt, "Diff tab "+label)
	tt.Frame()
}

func TestDiffTabDoubleClickKeepsAndReleases(t *testing.T) {
	a, tt, choose := commitTabs(t)
	want := func(tabs ...string) {
		t.Helper()
		if got := shownTabs(a); !slices.Equal(got, tabs) {
			t.Fatalf("tabs are %q, want %q", got, tabs)
		}
	}

	doubleClickTab(t, tt, "a.go")
	want("a.go kept")
	choose(1)
	want("a.go kept", "b.go")

	// Releasing a tab makes it the only temporary one, which the next file
	// replaces.
	doubleClickTab(t, tt, "a.go")
	want("a.go")
	if a.selectedCommitFile != 0 {
		t.Fatalf("file %d is shown", a.selectedCommitFile)
	}
	choose(2)
	want("c.go")

	doubleClickTab(t, tt, "c.go")
	choose(1)
	want("c.go kept", "b.go")
}

// shownWhole says a tab is wholly inside the window.
func shownWhole(tt *ui.Tester, label string, width float32) bool {
	r, ok := tt.Find("Diff tab " + label)
	return ok && r.X >= 0 && r.X+r.W <= width
}

// Tabs that do not fit are reached by scrolling, and clicking one shows its file.
func TestDiffTabsScrollAndSwitch(t *testing.T) {
	const width = 470
	a := newApp(nil)
	a.workspaceTab = sectionHistory
	files := []string{"keyboard_commands.go", "stash_identity_test.go", "session.go", "view_stash.go"}
	for _, file := range files {
		a.commitFiles = append(a.commitFiles, repository.CommitFile{Path: file})
	}
	a.selectedCommitFile = 0
	tt := ui.NewTester(a.drawDiffTabStrip, width, 200)
	defer tt.Close()
	choose := func(file int) {
		a.selectedCommitFile = file
		redraw()
		tt.Frame()
		tt.Frame()
	}
	for i, file := range files {
		choose(i)
		a.setDiffTabKept(file, true)
		tt.Frame()
		tt.Frame()
	}
	last := files[len(files)-1]
	if !shownWhole(tt, last, width) {
		t.Fatal("the chosen file's tab is out of sight")
	}
	choose(0)
	if !shownWhole(tt, files[0], width) || shownWhole(tt, last, width) {
		t.Fatal("choosing the first file did not bring its tab back")
	}

	if err := tt.Click("Diff tab " + files[1]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selectedCommitFile != 1 {
		t.Fatalf("clicking the second tab shows file %d", a.selectedCommitFile)
	}

	// A touchpad scrolls sideways, a mouse wheel up and down.
	choose(0)
	for _, by := range []ui.Point{{X: 2000}, {Y: 2000}} {
		tt.Scroll(ui.Point{X: 200, Y: 15}, by.X, by.Y)
		tt.Frame()
		if !shownWhole(tt, last, width) {
			t.Fatalf("scrolling by %v did not reach the last tab", by)
		}
		tt.Scroll(ui.Point{X: 200, Y: 15}, -by.X, -by.Y)
		tt.Frame()
		if !shownWhole(tt, files[0], width) {
			t.Fatalf("scrolling back by %v did not reach the first tab", by)
		}
	}
}
