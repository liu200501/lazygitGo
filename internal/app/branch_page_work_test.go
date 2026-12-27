package app

import (
	"context"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// heldBranchSession answers the first read of a branch only as it is ended.
type heldBranchSession struct {
	fakeSession
	reads chan context.Context
	hold  chan bool
}

func (s heldBranchSession) BranchCommits(ctx context.Context, branch string, limit int) ([]repository.Commit, error) {
	s.reads <- ctx
	if <-s.hold {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.fakeSession.BranchCommits(ctx, branch, limit)
}

// What the Branches page reads ends as it is left, and is read when it is shown
// again.
func TestLeavingBranchesEndsItsReads(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	session := heldBranchSession{a.session.(fakeSession), make(chan context.Context, 4), make(chan bool, 4)}
	session.snapshot.Commits = []repository.Commit{{Hash: "aaaa1111", ShortHash: "aaaa111", Subject: "branch work"}}
	a.session = session
	a.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
	a.selectedBranch = 0
	next := func() context.Context {
		t.Helper()
		select {
		case ctx := <-session.reads:
			return ctx
		case <-time.After(5 * time.Second):
			t.Fatal("the branch was not read")
			return nil
		}
	}
	h.refresh()
	if len(session.reads) != 0 {
		t.Fatal("the branch was read before its page was shown")
	}
	session.hold <- true
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	first := next()
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	if first.Err() == nil || a.branchCommitsLoading || a.branchCommitsError != "" {
		t.Fatal("the branch is still read after its page was left")
	}
	session.hold <- false
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	next()
	h.waitFor(t, "the commit's diff", func() bool {
		return len(a.branchCommits) == 1 && a.branchCommitDiffState != nil && h.tester.HasText("branch work")
	})
	if a.branchCommitsError != "" {
		t.Fatal(a.branchCommitsError)
	}
	// What was read is not read again.
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	if len(session.reads) != 0 || len(a.branchCommits) != 1 {
		t.Fatal("the branch was read again")
	}
}
