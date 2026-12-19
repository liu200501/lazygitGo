package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// watchingLiveOpener adds filesystem notifications to the mutable repository
// used by the quiet-refresh tests without requiring OS events in every UI test.
type watchingLiveOpener struct {
	*liveOpener
	watches chan runningRepositoryWatch
}

func (o watchingLiveOpener) Open(ctx context.Context, path string) (repository.Session, error) {
	session, err := o.liveOpener.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return watchingLiveSession{
		liveSession: session.(liveSession), watches: o.watches,
	}, nil
}

type watchingLiveSession struct {
	liveSession
	watches chan runningRepositoryWatch
}

type runningRepositoryWatch struct {
	events    chan struct{}
	cancelled <-chan struct{}
}

func (s watchingLiveSession) Watch(ctx context.Context) (<-chan struct{}, error) {
	events := make(chan struct{}, 1)
	select {
	case s.watches <- runningRepositoryWatch{events, ctx.Done()}:
		return events, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func waitRepositoryWatch(t *testing.T, opener watchingLiveOpener) runningRepositoryWatch {
	t.Helper()
	select {
	case watch := <-opener.watches:
		return watch
	case <-time.After(4 * time.Second):
		t.Fatal("repository did not start watching")
		return runningRepositoryWatch{}
	}
}

func waitRepositoryWatchCancelled(t *testing.T, watch runningRepositoryWatch) {
	t.Helper()
	select {
	case <-watch.cancelled:
	case <-time.After(4 * time.Second):
		t.Fatal("repository watcher was not cancelled")
	}
}

func TestRepositoryWatchFollowsTheVisibleFocusedTab(t *testing.T) {
	opener := watchingLiveOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{
			Root: "/work/repo", Branch: "main", Files: []repository.File{changedFile("a.txt")},
		}},
		watches: make(chan runningRepositoryWatch, 4),
	}
	s, _, updated := newLiveShell(t, opener)
	s.setWindowActivity(windowBackground)
	a := openLiveRepo(t, s, updated, "/work/repo")
	repositoryTab := s.activeTab()
	t.Cleanup(a.shutdown)
	s.autoRefreshTick(windowBackground)
	if a.cancelRepositoryWatch != nil || a.refreshBusy || a.codeSearchIndexActiveNow() {
		t.Fatal("opening the repository without focus started foreground work")
	}
	s.setWindowActivity(windowForeground)
	firstWatch := waitRepositoryWatch(t, opener)
	for a.refreshBusy || a.refreshPending {
		updated.waitForUpdate(t)
	}

	opener.set(repository.Snapshot{
		Root: "/work/repo", Branch: "main",
		Files: []repository.File{changedFile("a.txt"), changedFile("external.txt")},
	})
	firstWatch.events <- struct{}{}
	for a.snapshot.ChangeCount() != 2 {
		updated.waitForUpdate(t)
	}
	for a.refreshBusy || a.refreshPending {
		updated.waitForUpdate(t)
	}

	home := s.newTab("")
	s.tabs = append(s.tabs, home)
	s.activateTab(home)
	waitRepositoryWatchCancelled(t, firstWatch)
	opener.set(repository.Snapshot{
		Root: "/work/repo", Branch: "main", Files: []repository.File{changedFile("hidden.txt")},
	})
	if len(a.snapshot.Files) != 2 {
		t.Fatalf("a background page read its repository: %+v", a.snapshot.Files)
	}

	s.activateTab(repositoryTab)
	resumedWatch := waitRepositoryWatch(t, opener)
	for len(a.snapshot.Files) != 1 || a.snapshot.Files[0].Path != "hidden.txt" {
		updated.waitForUpdate(t)
	}
	for a.refreshBusy || a.refreshPending {
		updated.waitForUpdate(t)
	}

	s.autoRefreshTick(windowBackground) // the native blur notification was missed
	waitRepositoryWatchCancelled(t, resumedWatch)
	a.refreshBusy = true
	s.setWindowActivity(windowForeground)
	if !a.refreshPending {
		t.Fatal("resuming a paused watcher did not queue a read behind an in-flight snapshot")
	}
	a.refreshBusy, a.refreshPending = false, false
	focusedWatch := waitRepositoryWatch(t, opener)
	s.setWindowActivity(windowHidden)
	waitRepositoryWatchCancelled(t, focusedWatch)
}

