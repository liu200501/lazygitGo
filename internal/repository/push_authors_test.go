package repository

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUnpushedForeignAuthorsNamesOtherEmails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, s := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "a", "first", "first")
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, dir, "init", "--bare", remote)
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-u", "origin", "main")
	if got, err := s.UnpushedForeignAuthors(ctx); err != nil || len(got) != 0 {
		t.Fatalf("nothing to push: %v, %v", got, err)
	}
	writeHistoryCommit(t, dir, "b", "second", "second")
	runGit(t, dir, "commit", "--amend", "--no-edit", "--author", "Zed <zed@private.example>")
	got, err := s.UnpushedForeignAuthors(ctx)
	if err != nil || !reflect.DeepEqual(got, []string{"zed@private.example"}) {
		t.Fatalf("foreign authors = %v, %v", got, err)
	}
}
