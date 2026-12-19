package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type pagedSession struct {
	fakeSession
	mu      sync.Mutex
	history []repository.Commit
	filters []repository.CommitFilter
}

func (s *pagedSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filters = append(s.filters, filter)
	from := min(filter.Skip, len(s.history))
	return slices.Clone(s.history[from:min(from+filter.Limit, len(s.history))]), nil
}

// A further page of a narrowed list is read after the commits held, and all of
// it again only when the history has moved under them.
func TestFurtherCommitPagesReadOnlyWhatIsNew(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	session := &pagedSession{fakeSession: h.app.session.(fakeSession)}
	for i := range 400 {
		session.history = append(session.history, repository.Commit{Hash: fmt.Sprintf("%040d", i), Subject: "s"})
	}
	h.app.session = session
	query := h.app.commitQueryFor(sectionHistory)
	query.applied = repository.CommitFilter{Branch: "main"}
	query.limit = 100
	h.app.runCommitFilterMode(sectionHistory, "", false)
	h.app.workspaceTab = sectionHistory
	h.waitFor(t, "first page", func() bool { return !query.loading && len(query.matches) == 100 })
	more := func(want int) repository.CommitFilter {
		t.Helper()
		h.app.requestMoreFilteredCommits(sectionHistory)
		h.waitFor(t, "a page", func() bool { return !query.loading && len(query.matches) == want })
		session.mu.Lock()
		defer session.mu.Unlock()
		return session.filters[len(session.filters)-1]
	}
	if filter := more(200); filter.Skip != 99 || filter.Limit != 101 {
		t.Fatalf("page read with skip %d limit %d", filter.Skip, filter.Limit)
	}
	for i, commit := range query.matches {
		if commit.Hash != session.history[i].Hash {
			t.Fatalf("row %d holds %s", i, commit.Hash)
		}
	}
	// A commit made meanwhile shifts every row by one.
	session.mu.Lock()
	session.history = append([]repository.Commit{{Hash: "new", Subject: "s"}}, session.history...)
	session.mu.Unlock()
	if filter := more(400); filter.Skip != 0 || filter.Limit != 400 {
		t.Fatalf("moved history read with skip %d limit %d", filter.Skip, filter.Limit)
	}
	if query.matches[0].Hash != "new" {
		t.Fatalf("first row = %s", query.matches[0].Hash)
	}
}
