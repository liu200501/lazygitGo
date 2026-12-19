package repository

import (
	"context"
	"reflect"
	"testing"
)

// The streamed read of a whole history counts what the read at once does.
func TestContributorHistoryMatchesTheSummary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for _, author := range []string{"Ann <ann@example.com>", "Bo <bo@example.com>", "Ann B <ANN@example.com>"} {
		runGit(t, dir, "-c", "user.name=C", "-c", "user.email=c@example.com", "commit", "--allow-empty", "-m", "x", "--author", author)
	}
	s := workingTreePatchSession(t, dir)
	want, err := s.ContributorSummary(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ContributorHistory(context.Background(), "main", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalCommits != 3 || len(got.Contributors) != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("history = %+v, summary = %+v", got, want)
	}
}
