package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func commitFileForTest(t *testing.T, dir, name, content, subject string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "--", name)
	runGit(t, dir, "commit", "-m", subject)
}

// mergeMethodFixture is a repository on main with topic one commit ahead.
func mergeMethodFixture(t *testing.T) (string, *gitSession) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	commitFileForTest(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "checkout", "-b", "topic")
	commitFileForTest(t, dir, "topic.txt", "topic\n", "topic work")
	runGit(t, dir, "checkout", "main")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	opened, ok := any(session).(MergeMethodSession)
	if !ok {
		t.Fatal("the session cannot choose a merge method")
	}
	return dir, opened.(*gitSession)
}

func parentsOfHead(t *testing.T, dir string) int {
	t.Helper()
	return len(strings.Fields(gitOutput(t, dir, "log", "-1", "--format=%P")))
}

func TestMergeBranchWithEachMethod(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("fast-forward only", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		if err := session.MergeBranchWith(ctx, "topic", MergeFastForwardOnly); err != nil {
			t.Fatal(err)
		}
		if got, want := gitOutput(t, dir, "rev-parse", "HEAD"), gitOutput(t, dir, "rev-parse", "topic"); got != want {
			t.Fatalf("HEAD is %s, want topic %s", got, want)
		}
	})

	t.Run("fast-forward only refuses a diverged branch", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		commitFileForTest(t, dir, "main.txt", "main\n", "main work")
		before := gitOutput(t, dir, "rev-parse", "HEAD")
		if err := session.MergeBranchWith(ctx, "topic", MergeFastForwardOnly); err == nil {
			t.Fatal("a diverged branch was merged")
		}
		if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != before {
			t.Fatalf("HEAD moved to %s", got)
		}
	})

	t.Run("merge commit", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		if err := session.MergeBranchWith(ctx, "topic", MergeCommit); err != nil {
			t.Fatal(err)
		}
		if got := parentsOfHead(t, dir); got != 2 {
			t.Fatalf("HEAD has %d parents, want 2", got)
		}
	})

	t.Run("squash stages without committing", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		before := gitOutput(t, dir, "rev-parse", "HEAD")
		if err := session.MergeBranchWith(ctx, "topic", MergeSquash); err != nil {
			t.Fatal(err)
		}
		if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != before {
			t.Fatalf("squash committed: HEAD is %s", got)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "topic.txt" {
			t.Fatalf("staged %q, want topic.txt", got)
		}
		if err := session.Commit(ctx, "topic squashed", "", false); err != nil {
			t.Fatal(err)
		}
		if got := parentsOfHead(t, dir); got != 1 {
			t.Fatalf("the squashed commit has %d parents, want 1", got)
		}
	})

	t.Run("no commit stages the merge and keeps it pending", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		before := gitOutput(t, dir, "rev-parse", "HEAD")
		if err := session.MergeBranchWith(ctx, "topic", MergeNoCommit); err != nil {
			t.Fatal(err)
		}
		if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != before {
			t.Fatalf("the merge committed: HEAD is %s", got)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "topic.txt" {
			t.Fatalf("staged %q, want topic.txt", got)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); err != nil {
			t.Fatalf("the merge is not pending: %v", err)
		}
		if err := session.Commit(ctx, "merge topic", "", false); err != nil {
			t.Fatal(err)
		}
		if got := parentsOfHead(t, dir); got != 2 {
			t.Fatalf("the finished merge has %d parents, want 2", got)
		}
	})

	t.Run("stashing everything the merge staged ends the merge", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		if err := session.MergeBranchWith(ctx, "topic", MergeNoCommit); err != nil {
			t.Fatal(err)
		}
		files := snapshotFiles(t, session)
		if err := session.StashSelectedFiles(ctx, "all of it", files, false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
			t.Fatalf("the merge is still pending after everything was stashed: %v", err)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "status", "--porcelain")); got != "" {
			t.Fatalf("changes left:\n%s", got)
		}
	})

	t.Run("stashing the staged changes ends the merge they made", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		if err := session.MergeBranchWith(ctx, "topic", MergeNoCommit); err != nil {
			t.Fatal(err)
		}
		if err := session.StashStagedChanges(ctx, "staged merge"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git", "MERGE_HEAD")); !os.IsNotExist(err) {
			t.Fatalf("the merge is still pending: %v", err)
		}
	})

	t.Run("squash refuses when something is staged", func(t *testing.T) {
		t.Parallel()
		dir, session := mergeMethodFixture(t)
		if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("edited\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", "base.txt")
		if err := session.MergeBranchWith(ctx, "topic", MergeSquash); err == nil {
			t.Fatal("squash mixed with the staged change")
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "base.txt" {
			t.Fatalf("staged %q, want only base.txt", got)
		}
	})
}

