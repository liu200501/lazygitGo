package app

import (
	"context"
	"sync"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// orderedCommitSession is a paged history that can read in topological order.
type orderedCommitSession struct {
	pagedCommitSession
	orderMu     sync.Mutex
	topological bool
	sets        int
}

func (s *orderedCommitSession) SetTopologicalHistory(topological bool) {
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	s.topological = topological
	s.sets++
}

func (s *orderedCommitSession) state() (bool, int) {
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	return s.topological, s.sets
}

// The lists read Git's default order, which is quick on a huge history. The
// Graph needs parents after their children, so opening it switches the session
// and re-reads the pages already held, once.
func TestOpeningGraphReadsHistoryTopologicallyOnce(t *testing.T) {
	page := repository.SnapshotCommitLimit
	session := &orderedCommitSession{pagedCommitSession: pagedCommitSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "main"}}, total: 3 * page,
	}}
	a := newApp(fakeOpener{})
	a.session = session
	a.snapshot.Commits, _ = requireHistorySession(session).RecentCommits(context.Background(), page, 0)
	updated := newUpdates()
	a.update = updated.update
	a.updateChanged = func(fn func() bool) { updated.update(func() { fn() }) }
	a.workspaceTab = sectionHistory

	if topological, sets := session.state(); topological || sets != 0 {
		t.Fatalf("a list read changed the order before the Graph was opened: topological=%v sets=%d", topological, sets)
	}
	a.setWorkspaceTab(sectionGraph)
	updated.waitForUpdate(t)
	if topological, sets := session.state(); !topological || sets != 1 {
		t.Fatalf("opening the Graph left topological=%v after %d changes, want true after 1", topological, sets)
	}
	// Going back and forth does not read again.
	a.setWorkspaceTab(sectionHistory)
	a.setWorkspaceTab(sectionGraph)
	if _, sets := session.state(); sets != 1 {
		t.Fatalf("returning to the Graph changed the order again: %d changes", sets)
	}
}
