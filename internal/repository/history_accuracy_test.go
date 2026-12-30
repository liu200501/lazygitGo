package repository

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func openHistoryForTest(t *testing.T, dir string) *gitSession {
	t.Helper()
	raw, err := (Opener{}).Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	session := raw.(*gitSession)
	session.SetDeferCommitStats(true)
	return session
}

func TestLineHistoryAndChangeSearchResolveRemoteDespiteNameCollision(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	git("checkout", "-b", "upstream")
	write("f.txt", append([]string{"inserted"}, numberedLines("5", "remote edit")...)...)
	git("commit", "-am", "upstream only")
	git("update-ref", "refs/remotes/origin/topic", "HEAD")
	tip := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	git("checkout", "main")
	git("tag", "origin/topic")
	s := openHistoryForTest(t, dir)
	checkBranch := func(branch string) {
		t.Helper()
		commits, err := s.SearchCommits(t.Context(), CommitFilter{Branch: branch, Limit: 1})
		if err != nil || len(commits) != 1 || commits[0].Hash != tip {
			t.Fatalf("branch %s: %+v, %v", branch, commits, err)
		}
	}
	checkBranch("origin/topic")
	git("branch", "origin/topic")
	checkBranch("refs/remotes/origin/topic")
	wantLineSubjects(t, dir, "f.txt", 5, 5, "origin/topic", "upstream only", "start")
	wantLineSubjects(t, dir, "f.txt", 5, 5, "refs/heads/origin/topic", "start")
	changes, err := s.LineHistoryFrom(t.Context(), "f.txt", 5, 5, "origin/topic", 0, true, nil)
	if err != nil || len(changes) != 1 || changes[0].Commit.Hash != tip || !strings.Contains(changes[0].Patch, "+remote edit") {
		t.Fatalf("since split: %+v, %v", changes, err)
	}
	for _, ref := range []string{"origin/topic", "main..origin/topic"} {
		for _, occurrences := range []bool{false, true} {
			q := HistoryChangeQuery{Ref: ref, Text: "remote edit", Path: "f.txt", Occurrences: occurrences}
			got, err := s.SearchHistoryChanges(t.Context(), q, HistoryChangeCursor{}, nil)
			if err != nil || len(got.Hits) != 1 || got.Hits[0].Commit.Hash != tip || !slices.Equal(got.Hits[0].Files, []string{"f.txt"}) {
				t.Fatalf("%+v: %+v, %v", q, got, err)
			}
		}
	}
}

func TestAuthorSearchFollowsGitOrderAndInvalidatesEmptyScan(t *testing.T) {
	t.Parallel()
	dir, git, _ := lineHistoryRepo(t)
	const author = "Grace Hopper <grace@example.com>"
	git("commit", "--allow-empty", "--date=2024-05-01T00:00:00Z", "--author="+author, "-m", "direct")
	s := openHistoryForTest(t, dir)
	f := CommitFilter{Author: "grace@example.com", Branch: "main", Limit: 1}
	check := func(want ...string) {
		t.Helper()
		commits, err := s.SearchCommits(t.Context(), f)
		var got []string
		for _, c := range commits {
			got = append(got, c.Subject)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%+v: got %q, %v, want %q", f, got, err, want)
		}
	}
	check("direct")
	f.Skip = 1
	check()
	git("commit", "--allow-empty", "--date=2001-05-01T00:00:00Z", "-m", "trailer", "-m", "Co-authored-by: "+author)
	f.Skip = 0
	check("trailer")
	git("commit", "--allow-empty", "--date=2001-05-01T00:00:00Z", "--author="+author, "-m", "both", "-m", "Co-authored-by: "+author)
	f.Limit = 2
	for _, order := range []CommitOrder{CommitOrderDate, CommitOrderTopological} {
		f.Order, f.Skip = order, 0
		check("both", "trailer")
		f.Skip = 1
		check("trailer", "direct")
		f.Skip = 2
		check("direct")
	}
}

func TestCommitHashRespectsWalkScopeAndCommitterTime(t *testing.T) {
	t.Parallel()
	dir, git, _ := lineHistoryRepo(t)
	git("commit", "--allow-empty", "--date=2000-01-01T00:00:00Z", "-m", "old author date")
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	s := openHistoryForTest(t, dir)
	start := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD^"))
	got, err := s.SearchCommits(t.Context(), CommitFilter{Path: "f.txt", Author: "Test <test@example.com>", Query: start, Limit: 5})
	if err != nil || len(got) != 1 || got[0].Hash != start {
		t.Fatalf("hash matching both path and full author: %+v, %v", got, err)
	}
	for _, f := range []CommitFilter{
		{Path: "f.txt"}, {Base: "HEAD"}, {Raw: "HEAD^"}, {Walk: WalkMerges}, {Until: time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		f.Query, f.Branch, f.Limit = hash, "main", 5
		got, err := s.SearchCommits(t.Context(), f)
		if err != nil || len(got) != 0 {
			t.Errorf("%+v should exclude hash: %+v, %v", f, got, err)
		}
	}
}

func TestLineHistoryBlameHandlesQuotedPathAndIgnoresUnrelatedHunks(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	const path = "一个[文件].txt"
	write(path, numberedLines()...)
	git("add", ".")
	git("commit", "-m", "add")
	s := openHistoryForTest(t, dir)
	got := s.blameWriters(t.Context(), path, 5, 5, "HEAD", nil)
	if len(got) != 1 || !strings.Contains(got[0].Patch, "+line 5") {
		t.Fatalf("blame: %+v", got)
	}
	if got := nearHunks("@@ -1 +1 @@\n-old\n+unrelated", 5, 5); got != "" {
		t.Fatalf("unrelated patch: %q", got)
	}
}