func TestSearchCommitsByPath(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	commitFileForTest(t, dir, "src/app/main.go", "package main\n", "add main")
	commitFileForTest(t, dir, "docs/notes.md", "notes\n", "add notes")

	subjects := func(filter CommitFilter) []string {
		t.Helper()
		filter.Limit = 50
		commits, err := session.SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, commit := range commits {
			found = append(found, commit.Subject)
		}
		return found
	}
	for path, want := range map[string][]string{
		"src/app/main.go": {"add main"},
		"main.go":         {"add main"},
		"src":             {"add main"},
		"app/":            {"add main"},
		"*.md":            {"add notes"},
		"missing":         nil,
		// With a directory in it a path is read from the root alone, which
		// keeps Git's changed-path index in use on a large history.
		"src/app":      {"add main"},
		"app/main.go":  nil,
		"app/*.go":     nil,
		"src/app/*.go": {"add main"},
	} {
		if got := subjects(CommitFilter{Path: path, Branch: "main"}); !slices.Equal(got, want) {
			t.Errorf("path %q found %q, want %q", path, got, want)
		}
	}
	if got := subjects(CommitFilter{Path: "main.go", Query: "notes"}); got != nil {
		t.Errorf("the message and the path were not both required: %q", got)
	}
	// A hash that names a commit outside the path must not be listed.
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if got := subjects(CommitFilter{Path: "main.go", Query: hash}); got != nil {
		t.Errorf("a hash query ignored the path: %q", got)
	}
}

func TestSearchCommitsShowsWhatIsKnownEarly(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	commitFileForTest(t, dir, "own.txt", "own\n", "by the author")
	runGit(t, dir, "commit", "--allow-empty", "-m", "shared work", "-m", "Co-authored-by: Pat Partner <pat@example.com>")
	hash := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD~1"))

	progressive := session
	var pages [][]string
	subjects := func(commits []Commit) []string {
		var out []string
		for _, commit := range commits {
			out = append(out, commit.Subject)
		}
		return out
	}
	// The commit a hash names leads before the message search is done.
	final, err := progressive.SearchCommitsProgressively(context.Background(), CommitFilter{Branch: "main", Query: hash[:10], Limit: 50},
		func(page []Commit) { pages = append(pages, subjects(page)) })
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 || !slices.Equal(pages[0], []string{"by the author"}) || !slices.Equal(subjects(final), []string{"by the author"}) {
		t.Errorf("hash search showed %q first and ended with %q", pages, subjects(final))
	}
	// A person who is also a co-author: both kinds of match end up in the list.
	pages = nil
	final, err = progressive.SearchCommitsProgressively(context.Background(), CommitFilter{Branch: "main", Author: "Pat Partner", Limit: 50},
		func(page []Commit) { pages = append(pages, subjects(page)) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(subjects(final), []string{"shared work"}) {
		t.Errorf("co-authored commit missing: %q", subjects(final))
	}
	if len(pages) == 0 {
		t.Error("nothing was shown before the end of the search")
	}
}

// A branch read with a way of walking and a base, as the Branches page asks.
func TestSearchCommitsWalksAndLeavesOutABaseOnABranch(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	commitFileForTest(t, dir, "a.txt", "a\n", "work on main")
	subjects := func(filter CommitFilter) []string {
		t.Helper()
		filter.Branch, filter.Limit = "main", 50
		commits, err := session.SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, commit := range commits {
			out = append(out, commit.Subject)
		}
		return out
	}
	all := subjects(CommitFilter{})
	if len(all) < 2 {
		t.Fatalf("the fixture has too little history: %q", all)
	}
	if got := subjects(CommitFilter{Walk: WalkFirstParent}); len(got) == 0 {
		t.Errorf("the first-parent walk shows nothing: %q", got)
	}
	if got := subjects(CommitFilter{Base: "HEAD~1"}); !slices.Equal(got, []string{"work on main"}) {
		t.Errorf("the base did not leave its commits out: %q", got)
	}
	if merged := subjects(CommitFilter{Walk: WalkMerges}); len(merged) >= len(all) {
		t.Errorf("merges only shows %q out of %q", merged, all)
	}
}
