package app

import (
	"context"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// squashSession says which branches were squash merged into main.
type squashSession struct {
	fakeSession
	squashed []string
}

func (s squashSession) BranchHealth(context.Context) (repository.BranchHealth, error) {
	health := repository.BranchHealth{Default: "main"}
	for _, branch := range s.snapshot.Branches {
		health.Branches = append(health.Branches, repository.BranchHealthEntry{Name: branch.Name})
	}
	return health, nil
}

func (s squashSession) BranchTips(context.Context) (map[string]repository.BranchTip, error) {
	tips := map[string]repository.BranchTip{}
	for _, branch := range s.snapshot.Branches {
		tips[branch.Name] = repository.BranchTip{Hash: "tip-" + branch.Name}
	}
	return tips, nil
}

func (s squashSession) BranchSquashMerged(_ context.Context, _, branch string) (string, bool, error) {
	s.calls.record("squash:" + branch)
	return "main", slices.Contains(s.squashed, branch), nil
}

func TestSquashMergedBranchesAreMarkedAndDeleted(t *testing.T) {
	h := menuTestApp(t)
	calls := &callRecorder{}
	snapshot := repository.Snapshot{Branch: "main", Branches: []repository.Branch{
		{Name: "main", Head: true}, {Name: "unmerged-done"}, {Name: "unmerged-open"}}}
	h.app.session = squashSession{fakeSession{snapshot: snapshot, calls: calls}, []string{"unmerged-done"}}
	h.app.snapshot = snapshot
	h.app.snapshotSeq++
	h.app.state = stateReady
	h.openSection(t, sectionBranches)
	h.waitFor(t, "the scan", func() bool {
		return h.app.squashMergedInto("unmerged-done") == "main" && !h.app.branchTools.squashLoading
	})
	h.settle(t)
	if !h.tester.HasText("Squash merged") || h.app.squashMergedInto("unmerged-open") != "" {
		t.Fatalf("marks: %q", h.texts())
	}
	hostedShot(t, "squash-merged", h.tester)
	if slices.Contains(calls.all(), "squash:main") {
		t.Error("the default branch was compared with itself")
	}

	// Unmoved tips are not compared again.
	asked := len(calls.all())
	h.app.snapshotSeq++
	h.app.loadSquashMerged()
	h.waitFor(t, "the second scan", func() bool { return !h.app.branchTools.squashLoading })
	if again := calls.all()[asked:]; slices.Contains(again, "squash:unmerged-open") {
		t.Errorf("compared again: %q", again)
	}

	h.app.branchListFilterApplied.Status = branchStatusSquashed
	h.app.branchRowsVersion++
	if lists := h.app.branchLists(); len(lists.locals) != 1 || h.app.snapshot.Branches[lists.locals[0]].Name != "unmerged-done" {
		t.Errorf("the filter keeps %v", lists.locals)
	}

	h.app.confirmDeleteSquashMerged()
	if h.app.confirm == nil {
		t.Fatal("deleting did not ask")
	}
	h.app.confirm.run()
	h.waitFor(t, "the deletion", func() bool { return slices.Contains(calls.all(), "delete-branch:unmerged-done:true") })
	h.waitFor(t, "the end", func() bool { return !h.app.actionBusy })
	for _, call := range calls.all() {
		if call == "delete-branch:unmerged-open:true" || call == "delete-branch:unmerged-open:false" {
			t.Errorf("deleted another branch: %s", call)
		}
	}
}

func TestDeleteMergedBranchKeepsUnmergedWork(t *testing.T) {
	calls := &callRecorder{}
	session := squashSession{fakeSession{calls: calls}, []string{"unmerged-done"}}
	if err := deleteMergedBranch(context.Background(), session, "unmerged-done"); err != nil {
		t.Error(err)
	}
	if err := deleteMergedBranch(context.Background(), session, "unmerged-open"); !isUnmergedBranchError(err) {
		t.Errorf("a branch with work of its own: %v", err)
	}
	if slices.Contains(calls.all(), "delete-branch:unmerged-open:true") {
		t.Error("it was forced")
	}
}
