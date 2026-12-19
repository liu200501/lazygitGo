package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestWorktreeStatusLoadsOnlyForItsViewAndUpdatesFilters(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	session := &worktreeStatusFixture{fakeSession: a.session.(fakeSession), requests: make(chan worktreeStatusRequest, 4)}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{
		{Name: "feature", Path: "/feature", Head: "abcd", StatusDeferred: true},
	}
	a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	before := refsSignature(a.snapshot)
	a.refreshVisibleWorktreeStatuses()
	h.refresh()
	if a.worktreeStatuses != nil {
		t.Fatal("Changes requested linked worktree status")
	}

	a.setWorkspaceTab(sectionWorktrees)
	h.refresh()
	request := session.next(t)
	if !h.tester.HasText("Loading…") || h.tester.HasText("No uncommitted changes") {
		t.Fatalf("pending worktree status was ambiguous: %v", h.texts())
	}
	a.compareSelectedWorktree()
	if a.workspaceTab != sectionWorktrees {
		t.Fatal("Compare treated the pending worktree as clean")
	}
	firstRead := a.worktreeStatuses
	a.refreshVisibleWorktreeStatuses()
	h.refresh()
	if a.worktreeStatuses != firstRead {
		t.Fatal("a pending read was restarted")
	}
	a.worktreeFilterState.applied.Choices = map[string]map[string]bool{"state": {"Has changes": true}}
	request.rows[0].StatusDeferred = false
	request.rows[0].Modified = 2
	request.reply <- request.rows
	h.waitFor(t, "changed worktree", func() bool { return h.tester.HasText("2 changes") })
	if !slices.Equal(a.visibleWorktrees(), []int{0}) || a.selectedWorktree != 0 {
		t.Fatal("filter lost the newly discovered dirty worktree")
	}
	if refsSignature(a.snapshot) != before || !a.snapshot.Worktrees[0].StatusDeferred {
		t.Fatal("a view read changed the shared snapshot")
	}

	a.refreshVisibleWorktreeStatuses()
	refresh := session.next(t)
	refresh.reply <- refresh.rows // The status was unavailable on this read.
	h.waitFor(t, "unavailable status", func() bool { return h.tester.HasText("Status unavailable") })
	h.refresh()
	if a.worktreeStatuses.cancel != nil || h.tester.HasText("No uncommitted changes") {
		t.Fatal("the unreadable worktree was retried or presented as clean")
	}
	a.refreshVisibleWorktreeStatuses()
	late := session.next(t)
	a.setWorkspaceTab(sectionChanges)
	if late.ctx.Err() == nil {
		t.Fatal("leaving Worktrees did not cancel its read")
	}
	late.rows[0].StatusDeferred = false
	late.reply <- late.rows
	h.updates.waitForUpdate(t)
	if a.worktreeStatuses != nil || !a.displayedWorktrees()[0].StatusDeferred {
		t.Fatal("a closed view accepted a late status read")
	}
}

func TestWorktreeStatusSurvivesQuietSnapshotReplacement(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	a := h.app
	session := &worktreeStatusFixture{fakeSession: a.session.(fakeSession), requests: make(chan worktreeStatusRequest, 4)}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{
		{Path: a.snapshot.Root, Current: true},
		{Name: "feature", Path: "/feature", Head: "abcd", StatusDeferred: true},
	}
	a.worktreeFilterState.applied.Choices = map[string]map[string]bool{"state": {"Ahead": true}}
	a.setWorkspaceTab(sectionWorktrees)
	h.refresh()
	status := a.snapshot.Worktrees[1]
	status.StatusDeferred, status.Modified = false, 2
	status.LastCommitAt, status.LastSubject = 123456, "feature tip"
	reply := func(request worktreeStatusRequest, ahead int) {
		for i := range request.rows {
			if request.rows[i].Path == status.Path {
				request.rows[i] = status
				request.rows[i].Ahead = ahead
			}
		}
		request.reply <- request.rows
	}
	reply(session.next(t), 1)
	h.waitFor(t, "linked worktree files", func() bool { return len(a.worktreeChanges.fileRows) == 2 })
	a.selectWorktreeFileRow(1)
	h.refresh()
	h.waitFor(t, "second file diff", func() bool {
		return a.worktreeChanges.diffPath == "two.txt" && a.worktreeChanges.diffState != nil
	})
	diff := a.worktreeChanges.diffState
	checkSelection := func() {
		t.Helper()
		if !slices.Equal(a.visibleWorktrees(), []int{1}) || a.selectedWorktree != 1 ||
			a.worktreeChanges.selected != 1 || a.worktreeChanges.diffState != diff {
			t.Fatalf("refresh lost the filtered row or selected diff: visible=%v worktree=%d file=%d",
				a.visibleWorktrees(), a.selectedWorktree, a.worktreeChanges.selected)
		}
	}
	replace := func(edited string) {
		t.Helper()
		next := a.snapshot
		next.Worktrees = slices.Clone(next.Worktrees)
		next.Worktrees[0].Modified++
		next.Files = append(slices.Clone(next.Files), changedFile(edited))
		a.applyQuietSnapshot(next, signSnapshot(a.snapshot), signSnapshot(next))
		h.refresh()
		checkSelection()
	}
	replace("first-edit.txt")
	if a.worktreeStatuses.cancel != nil {
		t.Fatal("an edit in the current checkout started another linked status read")
	}
	a.refreshVisibleWorktreeStatuses()
	background := session.next(t)
	replace("second-edit.txt")
	if background.ctx.Err() != nil {
		t.Fatal("snapshot replacement cancelled a compatible background read")
	}
	reply(background, 3)
	h.waitFor(t, "updated divergence", func() bool { return a.displayedWorktrees()[1].Ahead == 3 })
	checkSelection()

	a.refreshVisibleWorktreeStatuses()
	stale := session.next(t)
	session.snapshot = a.snapshot
	session.snapshot.Worktrees = slices.Clone(a.snapshot.Worktrees)
	a.beginRefresh()
	h.waitFor(t, "manual refresh", func() bool { return !a.actionBusy })
	fresh := session.next(t)
	if stale.ctx.Err() == nil {
		t.Fatal("manual refresh kept a status read started before it")
	}
	checkSelection()
	reply(stale, 99)
	reply(fresh, 4)
	h.waitFor(t, "fresh status after the action", func() bool { return a.displayedWorktrees()[1].Ahead == 4 })
	checkSelection()
	builds := 0
	for _, call := range calls.all() {
		if call == "worktree-state:/feature" {
			builds++
		}
	}
	if builds != 1 {
		t.Fatalf("built the linked worktree state %d times, want 1", builds)
	}
}
