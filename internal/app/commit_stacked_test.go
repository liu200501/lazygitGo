package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommitDetailsBelowTheList(t *testing.T) {
	for _, section := range []int{sectionGraph, sectionHistory} {
		h, _ := historyHarness(t)
		h.app.pathUserData = t.TempDir()
		h.openSection(t, section)
		h.app.toggleCommitsStacked()
		h.app.changed()
		h.settle(t)
		h.refresh()
		list, ok := h.tester.Find("Initial commit")
		tab, tabbed := h.tester.AccessByRole(ui.RoleTab, "Changes")
		if !ok || !tabbed || tab.Bounds.Y <= list.Y+list.H {
			t.Fatalf("the details are not below the list: %v, %v", list, tab.Bounds)
		}
		if !h.reads("Existing body") || h.tester.HasText("one.txt") {
			t.Fatalf("the Commit tab shows %q", h.texts())
		}
		dir := os.Getenv("MYGO_SHOTS")
		shot := func(name string) {
			if dir != "" {
				saveScreenshot(t, dir, "stacked-"+workspaceSectionIDs[section]+"-"+name, h.tester)
			}
		}
		shot("commit")
		h.app.focusPane("commit-files")
		h.app.changed()
		h.settle(t)
		h.refresh()
		if h.app.commitDetailTab != commitTabChanges || !h.tester.HasText("one.txt") {
			t.Fatalf("going to the files leaves the details on %q", h.texts())
		}
		if h.app.keyboardFocus != "" {
			t.Fatal("the files never got the focus")
		}
		shot("changes")
		if saved := loadAppSettings(h.app.dataDir()); !saved.CommitsStacked {
			t.Fatal("the arrangement was not kept")
		}
		h.app.toggleCommitsStacked()
		h.app.changed()
		h.settle(t)
		h.refresh()
		if _, tabbed := h.tester.AccessByRole(ui.RoleTab, "Changes"); tabbed || !h.tester.HasText("one.txt") {
			t.Fatal("the details did not go back beside the list")
		}
	}
}

func TestBranchCommitDetailsBelowTheList(t *testing.T) {
	h, _ := branchCommitHarness(t, false)
	h.app.pathUserData = t.TempDir()
	h.app.toggleCommitsStacked()
	h.app.changed()
	h.settle(t)
	h.refresh()
	list, ok := h.tester.Find("Initial commit")
	tab, tabbed := h.tester.AccessByRole(ui.RoleTab, "Changes")
	if !ok || !tabbed || tab.Bounds.Y <= list.Y+list.H {
		t.Fatalf("the details are not below the list: %v, %v", list, tab.Bounds)
	}
	if h.tester.HasText("one.txt") {
		t.Fatal("the Commit tab shows the files too")
	}
	h.app.focusPane("branch-files")
	h.app.changed()
	h.settle(t)
	h.refresh()
	if h.app.commitDetailTab != commitTabChanges || h.app.keyboardFocus != "" {
		t.Fatalf("the files never got the focus: tab %d, waiting for %q", h.app.commitDetailTab, h.app.keyboardFocus)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "stacked-branches", h.tester)
	}
}
