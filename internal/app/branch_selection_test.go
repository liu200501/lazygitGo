package app

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func branchSelectionApp(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.snapshot.Branches = append(h.app.snapshot.Branches,
		repository.Branch{Name: "stale-one", DisplayName: "stale-one", Subject: "Old work"},
		repository.Branch{Name: "stale-two", DisplayName: "stale-two", Subject: "More old work"})
	h.app.branchRowsVersion++
	h.press(t, sectionKeys[sectionBranches])
	return h, calls
}

func TestRightClickChoosesTheBranchRowItOpensTheMenuOn(t *testing.T) {
	h, _ := branchSelectionApp(t)
	h.app.selectBranchRow(0)
	h.refresh()

	h.rightClick(t, "feature")
	if got := h.app.snapshot.Branches[h.app.selectedBranch].Name; got != "feature" {
		t.Fatalf("right-clicking feature left %q chosen", got)
	}
	h.requireMenuLabels(t, "Checkout", "Delete branch", "Force delete branch", "Select for batch actions")
}

func TestBatchDeleteAsksFirstAndSkipsTheCheckedOutBranch(t *testing.T) {
	h, calls := branchSelectionApp(t)
	for _, name := range []string{"main", "stale-one", "stale-two"} {
		h.app.toggleBranchForBatch(name)
	}
	if !h.app.branchSelectionMode {
		t.Fatal("choosing a branch did not turn batch selection on")
	}

	h.app.confirmDeleteSelectedBranches(false)
	if h.app.confirm == nil || h.app.confirm.title != "Delete Branches" {
		t.Fatalf("no confirmation before a batch delete: %+v", h.app.confirm)
	}
	for _, want := range []string{"stale-one", "stale-two", "checked-out branch is skipped"} {
		if !strings.Contains(h.app.confirm.detail, want) {
			t.Fatalf("the confirmation does not mention %q: %q", want, h.app.confirm.detail)
		}
	}
	if strings.Contains(h.app.confirm.detail, "main") && !strings.Contains(h.app.confirm.detail, "checked-out") {
		t.Fatalf("the checked-out branch is listed for deletion: %q", h.app.confirm.detail)
	}
	if calls.has("delete-branch:") {
		t.Fatalf("a branch was deleted before the confirmation was accepted: %v", calls.calls)
	}

	h.refresh()
	h.acceptConfirmation(t, "Delete Branches")
	h.waitForCall(t, calls, "delete-branch:stale-one:false")
	h.waitForCall(t, calls, "delete-branch:stale-two:false")
	if calls.has("delete-branch:main") {
		t.Fatalf("the checked-out branch was deleted: %v", calls.calls)
	}
	h.waitFor(t, "the selection to clear", func() bool { return !h.app.branchSelectionMode })
}

// Unmerged branches in a batch are not an error: the merged ones go, and the
// unmerged ones come back as their own force-delete question.
func TestBatchDeleteOffersToForceTheUnmergedBranches(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.snapshot.Branches = append(h.app.snapshot.Branches,
		repository.Branch{Name: "unmerged-a", DisplayName: "unmerged-a"},
		repository.Branch{Name: "unmerged-b", DisplayName: "unmerged-b"})
	h.app.branchRowsVersion++
	for _, name := range []string{"stale-one", "unmerged-a", "unmerged-b"} {
		h.app.toggleBranchForBatch(name)
	}
	h.app.confirmDeleteSelectedBranches(false)
	h.refresh()
	h.acceptConfirmation(t, "Delete Branches")
	h.waitForCall(t, calls, "delete-branch:stale-one:false")
	h.waitFor(t, "the force question", func() bool {
		return h.app.confirm != nil && h.app.confirm.title == "Force Delete Branches"
	})
	if h.app.actionError != "" {
		t.Fatalf("unmerged branches were reported as an error: %q", h.app.actionError)
	}
	detail := h.app.confirm.detail
	for _, want := range []string{"unmerged-a", "unmerged-b"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("the force question does not name %q: %q", want, detail)
		}
	}
	if strings.Contains(detail, "stale-one") {
		t.Fatalf("a branch that was deleted is offered again: %q", detail)
	}
	h.refresh()
	h.acceptConfirmation(t, "Force Delete Branches")
	h.waitForCall(t, calls, "delete-branch:unmerged-a:true")
	h.waitForCall(t, calls, "delete-branch:unmerged-b:true")
}

func TestBatchForceDeleteUsesForceAndItsOwnConfirmation(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.toggleBranchForBatch("stale-one")
	h.app.toggleBranchForBatch("feature")

	h.app.confirmDeleteSelectedBranches(true)
	if h.app.confirm == nil || h.app.confirm.title != "Force Delete Branches" || !h.app.confirm.destructive {
		t.Fatalf("force delete did not ask with its own destructive confirmation: %+v", h.app.confirm)
	}
	h.refresh()
	h.acceptConfirmation(t, "Force Delete Branches")
	h.waitForCall(t, calls, "delete-branch:feature:true")
	h.waitForCall(t, calls, "delete-branch:stale-one:true")
}

