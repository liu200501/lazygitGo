package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRequestSourceReadsWhatARequestWouldBring(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, dir, "init", "--bare", "--initial-branch=main", bare)
	runGit(t, dir, "remote", "add", "origin", bare)
	runGit(t, dir, "push", "origin", "HEAD:refs/heads/main")
	runGit(t, dir, "fetch", "origin")
	// It follows the target, as a branch made from origin/main does. A push
	// goes to its own name all the same.
	runGit(t, dir, "checkout", "-b", "work", "--track", "origin/main")
	reader := session.(RequestSourceSession)
	read := func(branch RequestBranch, target string) RequestSource {
		t.Helper()
		source, err := reader.RequestSource(ctx, branch, target)
		if err != nil {
			t.Fatal(err)
		}
		return source
	}
	const target = "refs/remotes/origin/main"
	if got := read(RequestBranch{Local: "work"}, target); got.Remote != "origin" || got.RemoteBranch != "work" || got.Pushed != "" ||
		got.Ahead != 0 || !got.Compared || got.Total != 0 {
		t.Fatalf("a branch without commits: %+v", got)
	}

	writeHistoryCommit(t, dir, "a.txt", "one\ntwo\n", "Add a file\n\nIt has two lines.")
	writeHistoryCommit(t, dir, "b.txt", "one\n", "Add another")
	got := read(RequestBranch{Local: "work"}, target)
	if got.Pushed != "" || got.Ahead != 2 || got.Behind != 0 || got.Total != 2 || got.Files != 2 || got.Added != 3 || got.Removed != 1 {
		t.Fatalf("a branch to push: %+v", got)
	}
	if first := got.Commits[1]; first.Subject != "Add a file" || first.Body != "It has two lines." || first.Hash == "" || first.Time == 0 {
		t.Fatalf("commit = %+v", first)
	}

	runGit(t, dir, "push", "--set-upstream", "origin", "work")
	pushed := read(RequestBranch{Local: "work"}, target)
	if pushed.Ahead != 0 || pushed.Pushed != pushed.Head || pushed.Total != 2 {
		t.Fatalf("a pushed branch: %+v", pushed)
	}
	// Amended: the remote has a commit this branch lacks, and the reverse.
	runGit(t, dir, "commit", "--amend", "-m", "Add another, reworded")
	if got = read(RequestBranch{Local: "work"}, target); got.Ahead != 1 || got.Behind != 1 {
		t.Fatalf("a branch that went its own way: %+v", got)
	}
	// What is on the server is a source too.
	if got = read(RequestBranch{Remote: "origin", Branch: "work"}, target); got.Head != pushed.Head || got.Ahead != 0 || got.Behind != 0 || got.Total != 2 {
		t.Fatalf("the branch on the remote: %+v", got)
	}
	if got = read(RequestBranch{Local: "work"}, "refs/remotes/origin/none"); got.Compared || got.Head == "" {
		t.Fatalf("an unknown target: %+v", got)
	}
	if _, err := reader.RequestSource(ctx, RequestBranch{Local: "gone"}, target); err == nil {
		t.Fatal("a branch that does not exist was read")
	}
	if _, err := reader.RequestSource(ctx, RequestBranch{Remote: "origin", Branch: "gone"}, target); err == nil {
		t.Fatal("a remote branch that does not exist was read")
	}

	runGit(t, dir, "checkout", "--orphan", "island")
	runGit(t, dir, "commit", "-m", "Begin anew")
	if got = read(RequestBranch{Local: "island"}, target); !got.Unrelated || got.Total != 1 {
		t.Fatalf("a branch of another history: %+v", got)
	}
}

func TestTemplateFilesListsOnlyWhereTemplatesAre(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	for name, text := range map[string]string{
		".github/PULL_REQUEST_TEMPLATE.md":              "## What\n",
		".github/ISSUE_TEMPLATE/bug.md":                 "bug",
		".github/workflows/deep/ci.yml":                 "ci",
		".gitlab/merge_request_templates/Über größe.md": "gitlab",
		"docs/pull_request_template/one.md":             "one",
		"docs/guide/long.md":                            "long",
		"README.md":                                     "readme",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "templates")
	reader := session.(RequestSourceSession)
	files, err := reader.TemplateFiles(ctx, "HEAD", []string{".github", ".gitlab", ".gitea", ".", "docs"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".github/PULL_REQUEST_TEMPLATE.md", ".github/ISSUE_TEMPLATE/bug.md", ".gitlab/merge_request_templates/Über größe.md",
		"docs/pull_request_template/one.md", "README.md"} {
		if !slices.Contains(files, name) {
			t.Fatalf("%s is missing among %q", name, files)
		}
	}
	for _, name := range files {
		if strings.Contains(name, "deep") || strings.Contains(name, "guide") {
			t.Fatalf("%s was listed", name)
		}
	}
	if text, err := reader.FileText(ctx, "HEAD", ".gitlab/merge_request_templates/Über größe.md"); err != nil || text != "gitlab" {
		t.Fatalf("text = %q, %v", text, err)
	}
	if _, err := reader.FileText(ctx, "HEAD", "none"); err == nil {
		t.Fatal("a missing file was read")
	}
	if _, err := reader.TemplateFiles(ctx, "nowhere", []string{"."}); err == nil {
		t.Fatal("an unknown revision was listed")
	}
}

func TestFetchCommitBringsItWithoutAName(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, dir, "init", "--bare", "--initial-branch=main", bare)
	runGit(t, dir, "remote", "add", "origin", bare)
	fork := t.TempDir()
	runGit(t, dir, "clone", dir, fork)
	runGit(t, fork, "config", "user.name", "Other")
	runGit(t, fork, "config", "user.email", "other@example.com")
	writeHistoryCommit(t, fork, "theirs.txt", "text", "Theirs")
	runGit(t, fork, "push", bare, "HEAD:refs/pull/3/head")
	want := strings.TrimSpace(gitOutput(t, fork, "rev-parse", "HEAD"))

	fetcher := session.(RequestCheckoutSession)
	if fetcher.HasCommit(ctx, want) || fetcher.HasCommit(ctx, "") {
		t.Fatal("the commit is here already")
	}
	before := gitOutput(t, dir, "for-each-ref")
	if hash, err := fetcher.FetchCommit(ctx, "origin", "refs/pull/3/head"); err != nil || hash != want {
		t.Fatalf("fetched %q, %v; want %s", hash, err, want)
	}
	if !fetcher.HasCommit(ctx, want) {
		t.Fatal("the commit did not come")
	}
	if after := gitOutput(t, dir, "for-each-ref"); after != before {
		t.Fatalf("the refs changed:\n%s", after)
	}
	if _, err := fetcher.FetchCommit(ctx, "origin", "refs/pull/4/head"); err == nil {
		t.Fatal("a request that is not there was fetched")
	}
	if _, err := fetcher.FetchCommit(ctx, "--upload-pack=x", "refs/pull/3/head"); err == nil {
		t.Fatal("an option was taken for a remote")
	}
}
