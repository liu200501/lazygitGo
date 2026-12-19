package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A worktree's changes can be reviewed in the whole window like a commit's: the
// diff header carries Expand, and the full-window view lists the worktree's
// files and follows the diff's read.
func TestWorktreeChangesExpandToTheWholeWindow(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.workspaceTab = sectionWorktrees
	a.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature", Modified: 2}}
	a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	state := &a.worktreeChanges
	state.files = []repository.CommitFile{{Path: "one.txt", Status: "M"}, {Path: "two.txt", Status: "A"}}
	state.selected, state.selectedRow = 0, 0
	state.diffPath, state.diffState = "one.txt", &editor.DiffState{}
	state.diffLoading = true

	shown, ok := a.activeDiff()
	if !ok || shown.path != "one.txt" || shown.subtitle != "feature" {
		t.Fatalf("active worktree diff = %+v, ok=%v", shown, ok)
	}
	if !a.activeDiffLoading() {
		t.Error("the full-window view ignores the worktree diff's read")
	}
	state.diffError = "boom"
	if a.activeDiffError() != "boom" {
		t.Error("the full-window view ignores the worktree diff's failure")
	}
	files := a.fullscreenDiffFiles()
	if len(files) != 2 || !files[0].current || files[1].current {
		t.Fatalf("full-window files = %+v, want both worktree files with the first current", files)
	}
	files[1].choose()
	if state.selected != 1 {
		t.Fatalf("choosing a file in the full-window list selected %d, want 1", state.selected)
	}
	a.openDiffFullscreen()
	if !a.diffFullscreen {
		t.Fatal("Expand did not open the full-window diff")
	}
}

// Reflog entries are commits, so their full-window view lists their files too.
func TestReflogFullscreenListsTheCommitFiles(t *testing.T) {
	h, _ := reflogHarness(t)
	h.app.commitFiles = []repository.CommitFile{{Path: "a.go", Status: "M"}}
	h.app.selectedCommitFile = 0
	if files := h.app.fullscreenDiffFiles(); len(files) != 1 || files[0].label != "a.go" {
		t.Fatalf("reflog full-window files = %+v", files)
	}
}
