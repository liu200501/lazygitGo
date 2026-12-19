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