func TestOpeningBackgroundRepositoryDefersItsWatch(t *testing.T) {
	opener := watchingLiveOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{Root: "/work/repo", Branch: "main"}},
		watches:    make(chan runningRepositoryWatch, 2),
	}
	s, _, updated := newLiveShell(t, opener)
	t.Cleanup(s.shutdown)
	first := openLiveRepo(t, s, updated, "/work/repo")
	firstWatch := waitRepositoryWatch(t, opener)
	background := s.newTab("/work/background")
	s.tabs = append(s.tabs, background)
	background.app.beginOpen()
	for background.app.state == stateLoading {
		updated.waitForUpdate(t)
	}
	if background.app.state != stateReady || background.app.cancelRepositoryWatch != nil {
		t.Fatal("a background repository should open with its watcher paused")
	}
	if s.activeApp() != first {
		t.Fatal("opening the background repository switched the active tab")
	}
	s.activateTab(background)
	waitRepositoryWatchCancelled(t, firstWatch)
	backgroundWatch := waitRepositoryWatch(t, opener)
	s.closeTabConfirmed(background)
	waitRepositoryWatchCancelled(t, backgroundWatch)
	waitRepositoryWatch(t, opener)
}

func TestLinkedWorktreeCodeAndCommitChangesRefreshTheVisiblePage(t *testing.T) {
	parent := t.TempDir()
	main := filepath.Join(parent, "main")
	if err := os.Mkdir(main, 0o700); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, main, "init", "--initial-branch=main")
	runGitIn(t, main, "config", "user.name", "Worktree Watch Test")
	runGitIn(t, main, "config", "user.email", "worktree-watch@example.com")
	code := "package example\n\nconst Value = 1\n"
	if err := os.WriteFile(filepath.Join(main, "code.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, main, "add", "code.go")
	runGitIn(t, main, "commit", "-m", "initial")
	linked := filepath.Join(parent, "feature")
	runGitIn(t, main, "worktree", "add", "-b", "feature", linked)

	s, _, updated := newLiveShell(t, repository.Opener{})
	a := openLiveRepo(t, s, updated, linked)
	t.Cleanup(s.shutdown)
	for a.repositoryDetailsLoading {
		updated.waitForUpdate(t)
	}
	if !a.openedLinkedWorktree() {
		t.Fatalf("opened %s without recognizing its linked-worktree identity: %+v", linked, a.snapshot.Worktrees)
	}

	if err := os.WriteFile(filepath.Join(linked, "code.go"), []byte(code+"const ExternalEdit = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for len(a.snapshot.Files) != 1 || a.snapshot.Files[0].Path != "code.go" {
		updated.waitForUpdate(t)
	}
	oldHead := a.snapshot.HeadHash
	runGitIn(t, linked, "add", "code.go")
	runGitIn(t, linked, "commit", "-m", "external worktree update")
	for a.snapshot.HeadHash == oldHead || len(a.snapshot.Files) != 0 {
		updated.waitForUpdate(t)
	}
}

// A filesystem notification only schedules a Git read; it must not repaint
// before that read has found something visible to change.
func TestRepositoryEventDoesNotRepaintBeforeRefresh(t *testing.T) {
	opener := watchingLiveOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{Root: "/work/repo", Branch: "main"}},
		watches:    make(chan runningRepositoryWatch, 1),
	}
	s, _, updated := newLiveShell(t, opener)
	a := openLiveRepo(t, s, updated, "/work/repo")
	t.Cleanup(a.shutdown)
	watch := waitRepositoryWatch(t, opener)

	notified := false
	a.externalRefresh = func() { notified = true }
	repaint := true
	a.updateChanged = func(fn func() bool) {
		a.update(func() { repaint = fn() })
	}
	watch.events <- struct{}{}
	drainRefresh(t, updated, 1)
	if !notified {
		t.Fatal("the filesystem event did not schedule a refresh")
	}
	if repaint {
		t.Fatal("the filesystem event repainted before its refresh completed")
	}
}

type blockingWatchOpener struct {
	*liveOpener
	started   chan struct{}
	cancelled chan struct{}
}

