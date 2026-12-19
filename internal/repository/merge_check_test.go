package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func mergeCheckSession(t *testing.T, dir string) FullSession {
	t.Helper()
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	return session
}

type mergeChecker interface {
	CheckMerge(ctx context.Context, base, compare string) (MergeCheck, error)
	MergeCheckFile(ctx context.Context, tree, path string) (string, error)
}

// A merge check says whether two branches conflict, shows the conflicted text,
// and leaves the repository exactly as it was.
func TestCheckMergeReportsConflictsWithoutChangingTheRepository(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	writeCompareFixture(t, dir, "clash.txt", "one\ntwo\nthree\n")
	writeCompareFixture(t, dir, "calm.txt", "alpha\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")

	runGit(t, dir, "checkout", "-b", "feature")
	writeCompareFixture(t, dir, "clash.txt", "one\ntwo feature\nthree\n")
	runGit(t, dir, "commit", "-am", "feature clash")
	runGit(t, dir, "checkout", "-b", "tidy", "main")
	writeCompareFixture(t, dir, "calm.txt", "alpha\nbeta\n")
	runGit(t, dir, "commit", "-am", "tidy")
	runGit(t, dir, "checkout", "main")
	writeCompareFixture(t, dir, "clash.txt", "one\ntwo main\nthree\n")
	runGit(t, dir, "commit", "-am", "main clash")

	checker, ok := any(mergeCheckSession(t, dir)).(mergeChecker)
	if !ok {
		t.Fatal("the session cannot check a merge")
	}
	headBefore := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	statusBefore := gitOutput(t, dir, "status", "--porcelain")

	check, err := checker.CheckMerge(context.Background(), "main", "feature")
	if errors.Is(err, ErrMergeCheckUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if check.Clean || len(check.Conflicts) != 1 || check.Conflicts[0].Path != "clash.txt" {
		t.Fatalf("check = %#v, want one conflict in clash.txt", check)
	}
	if len(check.Conflicts[0].Messages) == 0 {
		t.Errorf("the conflict has no message: %#v", check)
	}
	text, err := checker.MergeCheckFile(context.Background(), check.Tree, "clash.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "<<<<<<<") || !strings.Contains(text, "two main") || !strings.Contains(text, "two feature") {
		t.Errorf("conflicted text = %q, want both sides between markers", text)
	}

	clean, err := checker.CheckMerge(context.Background(), "main", "tidy")
	if err != nil {
		t.Fatal(err)
	}
	if !clean.Clean || len(clean.Conflicts) != 0 {
		t.Errorf("tidy check = %#v, want a clean merge", clean)
	}

	if after := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); after != headBefore {
		t.Errorf("HEAD moved from %s to %s", headBefore, after)
	}
	if after := gitOutput(t, dir, "status", "--porcelain"); after != statusBefore {
		t.Errorf("the working tree changed: %q -> %q", statusBefore, after)
	}
	if _, err := checker.CheckMerge(context.Background(), "-bad", "feature"); err == nil {
		t.Error("an option-like ref was accepted")
	}
}

// FetchTags brings in tags a remote has and the clone lacks, and changes
// nothing else.
func TestFetchTagsDownloadsTheRemotesTags(t *testing.T) {
	t.Parallel()
	origin, clone := t.TempDir(), t.TempDir()
	runGit(t, origin, "init", "--initial-branch=main")
	runGit(t, origin, "config", "user.name", "Desktop Test")
	runGit(t, origin, "config", "user.email", "desktop@example.com")
	writeCompareFixture(t, origin, "a.txt", "a\n")
	runGit(t, origin, "add", ".")
	runGit(t, origin, "commit", "-m", "one")
	runGit(t, clone, "clone", origin, ".")
	runGit(t, origin, "tag", "v9.9.9")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), clone))
	if err != nil {
		t.Fatal(err)
	}
	fetcher, ok := any(session).(TagFetchSession)
	if !ok {
		t.Fatal("the session cannot fetch tags")
	}
	if tags := gitOutput(t, clone, "tag", "--list"); strings.Contains(tags, "v9.9.9") {
		t.Fatalf("the clone already has the tag: %q", tags)
	}
	if err := fetcher.FetchTags(context.Background()); err != nil {
		t.Fatal(err)
	}
	if tags := gitOutput(t, clone, "tag", "--list"); !strings.Contains(tags, "v9.9.9") {
		t.Fatalf("FetchTags did not bring the tag: %q", tags)
	}
}

// ReadCommit reads one commit by hash directly and rejects anything that is
// not a hash.
func TestReadCommitByHash(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	writeCompareFixture(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "one")
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	reader, ok := any(session).(CommitReadSession)
	if !ok {
		t.Fatal("no ReadCommit")
	}
	commit, err := reader.ReadCommit(context.Background(), hash)
	if err != nil || commit.Hash != hash || commit.Subject != "one" {
		t.Fatalf("commit = %+v err = %v", commit, err)
	}
	if _, err := reader.ReadCommit(context.Background(), "--help"); err == nil {
		t.Fatal("a non-hash was accepted")
	}
}
