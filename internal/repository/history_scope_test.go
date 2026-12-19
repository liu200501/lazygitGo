package repository

import (
	"context"
	"strings"
	"testing"
)

func TestHistoryReadsExcludeInternalSnapshotRefs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Human Author")
	runGit(t, dir, "config", "user.email", "human@example.com")
	runGit(t, dir, "commit", "--allow-empty", "-m", "ordinary work")
	ordinaryHash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	runGit(t, dir, "checkout", "--detach")
	runGit(t, dir, "config", "user.name", "Internal Snapshot")
	runGit(t, dir, "config", "user.email", "snapshot@example.invalid")
	runGit(t, dir, "commit", "--allow-empty", "-m", "private recovery snapshot")
	internalHash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	runGit(t, dir, "update-ref", "refs/lazygitgo/test-snapshot", internalHash)
	runGit(t, dir, "update-ref", "refs/lazygitgo/recovery/"+internalHash, internalHash)
	runGit(t, dir, "checkout", "main")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	commits, err := session.RecentCommits(ctx, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0].Hash != ordinaryHash {
		t.Fatalf("RecentCommits exposed internal refs: %#v", commits)
	}
	for _, query := range []string{"private recovery snapshot", internalHash} {
		matches, err := session.SearchCommits(ctx, CommitFilter{Query: query, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Errorf("SearchCommits(%q) exposed internal refs: %#v", query, matches)
		}
		matches, err = session.SearchCommits(ctx, CommitFilter{Query: query, Limit: 20, IncludeInternalRefs: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 1 || matches[0].Hash != internalHash {
			t.Errorf("SearchCommits(%q) with internal refs = %#v, want %s", query, matches, internalHash)
		} else if !matches[0].RecoveryPoint {
			t.Errorf("SearchCommits(%q) did not identify the recovery ref tip", query)
		}
	}
	ordinary, err := session.SearchCommits(ctx, CommitFilter{Query: "ordinary work", Limit: 20, IncludeInternalRefs: true})
	if err != nil || len(ordinary) != 1 || ordinary[0].Hash != ordinaryHash {
		t.Fatalf("all-refs search lost the ordinary commit: %#v, %v", ordinary, err)
	}
	if ordinary[0].RecoveryPoint {
		t.Fatal("an ordinary branch commit was marked as a recovery point")
	}
	foundMain := false
	for _, ref := range ordinary[0].Refs() {
		foundMain = foundMain || ref.Kind == CommitRefBranch && ref.Name == "main"
	}
	if !foundMain {
		t.Fatalf("internal ref decorations hid the ordinary main branch: %#v", ordinary[0].Refs())
	}
	authors, err := session.Authors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(authors) != 1 || authors[0] != "Human Author" {
		t.Fatalf("Authors included internal snapshot authors: %#v", authors)
	}
}
