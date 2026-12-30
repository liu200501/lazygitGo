package repository

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchRequestHeadIntoABranch(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, dir, "init", "--bare", "--initial-branch=main", bare)
	runGit(t, dir, "remote", "add", "origin", bare)
	runGit(t, dir, "checkout", "-b", "work")
	push := func(text string) string {
		writeHistoryCommit(t, dir, "f.txt", text, text)
		runGit(t, dir, "push", "--force", "origin", "HEAD:refs/pull/7/head", "HEAD:refs/heads/work")
		return strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	}
	fetcher := session.(RequestCheckoutSession)
	fetch := func(wantName, wantTip string) {
		t.Helper()
		name, err := fetcher.FetchRequestHead(ctx, "origin", "refs/pull/7/head", "pr-7")
		if err != nil || name != wantName {
			t.Fatalf("fetched into %q, %v; want %q", name, err, wantName)
		}
		if tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/"+name)); tip != wantTip {
			t.Fatalf("%s is at %s, want %s", name, tip, wantTip)
		}
	}
	fetch("pr-7", push("one"))
	first := push("two")
	fetch("pr-7", first)
	// Rebased on the server: the branch here keeps its commits.
	runGit(t, dir, "reset", "--hard", "HEAD~1")
	rebased := push("three")
	fetch("pr-7-2", rebased)
	if tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/heads/pr-7")); tip != first {
		t.Fatalf("pr-7 moved to %s", tip)
	}
	if _, err := fetcher.FetchRequestHead(ctx, "origin", "refs/pull/8/head", "pr-8"); err == nil {
		t.Fatal("a request that is not there was fetched")
	}
	if err := fetcher.FetchRemoteTracking(ctx, "origin", "work"); err != nil {
		t.Fatal(err)
	}
	if tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/remotes/origin/work")); tip != rebased {
		t.Fatalf("origin/work is at %s, want %s", tip, rebased)
	}
}
