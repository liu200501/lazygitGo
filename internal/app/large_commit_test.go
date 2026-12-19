package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// largeCommitSession counts a commit's files and loads them all on request.
type largeCommitSession struct {
	fakeSession
	total   int
	loadAll atomic.Int32
}

func (s *largeCommitSession) CommitFileCount(context.Context, repository.Commit) (int, error) {
	return s.total, nil
}

func (s *largeCommitSession) CommitFilesAll(context.Context, repository.Commit) ([]repository.CommitFile, error) {
	s.loadAll.Add(1)
	files := make([]repository.CommitFile, s.total)
	for i := range files {
		files[i] = repository.CommitFile{Path: fmt.Sprintf("bulk/file-%05d.txt", i), Status: "A", LinesAdded: 2}
	}
	return files, nil
}

func hugeCommitFiles(n int) []repository.CommitFile {
	files := make([]repository.CommitFile, n)
	for i := range files {
		files[i] = repository.CommitFile{Path: fmt.Sprintf("bulk/dir-%03d/file-%05d.txt", i%300, i), Status: "M", LinesSkipped: true}
	}
	return files
}

// openHugeCommit shows a capped history commit whose real size is total.
func openHugeCommit(t *testing.T, total int, shown int) (*harness, *largeCommitSession) {
	t.Helper()
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	session := &largeCommitSession{fakeSession: h.app.session.(fakeSession), total: total}
	h.app.session = session
	h.app.commitFiles = hugeCommitFiles(shown)
	// The page already drew this commit with counted files: forget what it decided.
	h.app.largeCommits = nil
	h.app.selectedCommitFile = 0
	h.refresh()
	h.refresh()
	return h, session
}

func TestCountPatchLinesIgnoresTheHeaderAndContext(t *testing.T) {
	patch := "diff --git a/f b/f\nindex 1..2 100644\n--- a/f\n+++ b/f\n@@ -1,3 +1,4 @@\n keep\n-old\n+new\n+newer\n keep\n\\ No newline at end of file\n@@ -9 +10 @@\n-x\n+y\n"
	if added, deleted := countPatchLines(patch); added != 3 || deleted != 2 {
		t.Fatalf("+%d −%d, want +3 −2", added, deleted)
	}
	if added, deleted := countPatchLines(""); added != 0 || deleted != 0 {
		t.Fatalf("an empty patch counts +%d −%d", added, deleted)
	}
}