func TestBatchDeleteRemoteBranchesAsksFirst(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.toggleRemoteBranchForBatch("origin/feature/menus")
	if got := h.app.selectedRemoteBranches(); len(got) != 1 || got[0].ref() != "origin/feature/menus" {
		t.Fatalf("selected remote branches = %v", got)
	}
	h.app.confirmDeleteSelectedRemoteBranches()
	if h.app.confirm == nil || h.app.confirm.title != "Delete Remote Branches" {
		t.Fatalf("no confirmation before deleting remote branches: %+v", h.app.confirm)
	}
	if calls.has("delete-remote-branch:") {
		t.Fatalf("a remote branch was deleted before the confirmation: %v", calls.calls)
	}
	h.refresh()
	h.acceptConfirmation(t, "Delete Remote Branches")
	h.waitForCall(t, calls, "delete-remote-branch:origin:feature/menus")
}

func TestBranchSelectionButtonAndMenuToggleBatchMode(t *testing.T) {
	h, _ := branchSelectionApp(t)
	if err := h.tester.Click("Select multiple branches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.branchSelectionMode {
		t.Fatal("the toolbar button did not turn batch selection on")
	}
	h.rightClick(t, "feature")
	h.chooseMenuItem(t, "Select for batch actions")
	if !h.app.branchSelection["feature"] {
		t.Fatalf("the menu did not check the branch: %v", h.app.branchSelection)
	}
	names := []string{}
	for _, branch := range h.app.selectedLocalBranches() {
		names = append(names, branch.Name)
	}
	if !slices.Equal(names, []string{"feature"}) {
		t.Fatalf("selected = %v", names)
	}
	if err := h.tester.Click("Select multiple branches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.branchSelectionMode || len(h.app.branchSelection) != 0 {
		t.Fatalf("leaving batch mode kept the selection: %v", h.app.branchSelection)
	}
}

func TestLocalBranchMenuOffersForceDeleteAndTheRemoteHalf(t *testing.T) {
	h, _ := branchSelectionApp(t)
	// The fixture's origin has feature/menus; give a local branch that name.
	h.app.snapshot.Branches = append(h.app.snapshot.Branches,
		repository.Branch{Name: "feature/menus", DisplayName: "feature/menus", UpstreamRemote: "origin", UpstreamBranch: "feature/menus"})
	h.app.branchRowsVersion++
	h.refresh()

	h.rightClick(t, "feature/menus")
	h.requireMenuLabels(t, "Delete branch", "Force delete branch", "Delete remote branch",
		"Delete local and remote branch", "Force delete local and remote branch")
}

func TestBranchWithoutARemoteHalfOffersNoRemoteDeletes(t *testing.T) {
	h, _ := branchSelectionApp(t)
	h.rightClick(t, "stale-one")
	h.requireMenuLabels(t, "Delete branch", "Force delete branch")
	for _, label := range []string{"Delete remote branch", "Delete local and remote branch"} {
		if slices.Contains(h.texts(), label) {
			t.Fatalf("a branch with no remote half offers %q: %q", label, h.texts())
		}
	}
}

func TestDeleteLocalAndRemoteAsksOnceAndKeepsTheRemoteWhenTheLocalFails(t *testing.T) {
	h, calls := branchSelectionApp(t)
	branch := repository.Branch{Name: "feature/menus", DisplayName: "feature/menus", UpstreamRemote: "origin", UpstreamBranch: "feature/menus"}
	h.app.snapshot.Branches = append(h.app.snapshot.Branches, branch)
	entry, found := h.app.remoteCounterpart(branch)
	if !found || entry.ref() != "origin/feature/menus" {
		t.Fatalf("remote counterpart = %v, %v", entry.ref(), found)
	}
	h.app.confirmDeleteLocalAndRemote(branch, entry, true)
	if h.app.confirm == nil || h.app.confirm.title != "Force Delete Local and Remote Branch" || !h.app.confirm.destructive {
		t.Fatalf("no destructive confirmation for the pair: %+v", h.app.confirm)
	}
	if calls.has("delete-branch:") || calls.has("delete-remote-branch:") {
		t.Fatalf("something was deleted before the confirmation: %v", calls.calls)
	}
	h.refresh()
	h.acceptConfirmation(t, "Force Delete Local and Remote Branch")
	h.waitForCall(t, calls, "delete-branch:feature/menus:true")
	h.waitForCall(t, calls, "delete-remote-branch:origin:feature/menus")
}

func TestRemoteBranchMenuOffersTheLocalDeletes(t *testing.T) {
	h, _ := branchSelectionApp(t)
	h.app.snapshot.Branches = append(h.app.snapshot.Branches,
		repository.Branch{Name: "feature/menus", DisplayName: "feature/menus", UpstreamRemote: "origin", UpstreamBranch: "feature/menus"})
	h.app.branchRowsVersion++
	h.refresh()
	h.rightClick(t, "origin/feature/menus")
	h.requireMenuLabels(t, "Delete remote branch", "Delete local branch", "Force delete local branch",
		"Delete local and remote branch", "Force delete local and remote branch")
}

