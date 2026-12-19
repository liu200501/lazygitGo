package app

import "testing"

// The merge confirmation offers the methods, and runs the one chosen.
func TestMergeConfirmationRunsTheChosenMethod(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.confirmMergeBranch(h.app.snapshot.Branches[1])
	h.refresh()
	if err := h.tester.Click("Squash"); err != nil {
		t.Fatalf("choose squash: %v", err)
	}
	h.tester.Frame()
	h.clickButton(t, "Merge")
	h.waitForCall(t, calls, "merge-squash:feature")
}

func TestCommitSearchReadsAPath(t *testing.T) {
	filter, explicit := parseCommitSearch(`fix path:"src/my app"`)
	if filter.Path != "src/my app" || filter.Query != "fix" || !explicit {
		t.Fatalf("parsed %+v, explicit %v", filter, explicit)
	}
	if !commitFilterNarrows(filter) {
		t.Fatal("a path does not narrow the list")
	}
}
