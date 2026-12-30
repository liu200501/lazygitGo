package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	"github.com/egoist/mygo/ui"
)

func TestWorkbenchScanFolder(t *testing.T) {
	repo, _ := workbenchFixture(t)
	root := filepath.Dir(repo)
	for _, name := range []string{"omega", "beta"} {
		path := filepath.Join(root, "team", name)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		workbenchGit(t, path, "init", "-q", "-b", "main")
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	redraw()
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("Scan folder")
	finishFrames(tt)
	if _, ok := tt.Find("Workbench header"); !ok {
		t.Fatal("scan replaced Workbench")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workbench-scan-start", tt)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if w.scan != nil {
		t.Fatal("escape left scan open")
	}
	scan := func() {
		t.Helper()
		click("Scan folder")
		click("Folder path")
		tt.Type(root)
		tt.Frame()
		click("Scan")
		updated.pump(t, tt, "scan", func() bool { return w.scan != nil && w.scan.done })
		if len(w.scan.choices) != 2 || w.scan.existing != 1 || len(w.repos) != 1 {
			t.Fatalf("review: %+v", w.scan)
		}
	}
	scan()
	click("Cancel")
	if w.scan != nil || len(w.repos) != 1 {
		t.Fatal("cancel imported repositories")
	}
	scan()
	click("Select all")
	if w.scan.selected() != 0 {
		t.Fatal("select all failed")
	}
	click("beta")
	if w.scan.selected() != 1 {
		t.Fatal("single selection failed")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workbench-scan", tt)
	}
	click("Add selected")
	if w.scan != nil || len(w.repos) != 2 || w.repos[1].Path != workbench.CleanPath(filepath.Join(root, "team", "beta")) {
		t.Fatalf("selected repository not imported: %+v", w.repos)
	}
	updated.pump(t, tt, "read imported repository", func() bool { return w.repos[1].Meta.At != 0 })
}

func TestWorkbenchScanHomeInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	target := filepath.Join(home, "work")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.showWorkbench()
	w := s.activeApp().workbench
	t.Cleanup(s.activeApp().stopWorkbench)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	for _, input := range []string{"~/work", "\u200b~/work", "～/work", "~/missing"} {
		click("Scan folder")
		click("Folder path")
		tt.Type(input)
		tt.Frame()
		click("Scan")
		updated.pump(t, tt, "scan", func() bool { return !w.scan.busy })
		if input == "~/missing" {
			if w.scan.problem == "" || w.scan.root != input {
				t.Fatalf("failed scan must preserve input: %+v", w.scan)
			}
		} else if w.scan.problem != "" || !w.scan.done || w.scan.root != workbench.CleanPath(target) {
			t.Fatalf("scan %q: %+v", input, w.scan)
		}
		click("Cancel")
	}
}

func TestWorkbenchScanMergesBatchesWithoutResettingSelections(t *testing.T) {
	w := newWorkbenchState(workbenchMemory{})
	w.repos = []workbench.Repo{{ID: "known", Path: "/existing"}}
	w.config.Removed = []string{"/removed"}
	scan := new(workbenchScan)
	scan.merge(w, []workbench.Repo{{ID: "known", Path: "/linked"}, {ID: "repo", Path: "/z-linked"}, {ID: "other", Path: "/other"}})
	choice := scan.choices[1]
	choice.selected = false
	scan.merge(w, []workbench.Repo{{ID: "known", Path: "/existing"}, {ID: "repo", Path: "/a-main"}, {ID: "removed", Path: "/removed"}})
	if scan.existing != 1 || len(scan.choices) != 3 || scan.choices[0] != choice || choice.path != "/a-main" || choice.selected || scan.selected() != 1 {
		t.Fatalf("inconsistent scan results %+v", scan)
	}
}
