package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func commitFile(t *testing.T, dir, name, content, message string, at string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", name)
	runGit(t, dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", message, "--date="+at)
}

func TestOverviewReadsFollowTheRepository(t *testing.T) {
	ctx := context.Background()
	dir, full := recoveryRepository(t)
	session := full.(*gitSession)

	languages, err := session.LanguageStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if inside, _ := filepath.Glob(filepath.Join(dir, ".git", "lazygitgo", "cache", "*")); len(inside) != 0 {
		t.Fatalf("the repository was written to: %v", inside)
	}
	again, err := session.LanguageStats(ctx)
	if err != nil || again.TotalFiles != languages.TotalFiles || len(again.Languages) != len(languages.Languages) {
		t.Fatalf("repeated languages differ: %#v vs %#v (%v)", again, languages, err)
	}
	commitFile(t, dir, "main.go", "package main\n", "add go", "2026-01-02T00:00:00Z")
	changed, err := session.LanguageStats(ctx)
	if err != nil || changed.TotalFiles != languages.TotalFiles+1 {
		t.Fatalf("languages after a commit: %#v (%v), before %#v", changed, err, languages)
	}

	first, err := session.FirstCommitTime(ctx, "")
	if err != nil || first == 0 {
		t.Fatalf("first commit = %d, %v", first, err)
	}
	repeated, err := session.FirstCommitTime(ctx, "")
	if err != nil || repeated != first {
		t.Fatalf("repeated first commit = %d, want %d (%v)", repeated, first, err)
	}
	// A repeated answer must not outlive its branch: a new root commit on a new
	// branch can be the oldest.
	runGit(t, dir, "checkout", "--orphan", "older")
	runGit(t, dir, "rm", "-rf", "--quiet", ".")
	commitFile(t, dir, "old.txt", "old\n", "old root", "2001-01-01T00:00:00Z")
	oldest, err := session.FirstCommitTime(ctx, "")
	if err != nil || oldest >= first {
		t.Fatalf("first commit after a new root = %d, want older than %d (%v)", oldest, first, err)
	}

	since, until := int64(1_000_000_000), int64(2_000_000_000)
	summary, err := session.ContributorSummaryBetween(ctx, "", since, until)
	if err != nil || summary.TotalCommits == 0 {
		t.Fatalf("summary = %#v, %v", summary, err)
	}
	same, err := session.ContributorSummaryBetween(ctx, "", since, until)
	if err != nil || same.TotalCommits != summary.TotalCommits || len(same.Contributors) != len(summary.Contributors) {
		t.Fatalf("repeated summary differs: %#v vs %#v (%v)", same, summary, err)
	}
	commitFile(t, dir, "more.txt", "more\n", "more", "2001-06-01T00:00:00Z")
	next, err := session.ContributorSummaryBetween(ctx, "", since, until)
	if err != nil || next.TotalCommits != summary.TotalCommits+1 {
		t.Fatalf("summary after a commit = %d, want %d (%v)", next.TotalCommits, summary.TotalCommits+1, err)
	}
}

func TestRecentCommitsAreReusedOnlyWhileNoRefMoves(t *testing.T) {
	dir, full := recoveryRepository(t)
	session := full.(*gitSession)
	first, err := session.recentCommits(50)
	if err != nil || len(first) != 1 {
		t.Fatalf("first read = %d commits, %v", len(first), err)
	}
	again, err := session.recentCommits(50)
	if err != nil || len(again) != 1 || again[0] != first[0] {
		t.Fatalf("an unchanged repository was read again: %v", err)
	}
	commitFile(t, dir, "b.txt", "b\n", "second", "2026-02-01T00:00:00Z")
	after, err := session.recentCommits(50)
	if err != nil || len(after) != 2 {
		t.Fatalf("after a commit = %d commits, %v", len(after), err)
	}
	runGit(t, dir, "tag", "v1")
	tagged, err := session.recentCommits(50)
	if err != nil || len(tagged) != 2 || len(tagged[0].Tags) == 0 {
		t.Fatalf("a new tag was not seen: %v, %v", tagged, err)
	}
	runGit(t, dir, "checkout", "--detach")
	detached, err := session.recentCommits(50)
	if err != nil || len(detached) != 2 || detached[0] == tagged[0] {
		t.Fatalf("detaching HEAD was not seen: %v", err)
	}
}
