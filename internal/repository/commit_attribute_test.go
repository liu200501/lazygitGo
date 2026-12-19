package repository

import (
	"context"
	"strings"
	"testing"
)

func TestSetCommitAuthorOnHeadAndOlderCommits(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	before, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if err := session.SetCommitAuthor(context.Background(), before.Commits[0], "Ada Lovelace <ada@example.com>"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%an <%ae>")); got != "Ada Lovelace <ada@example.com>" {
		t.Fatalf("head author = %q", got)
	}

	after, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SetCommitAuthor(context.Background(), after.Commits[1], "Grace Hopper <grace@example.com>"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "--format=%s|%an <%ae>")); !strings.Contains(got, "middle|Grace Hopper <grace@example.com>") ||
		!strings.Contains(got, "tip|Ada Lovelace <ada@example.com>") {
		t.Fatalf("authors after rewriting the middle commit:\n%s", got)
	}
	if got := gitOutput(t, dir, "show", "HEAD:two.txt"); got != "two\n" {
		t.Fatalf("files changed: %q", got)
	}
}

func TestResetCommitAuthorUsesTheConfiguredUser(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "tip")
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SetCommitAuthor(context.Background(), snapshot.Commits[1], "Someone Else <else@example.com>"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := session.ResetCommitAuthor(context.Background(), snapshot.Commits[1]); err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(gitOutput(t, dir, "config", "user.name")) + " <" + strings.TrimSpace(gitOutput(t, dir, "config", "user.email")) + ">"
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "--format=%s|%an <%ae>", "--grep=initial")); got != "initial|"+want {
		t.Fatalf("author = %q, want %q", got, want)
	}
}

func TestAddCommitCoAuthorKeepsTheBodyAndAppendsTrailers(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial\n\nbody text")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "tip")
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	older := snapshot.Commits[1]
	for _, who := range []string{"Ada Lovelace <ada@example.com>", "Grace Hopper <grace@example.com>"} {
		if err := session.AddCommitCoAuthor(context.Background(), older, who); err != nil {
			t.Fatal(err)
		}
		if snapshot, err = session.Snapshot(context.Background()); err != nil {
			t.Fatal(err)
		}
		older = snapshot.Commits[1]
	}
	got := strings.TrimSpace(gitOutput(t, dir, "log", "--format=%B", "--grep=initial"))
	want := "initial\n\nbody text\n\nCo-authored-by: Ada Lovelace <ada@example.com>\nCo-authored-by: Grace Hopper <grace@example.com>"
	if got != want {
		t.Fatalf("message:\n%s\nwant:\n%s", got, want)
	}
}

func TestCommitAttributeRejectsMalformedIdentities(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "Ada", "Ada <>", "<ada@example.com>", "Ada ada@example.com", "Ada <a@b> extra", "--author=x <a@b.c>\nz"} {
		if err := session.SetCommitAuthor(context.Background(), snapshot.Commits[0], bad); err == nil {
			t.Errorf("SetCommitAuthor(%q) succeeded", bad)
		}
		if err := session.AddCommitCoAuthor(context.Background(), snapshot.Commits[0], bad); err == nil {
			t.Errorf("AddCommitCoAuthor(%q) succeeded", bad)
		}
	}
}

func TestAmendCommitRangeChangesEveryCommitOfARun(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "initial")
	writeHistoryCommit(t, dir, "two.txt", "two\n", "middle")
	writeHistoryCommit(t, dir, "three.txt", "three\n", "tip")
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	run := snapshot.Commits[:2] // tip and middle
	ctx := context.Background()
	if err := session.AmendCommitRange(ctx, run, AttributeCoAuthor, "Ada <ada@example.com>"); err != nil {
		t.Fatal(err)
	}
	for _, rev := range []string{"HEAD", "HEAD~1"} {
		if got := gitOutput(t, dir, "log", "-1", "--format=%B", rev); !strings.Contains(got, "Co-authored-by: Ada <ada@example.com>") {
			t.Fatalf("%s message = %q", rev, got)
		}
	}
	if got := gitOutput(t, dir, "log", "-1", "--format=%B", "HEAD~2"); strings.Contains(got, "Co-authored-by") {
		t.Fatalf("the commit outside the run changed: %q", got)
	}
	snapshot, err = session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.AmendCommitRange(ctx, snapshot.Commits[:2], AttributeAuthor, "Grace <grace@example.com>"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "log", "-2", "--format=%an")); got != "Grace\nGrace" {
		t.Fatalf("authors = %q", got)
	}
	snapshot, _ = session.Snapshot(ctx)
	if err := session.AmendCommitRange(ctx, []Commit{snapshot.Commits[0], snapshot.Commits[2]}, AttributeResetAuthor, ""); err == nil {
		t.Fatal("a run with a gap must be refused")
	}
	if err := session.AmendCommitRange(ctx, snapshot.Commits[:2], AttributeCoAuthor, "nobody"); err == nil {
		t.Fatal("an identity without an email must be refused")
	}
}