func TestBatchModeClickAnywhereOnARowChecksIt(t *testing.T) {
	h, _ := branchSelectionApp(t)
	if err := h.tester.Click("Select multiple branches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	// The branch's text, then well to the right of it, both land on the row.
	r, ok := h.tester.Find("stale-one")
	if !ok {
		t.Fatal("no row for stale-one")
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.refresh()
	if !h.app.branchSelection["stale-one"] {
		t.Fatalf("clicking the row's text did not check it: %v", h.app.branchSelection)
	}
	// Another row in between keeps the next click from being a double click.
	other, _ := h.tester.Find("stale-two")
	h.tester.ClickAt(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
	h.refresh()
	if !h.app.branchSelection["stale-two"] {
		t.Fatalf("clicking a second row did not check it: %v", h.app.branchSelection)
	}
	h.tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.refresh()
	if h.app.branchSelection["stale-one"] {
		t.Fatalf("a second click did not uncheck it: %v", h.app.branchSelection)
	}

	// The checkbox sits at the row's left edge and toggles once, not twice.
	h.tester.ClickAt(ui.Point{X: r.X + 16, Y: r.Y + r.H/2})
	h.refresh()
	if !h.app.branchSelection["stale-one"] {
		t.Fatalf("clicking the checkbox did not check the row: %v", h.app.branchSelection)
	}
}

func TestBatchModeSpacesTheRowsApart(t *testing.T) {
	h, _ := branchSelectionApp(t)
	gap := func() float32 {
		a, aok := h.tester.Find("stale-one")
		b, bok := h.tester.Find("stale-two")
		if !aok || !bok {
			t.Fatal("rows missing")
		}
		return b.Y - (a.Y + a.H)
	}
	plain := gap()
	if err := h.tester.Click("Select multiple branches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if spaced := gap(); spaced <= plain {
		t.Fatalf("batch mode left the rows as close as before: %v then %v", plain, spaced)
	}
}

func TestRightClickChoosesThePullRequestRowItOpensTheMenuOn(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output: `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"},` +
			`{"number":43,"title":"Fix the thing","state":"OPEN","url":"https://example.com/pull/43","author":{"login":"octo"},"headRefName":"fix","baseRefName":"main"}]`,
	}
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request list", func() bool { return h.app.changeRequests.loaded && len(h.app.changeRequests.items) == 2 })
	h.waitFor(t, "the first request to be chosen", func() bool { return h.app.changeRequests.selected == 0 })

	h.rightClick(t, "Fix the thing")
	if got := h.app.changeRequests.selected; got != 1 {
		t.Fatalf("right-clicking the second request left request %d chosen", got)
	}
}

func TestBatchDeleteReportsEachRefusalAndStillDeletesTheRest(t *testing.T) {
	h, calls := branchSelectionApp(t)
	h.app.snapshot.Branches = append(h.app.snapshot.Branches,
		repository.Branch{Name: "refuse-one", DisplayName: "refuse-one"})
	h.app.branchRowsVersion++
	h.app.toggleBranchForBatch("refuse-one")
	h.app.toggleBranchForBatch("stale-one")

	h.app.confirmDeleteSelectedBranches(true)
	h.refresh()
	h.acceptConfirmation(t, "Force Delete Branches")
	h.waitForCall(t, calls, "delete-branch:stale-one:true")
	h.waitFor(t, "the failure to be reported", func() bool { return h.app.actionError != "" })

	for _, want := range []string{"1 of 2", "refuse-one", "checked out in a worktree", "the rest were deleted"} {
		if !strings.Contains(h.app.actionError, want) {
			t.Fatalf("the error does not say %q: %q", want, h.app.actionError)
		}
	}
	if strings.Contains(h.app.actionError, "stale-one:") {
		t.Fatalf("a branch that was deleted is reported as a failure: %q", h.app.actionError)
	}
}

func TestSingleForceDeleteFailureIsReported(t *testing.T) {
	h, calls := branchSelectionApp(t)
	branch := repository.Branch{Name: "refuse-solo", DisplayName: "refuse-solo"}
	h.app.snapshot.Branches = append(h.app.snapshot.Branches, branch)
	h.app.confirmForceDeleteBranch(branch)
	h.refresh()
	h.acceptConfirmation(t, "Force Delete Branch")
	h.waitForCall(t, calls, "delete-branch:refuse-solo:true")
	h.waitFor(t, "the failure to be reported", func() bool { return h.app.actionError != "" })
	if !strings.Contains(h.app.actionError, "checked out in a worktree") {
		t.Fatalf("the refusal's reason is lost: %q", h.app.actionError)
	}
}

func TestBatchDeleteErrorWhenNothingWasDeleted(t *testing.T) {
	err := batchDeleteError("branch", 2, []string{"a: not merged", "b: not merged"})
	if err == nil || strings.Contains(err.Error(), "the rest were deleted") || !strings.Contains(err.Error(), "the 2 branches") {
		t.Fatalf("error = %v", err)
	}
}
