package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func splitNames(files []SplitFile, parts []CommitPart) []string {
	var out []string
	for _, part := range parts {
		var names []string
		for _, i := range part.Files {
			names = append(names, files[i].Path)
		}
		out = append(out, strings.Join(names, " "))
	}
	return out
}

func TestSuggestCommitParts(t *testing.T) {
	t.Parallel()
	files := []SplitFile{
		{Path: "README.md", Status: "M"}, {Path: "docs/use.md", Status: "M"},
		{Path: "go.mod", Status: "M"}, {Path: "go.sum", Status: "M"},
		{Path: "internal/app/reflog_filter.go", Status: "M"}, {Path: "internal/app/view_reflog.go", Status: "M"},
		{Path: "internal/app/commit_filter.go", Status: "M"}, {Path: "internal/app/commit_filter_test.go", Status: "M"},
		{Path: "internal/store/blob.go", Status: "M"}, {Path: "web/upload.ts", Status: "M"},
		{Path: "web/Button.tsx", Status: "A"}, {Path: "web/Button.test.tsx", Status: "A"},
	}
	history := []splitCommit{
		{subject: "feat: a", paths: []string{"internal/store/blob.go", "web/upload.ts"}},
		{subject: "fix(b): b", paths: []string{"internal/store/blob.go", "web/upload.ts"}},
		{subject: "fix: c", paths: []string{"internal/app/reflog_filter.go"}},
	}
	parts := suggestCommitParts(files, history)
	want := []string{
		"go.mod go.sum",
		"internal/app/reflog_filter.go internal/app/view_reflog.go",
		"internal/app/commit_filter.go internal/app/commit_filter_test.go",
		"internal/store/blob.go web/upload.ts",
		"web/Button.tsx web/Button.test.tsx",
		"README.md docs/use.md",
	}
	if got := splitNames(files, parts); !slices.Equal(got, want) {
		t.Fatalf("groups:\n%s", strings.Join(got, "\n"))
	}
	if parts[0].Summary != "build: update dependencies" || parts[1].Summary != "update reflog" || parts[4].Summary != "feat: add button" {
		t.Fatalf("summaries: %q, %q, %q", parts[0].Summary, parts[1].Summary, parts[4].Summary)
	}
	// Every file is in one group, whatever the size.
	var many []SplitFile
	for i := range splitCompareFiles + 50 {
		many = append(many, SplitFile{Path: string(rune('a'+i%7)) + "/f" + strings.Repeat("x", i) + ".go", Status: "M"})
	}
	seen := map[int]bool{}
	for _, part := range suggestCommitParts(many, nil) {
		for _, i := range part.Files {
			if seen[i] {
				t.Fatalf("file %d is in two groups", i)
			}
			seen[i] = true
		}
	}
	if len(seen) != len(many) {
		t.Fatalf("%d of %d files are grouped", len(seen), len(many))
	}
}

