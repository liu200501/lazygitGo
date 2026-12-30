package repository

import (
	"context"
	"testing"
)

// A commit listed in .git-blame-ignore-revs is looked past, and a list Git
// cannot read does not stop blame.
func TestBlameLooksPastIgnoredRevisions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("f.txt", numberedLines("3", "three")...)
	git("commit", "-am", "write three")
	write("f.txt", numberedLines("3", "  three")...)
	git("commit", "-am", "reformat")
	reformat := gitOutput(t, dir, "rev-parse", "HEAD")
	session := absorbSession(t, dir).(*gitSession)
	subject := func() string {
		t.Helper()
		lines, err := session.blameRevision(ctx, "", "f.txt")
		if err != nil || len(lines) < 3 {
			t.Fatalf("blame: %d lines, %v", len(lines), err)
		}
		return lines[2].Subject
	}
	if got := subject(); got != "reformat" {
		t.Fatalf("without a list: %q", got)
	}
	write(".git-blame-ignore-revs", "# formatting", reformat)
	if got := subject(); got != "write three" {
		t.Errorf("with the list: %q", got)
	}
	write(".git-blame-ignore-revs", "not-a-commit")
	if got := subject(); got != "reformat" {
		t.Errorf("with a broken list: %q", got)
	}
}
