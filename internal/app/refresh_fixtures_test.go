package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"sync"
	"testing"
	"time"
)

// liveOpener hands out sessions that read the snapshot it holds now, so a
// test can change the repository, as another app would, between reads.
type liveOpener struct {
	mu       sync.Mutex
	snapshot repository.Snapshot
}

func (o *liveOpener) Init(context.Context, string) error { return nil }

func (o *liveOpener) Open(_ context.Context, path string) (repository.Session, error) {
	snapshot := o.current()
	snapshot.Root = path
	return liveSession{opener: o, fakeSession: fakeSession{snapshot: snapshot}}, nil
}

func (o *liveOpener) current() repository.Snapshot {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.snapshot
}

func (o *liveOpener) set(snapshot repository.Snapshot) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.snapshot = snapshot
}

// liveSession is a fake whose Snapshot reads the opener, so the same session
// sees a change another app made.
type liveSession struct {
	fakeSession
	opener *liveOpener
}

func (s liveSession) Snapshot(context.Context) (repository.Snapshot, error) {
	return s.opener.current(), nil
}

// openLiveRepo opens path without drawing a frame, so a test starts from a
// settled app with no diff read on its way.
func openLiveRepo(t *testing.T, s *shell, updated *updates, path string) *app {
	t.Helper()
	a := s.activeApp()
	a.path = path
	a.beginOpen()
	for a.state != stateReady {
		if a.state == stateError || a.state == stateEmpty {
			t.Fatalf("the repository did not open: %v %q", a.state, a.errMessage)
		}
		updated.waitForUpdate(t)
	}
	return a
}

// changedFile is a working-tree change the quiet refresh can put on the list.
func changedFile(path string) repository.File {
	return repository.File{Path: path, Status: "M", Tracked: true, Unstaged: true}
}

// drainRefresh runs the reads the window queued, as the UI loop would.
func drainRefresh(t *testing.T, updated *updates, reads int) {
	t.Helper()
	updated.waitForPending(t, reads)
}

// drainUntil runs updates until what the test waits for is there. Other reads
// may finish in between, so counting updates would not tell.
func drainUntil(t *testing.T, updated *updates, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for updated.flushPending(); !done(); updated.flushPending() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}
