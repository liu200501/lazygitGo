package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"os"
	"path/filepath"
	"testing"
)

func TestChangesFileCountsAreAlwaysVisibleInGreenAndRed(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "selected.txt", Status: " M", Unstaged: true, Tracked: true, LinesAdded: 2, LinesDeleted: 1},
		{Path: "work.txt", Status: " M", Unstaged: true, Tracked: true, LinesAdded: 100, LinesDeleted: 10},
		{Path: "new.txt", Status: "??", Unstaged: true},
	})
	row, ok := h.tester.Find("work.txt")
	if !ok {
		t.Fatalf("the changes list has no work.txt: %q", h.texts())
	}
	for _, label := range []string{"+100", "−10", "+0", "−0"} {
		if _, ok := h.tester.Find(label); !ok {
			t.Fatalf("an unhovered file has no persistent %q count: %q", label, h.texts())
		}
	}
	theme := themeForSettings(h.app.settings, true)
	// Each side is plain text in the count's own color, laid out side by
	// side in the file's statistics row.
	stats, ok := h.tester.Find("Diff statistics for work.txt: 100 additions, 10 deletions")
	if !ok || stats.X <= row.X || stats.W <= 0 {
		t.Fatalf("the file has no right-side numeric statistics: %+v, found=%v", stats, ok)
	}
	if !rectHasColor(h.tester, "Diff statistics for work.txt: 100 additions, 10 deletions", theme.Success) {
		t.Error("the additions are not drawn in the theme's success color")
	}
	if !rectHasColor(h.tester, "Diff statistics for work.txt: 100 additions, 10 deletions", theme.Danger) {
		t.Error("the deletions are not drawn in the theme's danger color")
	}

	// Hovering reveals actions, but must not be what reveals or hides counts.
	h.tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	h.tester.Frame()
	h.tester.MoveTo(ui.Point{X: 2, Y: 2})
	h.tester.Frame()
	for _, label := range []string{"+100", "−10"} {
		if !h.tester.HasText(label) {
			t.Fatalf("leaving the row hid its persistent %q count", label)
		}
	}
}

func TestUnstageAllRefreshesTrackedLineCounts(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "tracked.txt")
	runGitIn(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "tracked.txt")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = sectionChanges
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the staged file's statistics", func() bool {
		return len(a.snapshot.Files) == 1 && a.snapshot.Files[0].Staged &&
			a.snapshot.Files[0].LinesAdded == 2 && a.snapshot.Files[0].LinesDeleted == 1
	})
	if err := h.tester.Click("Unstage all changes"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the unstaged snapshot and its refreshed statistics", func() bool {
		return !a.actionBusy && len(a.snapshot.Files) == 1 &&
			!a.snapshot.Files[0].Staged && a.snapshot.Files[0].Unstaged &&
			a.snapshot.Files[0].LinesAdded == 2 && a.snapshot.Files[0].LinesDeleted == 1
	})
	h.tester.Frame()
	for _, label := range []string{"+2", "−1"} {
		if !h.tester.HasText(label) {
			t.Fatalf("unstage all did not show the tracked file's %q count: %q", label, h.texts())
		}
	}
	h.waitFor(t, "the selected file's refreshed unstaged diff", func() bool {
		return a.diffState != nil && !a.diffLoading && a.diffKind == "Unstaged"
	})
}

func TestCommitFileRowsCarryTheirChangeCounts(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	path, ok := h.tester.Find("one.txt")
	if !ok {
		t.Fatalf("the commit has no one.txt row: %q", h.texts())
	}
	for _, label := range []string{"+8", "−2"} {
		if !h.tester.HasText(label) {
			t.Fatalf("the commit file has no %q count: %q", label, h.texts())
		}
	}
	stats, ok := h.tester.Find("Diff statistics for one.txt: 8 additions, 2 deletions")
	if !ok || stats.X <= path.X || stats.W <= 0 {
		t.Fatalf("the numeric statistics sit at %+v beside the path at %+v", stats, path)
	}
}

func TestPartialStageRefreshesRemainingUnstagedLineCounts(t *testing.T) {
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	path := filepath.Join(dir, "tracked.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "tracked.txt")
	runGitIn(t, dir, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("one\nTWO\nthree\nfour\nfive\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = sectionChanges
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the original unstaged diff", func() bool {
		return a.diffState != nil && !a.diffLoading && len(a.snapshot.Files) == 1 &&
			a.snapshot.Files[0].LinesAdded == 3 && a.snapshot.Files[0].LinesDeleted == 1
	})

	// Stage only the replacement, leaving the two added lines unstaged.
	a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, true)
	h.refresh()
	if err := h.tester.Click("Stage selected lines"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the partially staged snapshot", func() bool {
		return !a.actionBusy && len(a.snapshot.Files) == 1 &&
			a.snapshot.Files[0].Staged && a.snapshot.Files[0].Unstaged
	})
	h.waitFor(t, "the remaining unstaged line counts", func() bool {
		h.refresh()
		return h.tester.HasText("Diff statistics for tracked.txt: 2 additions, 0 deletions") &&
			h.tester.HasText("Diff statistics for tracked.txt: 1 additions, 1 deletions")
	})
}
