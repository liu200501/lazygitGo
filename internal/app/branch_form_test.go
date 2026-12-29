package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The plus beside Local branches opens one modal that names the new branch
// and the local branch it starts from; Escape closes it, and Create makes it
// from the chosen branch.
func TestBranchCreateModalPicksTheBase(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.openSection(t, sectionBranches)
	if err := h.tester.Click("New branch"); err != nil {
		t.Fatalf("open the branch form: %v", err)
	}
	h.refresh()
	if !h.app.showBranchForm {
		t.Fatal("the New branch button opened no modal")
	}
	if h.app.newBranchBase != "main" {
		t.Fatalf("the form starts from %q, want the checked out branch", h.app.newBranchBase)
	}
	for _, want := range []string{"Create Branch", "Branch name", "From branch", "Create branch"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("the branch modal is missing %q: %q", want, h.texts())
		}
	}

	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.showBranchForm {
		t.Fatal("Escape did not close the branch modal")
	}

	// Reopen, type the name into the focused field, and choose the base
	// branch from the select with the keyboard.
	if err := h.tester.Click("New branch"); err != nil {
		t.Fatalf("reopen the branch form: %v", err)
	}
	h.refresh()
	h.tester.Type("topic")
	h.refresh()
	if err := h.tester.Click("Base branch"); err != nil {
		t.Fatalf("open the base branch list: %v", err)
	}
	h.refresh()
	h.tester.Key(0, ui.KeyDown)
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if h.app.newBranchBase != "feature" {
		t.Fatalf("the base branch picker chose %q, want feature", h.app.newBranchBase)
	}
	if err := h.tester.Click("Create branch"); err != nil {
		t.Fatalf("create the branch: %v", err)
	}
	h.waitFor(t, "the branch to be created", func() bool {
		return calls.has("branch:topic:feature")
	})
}

// With the switch off the branch is made from the chosen one and nothing is
// checked out; the next time the form opens, the switch is on again.
func TestBranchCreateModalCanStayOnTheCurrentBranch(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.session = branchMenuSession{fakeSession: h.app.session.(fakeSession)}
	h.openSection(t, sectionBranches)
	h.app.openBranchForm("feature")
	h.refresh()
	if !h.tester.HasText("The new branch starts at this branch and is checked out.") {
		t.Fatalf("the form does not say it checks the branch out: %q", h.texts())
	}
	h.tester.Type("topic")
	if err := h.tester.Click("Check out the new branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText("You stay on the current branch, and your files do not change.") {
		t.Fatalf("the form does not say the branch stays: %q", h.texts())
	}
	if err := h.tester.Click("Create branch"); err != nil {
		t.Fatal(err)
	}
	h.waitForCall(t, calls, "add-branch:topic:feature")
	if calls.has("branch:topic:feature") {
		t.Fatal("the branch was checked out")
	}
	h.waitFor(t, "the form to close", func() bool { return !h.app.showBranchForm && !h.app.actionBusy })
	h.app.openBranchForm("")
	if h.app.newBranchStay {
		t.Fatal("the form remembered to stay")
	}
}
