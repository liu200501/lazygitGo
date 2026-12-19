package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func homeWorktreeSnapshot() repository.Snapshot {
	return repository.Snapshot{
		Root:   "/work/project",
		Branch: "main",
		Worktrees: []repository.Worktree{
			{Name: "project", Path: "/work/project", Branch: "main", Current: true, Main: true},
			{Name: "feature", Path: "/work/feature", Branch: "feature"},
			{Name: "missing", Path: "/work/missing", Branch: "missing", Missing: true},
		},
	}
}

type homeWorktreeListFixture struct {
	fakeSession
	started chan context.Context
	release chan struct{}
}

func (s *homeWorktreeListFixture) Snapshot(context.Context) (repository.Snapshot, error) {
	return repository.Snapshot{}, errors.New("picker requested a full snapshot")
}

func (s *homeWorktreeListFixture) ListWorktrees(ctx context.Context) ([]repository.Worktree, error) {
	s.started <- ctx
	select {
	case <-s.release:
		return []repository.Worktree{{Name: "linked", Path: "/srv/linked", StatusDeferred: true}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestHomeWorktreePickerUsesCancellableListingAndPreservesSSHProfile(t *testing.T) {
	session := &homeWorktreeListFixture{started: make(chan context.Context, 2), release: make(chan struct{})}
	a := newApp(fixtureOpener{session: session})
	updated := newUpdates()
	a.update = updated.update
	const source = "ssh://production/srv/main"
	a.openHomeWorktrees(source)
	var ctx context.Context
	select {
	case ctx = <-session.started:
	case <-time.After(5 * time.Second):
		t.Fatal("picker did not request the worktree list")
	}
	a.closeHomeWorktrees()
	if ctx.Err() == nil {
		t.Fatal("closing the picker did not cancel the worktree listing")
	}
	updated.waitForUpdate(t)
	a.openHomeWorktrees(source)
	close(session.release)
	updated.waitForUpdate(t)
	if err := a.homeWorktrees.err; err != "" {
		t.Fatal(err)
	}
	rows := a.homeWorktrees.worktrees
	if len(rows) != 1 || a.homeWorktreePath(rows[0]) != "ssh://production/srv/linked" {
		t.Fatalf("picker lost the linked worktree or its SSH profile: %+v", rows)
	}
}

func TestHomeWorktreePickerPreservesRemoteWorkspaceIdentity(t *testing.T) {
	snapshot := homeWorktreeSnapshot()
	snapshot.Root = "/srv/project"
	for i := range snapshot.Worktrees {
		snapshot.Worktrees[i].Path = []string{"/srv/project", "/srv/feature", "/srv/missing"}[i]
	}
	opener := remoteHomeWorktreeOpener{snapshot: snapshot}
	a := newApp(opener)
	updated := newUpdates()
	a.update = updated.update
	a.openHomeWorktrees("ssh://prod/srv/project")
	updated.waitForUpdate(t)

	var opened string
	a.claimOpen = func(path string) bool {
		opened = path
		return true
	}
	a.openHomeWorktree(a.homeWorktrees.worktrees[1])
	if opened != "ssh://prod/srv/feature" {
		t.Fatalf("remote worktree opened %q, want its SSH profile and remote path", opened)
	}
}

func TestHomeWorktreePickerRejectsAReadFinishedAfterClose(t *testing.T) {
	release := make(chan struct{})
	a := newApp(fakeOpener{release: release, result: openResult{snapshot: homeWorktreeSnapshot()}})
	updated := newUpdates()
	a.update = updated.update
	a.openHomeWorktrees("/work/project")
	a.closeHomeWorktrees()
	close(release)
	updated.waitForUpdate(t)

	if a.homeWorktrees.open || len(a.homeWorktrees.worktrees) != 0 {
		t.Fatalf("a closed chooser accepted its stale read: %+v", a.homeWorktrees)
	}
}

type remoteHomeWorktreeOpener struct {
	snapshot repository.Snapshot
}

func (remoteHomeWorktreeOpener) Init(context.Context, string) error { return nil }

func (o remoteHomeWorktreeOpener) Open(context.Context, string) (repository.Session, error) {
	return remoteHomeWorktreeSession{
		fakeSession: fakeSession{snapshot: o.snapshot},
		location:    workspace.Location{Kind: workspace.SSH, ProfileID: "prod", Root: "/srv/project"},
	}, nil
}

type remoteHomeWorktreeSession struct {
	fakeSession
	location workspace.Location
}

func (s remoteHomeWorktreeSession) Workspace() workspace.Location { return s.location }
