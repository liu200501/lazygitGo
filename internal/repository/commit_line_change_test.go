package repository

import (
	"context"
	"strings"
	"testing"
)

func TestHunkHoldingLinePicksTheHunkOfThatLine(t *testing.T) {
	t.Parallel()
	diff := "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -2 +2 @@\n-old two\n+new two\n@@ -9,0 +10,2 @@\n+ten\n+eleven\n"
	got := hunkHoldingLine(diff, 11)
	if len(got) != 2 || got[0] != (DiffLine{'+', "ten"}) || got[1] != (DiffLine{'+', "eleven"}) {
		t.Fatalf("hunk = %+v", got)
	}
	got = hunkHoldingLine(diff, 2)
	if len(got) != 2 || got[0].Kind != '-' || got[1].Text != "new two" {
		t.Fatalf("hunk = %+v", got)
	}
	if got := hunkHoldingLine(diff, 5); got != nil {
		t.Fatalf("line 5 is in no hunk, got %+v", got)
	}
}

func TestCommitLineChangeReadsOnlyThatFilesHunk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	writeCompareFixture(t, dir, "a.txt", "one\ntwo\nthree\n")
	writeCompareFixture(t, dir, "b.txt", "x\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")
	writeCompareFixture(t, dir, "a.txt", "one\nTWO\nthree\n")
	writeCompareFixture(t, dir, "b.txt", "y\n")
	runGit(t, dir, "commit", "-am", "change")
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	reader, ok := any(session).(CommitLineChangeSession)
	if !ok {
		t.Fatal("no CommitLineChange")
	}
	got, err := reader.CommitLineChange(context.Background(), Commit{Hash: hash}, "a.txt", 2)
	if err != nil || len(got) != 2 || got[0] != (DiffLine{'-', "two"}) || got[1] != (DiffLine{'+', "TWO"}) {
		t.Fatalf("change = %+v err = %v", got, err)
	}
}
