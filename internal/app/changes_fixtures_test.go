package app

import (
	"context"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"sync"
)

// sectionedFiles are the fixture of the Changes tests: a file that is both
// staged and changed, a staged file, a changed file, and an untracked file.
func sectionedFiles() []repository.File {
	return []repository.File{
		{Path: "both.txt", Status: "MM", Staged: true, Unstaged: true, Tracked: true},
		{Path: "staged.txt", Status: "M ", Staged: true, Tracked: true},
		{Path: "work.txt", Status: " M", Unstaged: true, Tracked: true},
		{Path: "untracked.txt", Status: "??", Unstaged: true, Added: true},
	}
}

// changeRowPaths draws the file rows of rows as "section:path", leaving the
// headers out, for readable assertions.
func changeRowPaths(rows []changeRow) []string {
	var out []string
	for _, row := range rows {
		if row.isHeader() {
			continue
		}
		out = append(out, row.sideKey()+":"+row.file.Path)
	}
	return out
}

// pagedFileSession answers FileCommits in pages, recording the skip of every
// read so a test can see the drawer walk down a long file history.
type pagedFileSession struct {
	fakeSession
	total int
	mu    sync.Mutex
	skips []int
}

func (s *pagedFileSession) FileCommits(_ context.Context, path string, limit, skip int) ([]repository.Commit, error) {
	s.mu.Lock()
	s.skips = append(s.skips, skip)
	s.mu.Unlock()
	if skip >= s.total {
		return nil, nil
	}
	end := min(skip+limit, s.total)
	commits := make([]repository.Commit, 0, end-skip)
	for i := skip; i < end; i++ {
		commits = append(commits, repository.Commit{
			Hash:      fmt.Sprintf("%040d", i),
			ShortHash: fmt.Sprintf("%07d", i),
			Subject:   fmt.Sprintf("Commit %d", i),
		})
	}
	return commits, nil
}

func (s *pagedFileSession) FileCommitsIncluding(ctx context.Context, path, _ string, limit, skip int) ([]repository.Commit, error) {
	return s.FileCommits(ctx, path, limit, skip)
}

func (s *pagedFileSession) skipsRead() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.skips...)
}
