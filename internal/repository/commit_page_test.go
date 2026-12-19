package repository

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

// A page read after the newest commits is the same as that part of one read.
func TestSearchCommitsSkipsToAPage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for i := range 5 {
		runGit(t, dir, "-c", "user.name=A", "-c", "user.email=a@example.com", "commit", "--allow-empty", "-m", fmt.Sprint("c", i))
	}
	s := workingTreePatchSession(t, dir)
	all, err := s.SearchCommits(context.Background(), CommitFilter{Branch: "main", Limit: 10})
	if err != nil || len(all) != 5 {
		t.Fatalf("all = %d commits, %v", len(all), err)
	}
	page, err := s.SearchCommits(context.Background(), CommitFilter{Branch: "main", Skip: 2, Limit: 2})
	if err != nil || !reflect.DeepEqual(page, all[2:4]) {
		t.Fatalf("page = %+v, want %+v (%v)", page, all[2:4], err)
	}
	if page[0].Subject != "c2" || page[0].ShortHash == "" || page[0].AuthorName != "A" || len(page[0].Parents) != 1 {
		t.Fatalf("commit = %+v", page[0])
	}
}
