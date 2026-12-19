package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Enter in the rename field renames the branch, as the Rename button beside it
// does; it used to do nothing.
func TestEnterInTheBranchRenameFieldRenamesTheBranch(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionBranches
	h.refresh()
	h.settle(t)
	if err := h.tester.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("New branch name"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type("renamed-by-enter")
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	h.settle(t)
	renamed := func() bool {
		for _, call := range calls.all() {
			if len(call) > 7 && call[:7] == "rename:" && call[len(call)-len(">renamed-by-enter"):] == ">renamed-by-enter" {
				return true
			}
		}
		return false
	}
	// The rename runs in the background; settle does not know it is coming.
	h.waitFor(t, "the branch rename", renamed)
	found := renamed()
	if !found {
		t.Fatalf("Enter did not rename the branch: calls=%v confirm=%v", calls.all(), h.app.confirm != nil)
	}
}
