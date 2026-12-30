package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// layoutShell is a window on its picker page, as a launch with this data
// folder opens it.
func layoutShell(t *testing.T, dir string) *shell {
	t.Helper()
	s := newShell(pathOpener{snapshot: repository.Snapshot{Branch: "main"}})
	s.pathUserData = dir
	s.loadLayout()
	updates := queueUpdates(s)
	s.start("")
	settleUpdates(t, updates)
	return s
}

func TestLayoutOutlivesARestart(t *testing.T) {
	dir := quietTempDir(t)
	s := layoutShell(t, dir)
	a := s.activeApp()
	s.pullSettings()
	s.saveLayout()
	if _, err := os.Stat(s.layoutPath()); !os.IsNotExist(err) {
		t.Fatalf("an untouched layout must not be written: %v", err)
	}
	a.navPaneWidth, a.filePaneWidth, a.term.percent = 260, 512, 45
	a.navPaneCollapsed, a.workspacePaneCollapsed[sectionHistory] = true, true
	a.fileTreeMode, a.recentSortByName = false, true
	s.pullSettings()
	// The first share is the terminal's own default; the next is a drag.
	a.term.percent = 60
	s.shutdown()

	b := layoutShell(t, dir).activeApp()
	if b.navPaneWidth != 260 || b.filePaneWidth != 512 || b.term.percent != 60 ||
		!b.navPaneCollapsed || !b.workspacePaneCollapsed[sectionHistory] || b.fileTreeMode || !b.recentSortByName {
		t.Fatalf("restored sidebar=%v/%v list=%v/%v terminal=%v tree=%v byName=%v", b.navPaneWidth, b.navPaneCollapsed,
			b.filePaneWidth, b.workspacePaneCollapsed[sectionHistory], b.term.percent, b.fileTreeMode, b.recentSortByName)
	}
	if b.changesPaneWidth != defaultSidePaneWidth {
		t.Fatalf("a pane nobody moved = %v, want the default", b.changesPaneWidth)
	}
	var saved map[string]json.RawMessage
	if err := readWorkspaceData(filepath.Join(dir, "layout.json"), &saved); err != nil || len(saved) != 7 {
		t.Fatalf("saved %v, %v; want only the 7 changes", saved, err)
	}
}

func TestLayoutIsSharedByTabs(t *testing.T) {
	s := layoutShell(t, quietTempDir(t))
	first := s.activeApp()
	first.navPaneWidth = 250
	s.showWorkbench()
	second := s.activeApp()
	if second == first || second.navPaneWidth != 250 {
		t.Fatalf("a new tab's sidebar = %v, want the first tab's", second.navPaneWidth)
	}
	second.navPaneWidth = 310
	second.workbench.mem.sortBy, second.workbench.mem.sortDesc = "name", true
	s.activate(0)
	if first.navPaneWidth != 310 {
		t.Fatalf("back on the first tab the sidebar = %v, want 310", first.navPaneWidth)
	}
	again := newWorkbenchState(workbenchMemory{})
	first.workbench = again
	s.pushLayout(first)
	if again.mem.sortBy != "name" || !again.mem.sortDesc {
		t.Fatalf("workbench sort = %q/%v", again.mem.sortBy, again.mem.sortDesc)
	}
}

func TestLayoutLeavesOutWhatMaximizingFolds(t *testing.T) {
	for name, maximize := range map[string]func(*app){
		"pane":  func(a *app) { a.workspaceTab = sectionBranches; a.toggleMaximizePane() },
		"graph": func(a *app) { a.workspaceTab = sectionGraph; a.toggleMaximizeGraph() },
	} {
		t.Run(name, func(t *testing.T) {
			s := layoutShell(t, quietTempDir(t))
			a := s.activeApp()
			maximize(a)
			if !a.navPaneCollapsed {
				t.Fatal("maximizing folds the sidebar")
			}
			s.pullSettings()
			if len(s.layout) != 0 {
				t.Fatalf("remembered %v", s.layout)
			}
			a.shutdown()
			if a.navPaneCollapsed || a.graphDetailCollapsed || a.branchCommitsCollapsed {
				t.Fatal("closing a maximized page leaves its panes folded")
			}
			s.pullSettings()
			if len(s.layout) != 0 {
				t.Fatalf("remembered after closing %v", s.layout)
			}
		})
	}
}

func TestLayoutLeavesOutTheWorkbenchsOwnMoves(t *testing.T) {
	s := layoutShell(t, quietTempDir(t))
	s.showWorkbench()
	w := s.activeApp().workbench
	w.mem.listPercent, w.autoPercent = 61, 61
	s.pullSettings()
	w.listBeforeDiff, w.mem.listPercent = 61, 30
	s.pullSettings()
	w.split.active, w.mem.listPercent = true, 44
	s.pullSettings()
	if len(s.layout) != 0 {
		t.Fatalf("remembered %v", s.layout)
	}
	w.split.active, w.listBeforeDiff, w.mem.listPercent = false, 0, 50
	s.pullSettings()
	if string(s.layout["workbench.list"]) != "50" {
		t.Fatalf("a dragged divider = %s", s.layout["workbench.list"])
	}
}

func TestLayoutIgnoresDamage(t *testing.T) {
	dir := quietTempDir(t)
	path := filepath.Join(dir, "layout.json")
	for _, data := range []string{`{not json`, `null`,
		`{"sidebar.width":-4,"list.width":"wide","terminal.percent":400,"files.tree":3,"gone":1}`} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		s := layoutShell(t, dir)
		a := s.activeApp()
		if a.navPaneWidth != navPaneDefault || a.filePaneWidth != 450 || a.term.percent != 0 || !a.fileTreeMode {
			t.Fatalf("%s: sidebar=%v list=%v terminal=%v tree=%v", data, a.navPaneWidth, a.filePaneWidth, a.term.percent, a.fileTreeMode)
		}
		a.navPaneWidth = 240
		s.pullSettings() // must not panic on a null file
	}
}

func TestLayoutKeysAreUnique(t *testing.T) {
	a := newApp(pathOpener{})
	a.workbench = newWorkbenchState(workbenchMemory{})
	seen := map[string]bool{}
	for _, field := range a.layoutFields() {
		if seen[field.key] {
			t.Errorf("%q is used twice", field.key)
		}
		seen[field.key] = true
	}
}