func (o blockingWatchOpener) Open(ctx context.Context, path string) (repository.Session, error) {
	session, err := o.liveOpener.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return blockingWatchSession{
		liveSession: session.(liveSession), started: o.started, cancelled: o.cancelled,
	}, nil
}

type blockingWatchSession struct {
	liveSession
	started   chan struct{}
	cancelled chan struct{}
}

func (s blockingWatchSession) Watch(ctx context.Context) (<-chan struct{}, error) {
	close(s.started)
	<-ctx.Done()
	close(s.cancelled)
	return nil, ctx.Err()
}

func TestShutdownCancelsRepositoryWatch(t *testing.T) {
	opener := watchingLiveOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{Root: "/work/repo", Branch: "main"}},
		watches:    make(chan runningRepositoryWatch, 1),
	}
	s, _, updated := newLiveShell(t, opener)
	a := openLiveRepo(t, s, updated, "/work/repo")
	watch := waitRepositoryWatch(t, opener)
	a.shutdown()
	waitRepositoryWatchCancelled(t, watch)
}

// Installing watchers is background work too: closing a page while the
// initial directory tree is being prepared cancels it instead of trapping the
// UI update that installed the repository.
func TestShutdownCancelsRepositoryWatchDuringSetup(t *testing.T) {
	opener := blockingWatchOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{Root: "/work/repo", Branch: "main"}},
		started:    make(chan struct{}),
		cancelled:  make(chan struct{}),
	}
	s, _, updated := newLiveShell(t, opener)
	a := openLiveRepo(t, s, updated, "/work/repo")
	select {
	case <-opener.started:
	case <-time.After(4 * time.Second):
		t.Fatal("repository watch setup did not start")
	}
	a.shutdown()
	select {
	case <-opener.cancelled:
	case <-time.After(4 * time.Second):
		t.Fatal("shutdown did not interrupt repository watch setup")
	}
}

type failingWatchOpener struct {
	*liveOpener
	attempts chan struct{}
}

func (o failingWatchOpener) Open(ctx context.Context, path string) (repository.Session, error) {
	session, err := o.liveOpener.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return failingWatchSession{liveSession: session.(liveSession), attempts: o.attempts}, nil
}

type failingWatchSession struct {
	liveSession
	attempts chan struct{}
}

func (s failingWatchSession) Watch(context.Context) (<-chan struct{}, error) {
	s.attempts <- struct{}{}
	return nil, errors.New("too many open files")
}

// Setting up a watch can walk a whole tree, so one that failed is not tried
// again every time the window is focused.
func TestFailedRepositoryWatchIsNotRetriedOnFocus(t *testing.T) {
	opener := failingWatchOpener{
		liveOpener: &liveOpener{snapshot: repository.Snapshot{Root: "/work/repo", Branch: "main"}},
		attempts:   make(chan struct{}, 8),
	}
	s, _, updated := newLiveShell(t, opener)
	a := openLiveRepo(t, s, updated, "/work/repo")
	t.Cleanup(s.shutdown)
	for a.repositoryWatchRetryAt.IsZero() {
		updated.waitForUpdate(t)
	}
	<-opener.attempts
	warnings := func() (n int) {
		for _, toast := range a.pendingToasts {
			if toast.title == "Live updates are off" {
				n++
			}
		}
		return n
	}
	if warnings() != 1 {
		t.Fatalf("a failed watch was announced %d times: %+v", warnings(), a.pendingToasts)
	}

	for range 3 {
		s.setWindowActivity(windowBackground)
		s.setWindowActivity(windowForeground)
		if a.cancelRepositoryWatch != nil {
			t.Fatal("focus retried a watch that had just failed")
		}
	}

	a.repositoryWatchRetryAt = time.Now().Add(-time.Second)
	s.setWindowActivity(windowBackground)
	s.setWindowActivity(windowForeground)
	select {
	case <-opener.attempts:
	case <-time.After(4 * time.Second):
		t.Fatal("the watch was not tried again after the delay")
	}
	for a.repositoryWatchRetryAt.Before(time.Now()) {
		updated.waitForUpdate(t)
	}
	if warnings() != 1 {
		t.Fatalf("a failed retry was announced again: %+v", a.pendingToasts)
	}
}
