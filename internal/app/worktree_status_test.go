package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type worktreeStatusRequest struct {
	ctx   context.Context
	rows  []repository.Worktree
	reply chan []repository.Worktree
}

type worktreeStatusFixture struct {
	fakeSession
	requests chan worktreeStatusRequest
}

func (s *worktreeStatusFixture) LoadWorktreeStatuses(ctx context.Context, rows []repository.Worktree) ([]repository.Worktree, error) {
	request := worktreeStatusRequest{ctx: ctx, rows: slices.Clone(rows), reply: make(chan []repository.Worktree, 1)}
	s.requests <- request
	return <-request.reply, nil // A late result must also be safe after cancellation.
}

func (s *worktreeStatusFixture) WorktreeStateCommit(_ context.Context, path string) (string, error) {
	s.calls.record("worktree-state:" + path)
	return "acbd1234", nil
}

func (s *worktreeStatusFixture) next(t *testing.T) worktreeStatusRequest {
	t.Helper()
	select {
	case request := <-s.requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for worktree status")
		return worktreeStatusRequest{}
	}
}

func TestWorktreeStatusRejectsLateResultAfterChangingTarget(t *testing.T) {
	a := newApp(fakeOpener{})
	updates := newUpdates()
	a.update = updates.update
	session := &worktreeStatusFixture{requests: make(chan worktreeStatusRequest, 2)}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{{Path: "/one", StatusDeferred: true}, {Path: "/two", StatusDeferred: true}}
	a.requestWorktreeStatuses("/one", false)
	old := session.next(t)
	a.requestWorktreeStatuses("/two", false)
	next := session.next(t)
	if old.ctx.Err() == nil || len(next.rows) != 1 || next.rows[0].Path != "/two" {
		t.Fatal("switching targets did not cancel and scope the new read")
	}
	next.rows[0].StatusDeferred = false
	next.rows[0].Ahead = 4
	next.reply <- next.rows
	updates.waitForUpdate(t)
	old.rows[0].StatusDeferred = false
	old.reply <- old.rows
	updates.waitForUpdate(t)
	if rows := a.displayedWorktrees(); !rows[0].StatusDeferred || rows[1].Ahead != 4 || rows[1].StatusDeferred {
		t.Fatalf("stale results reached the selected worktree: %+v", rows)
	}
}

func TestWorktreeStatusFollowsCheckoutAcrossReorderedRows(t *testing.T) {
	a := newApp(fakeOpener{})
	updates := newUpdates()
	a.update = updates.update
	session := &worktreeStatusFixture{requests: make(chan worktreeStatusRequest, 2)}
	a.session = session
	row := func(path string) repository.Worktree {
		return repository.Worktree{Path: path, Head: "abcd", Branch: "feature", StatusDeferred: true}
	}
	a.snapshot.Worktrees = []repository.Worktree{row("/keep"), row("/commit"), row("/branch"), row("/gone"), row("/eager")}
	a.requestWorktreeStatuses("", false)
	first := session.next(t)
	for i := range first.rows {
		first.rows[i].StatusDeferred, first.rows[i].Modified = false, i+1
	}
	first.reply <- first.rows
	updates.waitForUpdate(t)

	next := []repository.Worktree{row("/eager"), row("/gone"), row("/branch"), row("/commit"), row("/keep"), row("/new")}
	next[0].StatusDeferred, next[0].Untracked = false, 7
	next[1].Missing, next[1].StatusDeferred = true, false
	next[2].Branch = "other"
	next[3].Head = "ef01"
	next[4].Locked = true
	a.snapshot.Worktrees = next
	a.requestWorktreeStatuses("", false)
	load := session.next(t)
	if rows := a.displayedWorktrees(); rows[0] != next[0] || rows[1] != next[1] ||
		rows[4].Modified != 1 || !rows[4].Locked || rows[4].StatusDeferred {
		t.Fatalf("worktree statuses obscured fresh metadata or followed the old row order: %+v", rows)
	}
	if !slices.Equal(load.rows, []repository.Worktree{next[2], next[3], next[5]}) {
		t.Fatalf("expected fresh reads for the changed branch, HEAD and new path, got %+v", load.rows)
	}
	for i := range load.rows {
		load.rows[i].StatusDeferred, load.rows[i].Ahead = false, 1
	}
	load.reply <- load.rows
	updates.waitForUpdate(t)
	if rows := a.displayedWorktrees(); rows[2].Ahead != 1 || rows[3].Ahead != 1 ||
		rows[5].Ahead != 1 || rows[4].Modified != 1 || !next[4].StatusDeferred {
		t.Fatalf("partial read replaced an unrelated row or modified the shared snapshot: %+v", rows)
	}
}
