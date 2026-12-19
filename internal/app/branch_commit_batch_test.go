package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Branches page checks commits as History does, and keeps each branch's
// choice to itself: another branch's commits may be copied, not rewritten.
func TestBranchCommitsBatchSelection(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionBranches
	a.state = stateReady
	a.snapshot = repository.Snapshot{
		Root: "/work/project", Branch: "main",
		Branches: []repository.Branch{{Name: "main", Head: true}},
	}
	a.branchCommits = []repository.Commit{
		{Hash: "aaaaaaaa", ShortHash: "aaaaaaa", Subject: "newest"},
		{Hash: "bbbbbbbb", ShortHash: "bbbbbbb", Subject: "older"},
	}
	a.branchCommitsBranch = "main"
	tt := ui.NewTester(a.branchesView, 1400, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Click("Select multiple commits"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	box, ok := tt.Find("Select commit for batch actions")
	if !ok {
		t.Fatalf("the commit rows have no checkboxes: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
	if got := a.selectedCommitsForBatch(); len(got) != 1 || got[0].Hash != "aaaaaaaa" {
		t.Fatalf("checked %v", got)
	}
	if _, ok := tt.Find("Batch actions"); !ok || !a.batchCanRewrite() {
		t.Fatalf("the checked-out branch offers no batch actions: %q", tt.Texts())
	}
	// History has its own choice, and another branch starts with none.
	a.workspaceTab = sectionHistory
	if a.commitSelecting() {
		t.Fatal("History took over the branch's selection")
	}
	a.workspaceTab, a.branchCommitsBranch = sectionBranches, "other"
	if a.commitSelecting() || a.batchCanRewrite() {
		t.Fatal("another branch kept the selection, or may be rewritten")
	}
}