// Each part becomes one commit of what was staged; a file left out stays
// staged, edits not staged stay as they are, and Undo takes the commits back.
func TestCommitSplitMakesOneCommitPerPart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("old name.txt", numberedLines("5", "five")...)
	write("gone.txt", "bye")
	git("add", ".")
	git("commit", "-m", "more")
	head := splitGit(t, dir, "rev-parse", "HEAD")

	write("f.txt", numberedLines("3", "three")...)
	write("new.txt", "new")
	git("mv", "old name.txt", "named [x].txt")
	git("rm", "-q", "gone.txt")
	git("add", ".")
	write("f.txt", numberedLines("3", "three", "9", "not staged")...)
	before := splitGit(t, dir, "write-tree")
	status := splitGit(t, dir, "status", "--porcelain")

	session := absorbSession(t, dir)
	splitter := session.(CommitSplitSession)
	plan, err := splitter.PlanCommitSplit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) int {
		i := slices.IndexFunc(plan.Files, func(f SplitFile) bool { return f.Path == name })
		if i < 0 {
			t.Fatalf("%s is not in %+v", name, plan.Files)
		}
		return i
	}
	if !plan.Staged || len(plan.Files) != 4 || plan.Files[at("named [x].txt")].PreviousPath != "old name.txt" {
		t.Fatalf("plan: %+v", plan)
	}
	err = splitter.CommitSplit(ctx, plan, []CommitPart{
		{Files: []int{at("named [x].txt")}, Summary: "rename"},
		{Files: []int{at("f.txt"), at("gone.txt")}, Summary: "edit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := splitGit(t, dir, "log", "--format=%s", "-3"); got != "edit\nrename\nmore" {
		t.Fatalf("log: %q", got)
	}
	if got := splitGit(t, dir, "show", "--format=", "--name-status", "--no-renames", "HEAD~1"); got != "A\tnamed [x].txt\nD\told name.txt" {
		t.Fatalf("first commit: %q", got)
	}
	if got := splitGit(t, dir, "show", "--format=", "--name-status", "HEAD"); got != "M\tf.txt\nD\tgone.txt" {
		t.Fatalf("second commit: %q", got)
	}
	if strings.Contains(splitGit(t, dir, "show", "HEAD:f.txt"), "not staged") {
		t.Fatal("an unstaged edit was committed")
	}
	if got := splitGit(t, dir, "diff", "--cached", "--name-status"); got != "A\tnew.txt" {
		t.Fatalf("left staged: %q", got)
	}
	if got := splitGit(t, dir, "write-tree"); got != before {
		t.Fatal("the index changed")
	}
	history := session.(HistorySession)
	for range 2 {
		if err := history.Undo(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if splitGit(t, dir, "rev-parse", "HEAD") != head || splitGit(t, dir, "write-tree") != before || splitGit(t, dir, "status", "--porcelain") != status {
		t.Fatalf("after Undo: %s", splitGit(t, dir, "status", "--porcelain"))
	}
	// The old preview no longer fits once the index has moved.
	git("rm", "-q", "--cached", "new.txt")
	if err := splitter.CommitSplit(ctx, plan, plan.Parts); !errors.Is(err, ErrSplitChanged) {
		t.Fatalf("a stale preview: %v", err)
	}
}

// A commit a hook refuses stops the split: the ones before it stay, the others
// are still staged. What a hook rewrites is not staged back.
func TestCommitSplitWithHooks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("one.txt", "one")
	write("two.txt", "two")
	write("three.txt", "three")
	hook := "#!/bin/sh\nif git diff --cached --name-only | grep -q two; then echo no two; exit 1; fi\n" +
		"if git diff --cached --name-only | grep -q one; then echo formatted > one.txt; git add one.txt; fi\n"
	if err := os.MkdirAll(filepath.Join(dir, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", "pre-commit"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	session := absorbSession(t, dir)
	splitter := session.(CommitSplitSession)
	// Nothing is staged, so every change is offered.
	plan, err := splitter.PlanCommitSplit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Staged || len(plan.Files) != 3 {
		t.Fatalf("plan: %+v", plan)
	}
	git("add", ".")
	var parts []CommitPart
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		parts = append(parts, CommitPart{Summary: name, Files: []int{slices.IndexFunc(plan.Files, func(f SplitFile) bool { return f.Path == name })}})
	}
	err = splitter.CommitSplit(ctx, plan, parts)
	var stopped *SplitStoppedError
	if !errors.As(err, &stopped) || stopped.Done != 1 || stopped.Total != 3 || !strings.Contains(err.Error(), "no two") {
		t.Fatalf("error: %v", err)
	}
	if got := splitGit(t, dir, "log", "--format=%s", "-2"); got != "one.txt\nstart" {
		t.Fatalf("log: %q", got)
	}
	if got := splitGit(t, dir, "show", "HEAD:one.txt"); got != "formatted" {
		t.Fatalf("one.txt: %q", got)
	}
	if got := splitGit(t, dir, "status", "--porcelain"); got != "A  three.txt\nA  two.txt" {
		t.Fatalf("status: %q", got)
	}
}

func TestCommitSplitBeforeTheFirstCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	writeFile(t, filepath.Join(dir, "a.go"), "a\n")
	writeFile(t, filepath.Join(dir, "README.md"), "b\n")
	runGit(t, dir, "add", ".")
	splitter := absorbSession(t, dir).(CommitSplitSession)
	plan, err := splitter.PlanCommitSplit(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := splitter.CommitSplit(ctx, plan, plan.Parts); err != nil {
		t.Fatal(err)
	}
	if got := splitGit(t, dir, "log", "--format=%s"); got != "Add README.md\nAdd a.go" {
		t.Fatalf("log: %q", got)
	}
}

func splitGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimRight(gitOutput(t, dir, args...), "\r\n")
}
