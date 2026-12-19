package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Choosing "All branches" in the filter's branch field leaves the branch empty,
// also after another branch was typed or chosen.
func TestFilterBranchFieldAllowsChoosingAllBranches(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key2)
	h.settle(t)
	h.app.openCommitFilter(sectionGraph)
	h.refresh()
	if err := h.tester.Click("Filter by branch"); err != nil {
		t.Fatalf("open the branch field: %v", err)
	}
	h.refresh()
	if err := h.tester.Click("All branches"); err != nil {
		t.Fatalf("choose All branches: %v", err)
	}
	h.refresh()
	if got := h.app.commitQueryFor(sectionGraph).draft.Branch; got != "" {
		t.Fatalf("the branch is %q after choosing All branches", got)
	}
}

func TestFilterBranchFieldAllBranchesFromAnEmptyField(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, ui.Key2)
	h.settle(t)
	h.app.commitQueryFor(sectionGraph).applied.Branch = ""
	h.app.openCommitFilter(sectionGraph)
	h.refresh()
	if err := h.tester.Click("Filter by branch"); err != nil {
		t.Fatalf("open the branch field: %v", err)
	}
	h.refresh()
	if err := h.tester.Click("All branches"); err != nil {
		t.Fatalf("choose All branches: %v", err)
	}
	h.refresh()
	if got := h.app.commitQueryFor(sectionGraph).draft.Branch; got != "" {
		t.Fatalf("the branch is %q after choosing All branches", got)
	}
	field, ok := h.tester.AccessNamed("Filter by branch")
	if !ok || field.Value != "All branches" {
		t.Fatalf("the branch field says %q, want All branches", field.Value)
	}
}
