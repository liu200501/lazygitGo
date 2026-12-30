package repository

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// A branch's own commits are the ones its base does not have, without the
// merges: main's later commits pulled in by a merge are not the branch's work.
func TestCommitFilterNoMergesAndBaseListOnlyTheBranchsOwnCommits(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	commitFileForTest(t, dir, "base.txt", "base\n", "base work")
	runGit(t, dir, "checkout", "-b", "feature")
	commitFileForTest(t, dir, "f1.txt", "1\n", "feature one")
	runGit(t, dir, "checkout", "main")
	commitFileForTest(t, dir, "m1.txt", "1\n", "main one")
	runGit(t, dir, "checkout", "feature")
	runGit(t, dir, "merge", "--no-ff", "-m", "Merge main into feature", "main")
	commitFileForTest(t, dir, "f2.txt", "2\n", "feature two")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	subjects := func(filter CommitFilter) string {
		t.Helper()
		filter.Limit = 50
		commits, err := session.(*gitSession).SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, commit := range commits {
			names = append(names, commit.Subject)
		}
		return strings.Join(names, "|")
	}
	if got := subjects(CommitFilter{Branch: "feature"}); !strings.Contains(got, "Merge main into feature") || !strings.Contains(got, "main one") {
		t.Fatalf("the plain list should be the messy one: %q", got)
	}
	if got := subjects(CommitFilter{Branch: "feature", NoMerges: true}); strings.Contains(got, "Merge main into feature") || !strings.Contains(got, "main one") {
		t.Fatalf("no merges should only drop the merge: %q", got)
	}
	if got := subjects(CommitFilter{Branch: "feature", Base: "main"}); strings.Contains(got, "main one") || strings.Contains(got, "base work") || !strings.Contains(got, "Merge main into feature") {
		t.Fatalf("a base should drop what main has: %q", got)
	}
	want := "feature two|feature one"
	if got := subjects(CommitFilter{Branch: "feature", Base: "main", NoMerges: true}); got != want {
		t.Fatalf("own commits: %q, want %q", got, want)
	}
	// With no branch named, the checked-out one is meant.
	if got := subjects(CommitFilter{Base: "main", NoMerges: true}); got != want {
		t.Fatalf("own commits of HEAD: %q, want %q", got, want)
	}
}

// Branch and Base are any revision Git reads, not only branch names: HEAD~2,
// a tag, a hash, or a range's ends.
func TestCommitFilterBranchAndBaseTakeAnyRevision(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	for _, name := range []string{"one", "two", "three", "four"} {
		commitFileForTest(t, dir, name+".txt", name+"\n", name)
		if name == "two" {
			runGit(t, dir, "tag", "v2")
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	subjects := func(filter CommitFilter) string {
		t.Helper()
		filter.Limit = 50
		commits, err := session.(*gitSession).SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatalf("%+v: %v", filter, err)
		}
		var names []string
		for _, commit := range commits {
			names = append(names, commit.Subject)
		}
		return strings.Join(names, "|")
	}
	for _, c := range []struct {
		filter CommitFilter
		want   string
	}{
		{CommitFilter{Branch: "HEAD~1", Base: "HEAD~3"}, "three|two"},
		{CommitFilter{Base: "v2"}, "four|three"},
		{CommitFilter{Branch: "main", Base: "HEAD~2"}, "four|three"},
		{CommitFilter{Branch: "HEAD~1"}, "three|two|one"},
	} {
		if got := subjects(c.filter); got != c.want {
			t.Errorf("%+v = %q, want %q", c.filter, got, c.want)
		}
	}
}

// The filter reaches past Base..Branch: several bases, the symmetric
// difference, the walk's own modes and a revision expression of Git's own.
func TestCommitFilterWalkSymmetricAndRawRevisions(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	commitFileForTest(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "checkout", "-b", "feature")
	commitFileForTest(t, dir, "f1.txt", "1\n", "feature one")
	runGit(t, dir, "checkout", "main")
	commitFileForTest(t, dir, "m1.txt", "1\n", "main one")
	runGit(t, dir, "tag", "v1")
	runGit(t, dir, "checkout", "-b", "hotfix")
	commitFileForTest(t, dir, "h1.txt", "1\n", "hotfix one")
	runGit(t, dir, "checkout", "feature")
	runGit(t, dir, "merge", "--no-ff", "-m", "Merge main", "main")
	commitFileForTest(t, dir, "f2.txt", "2\n", "feature two")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	subjects := func(filter CommitFilter) string {
		t.Helper()
		filter.Limit = 50
		commits, err := session.(*gitSession).SearchCommits(context.Background(), filter)
		if err != nil {
			t.Fatalf("%+v: %v", filter, err)
		}
		var names []string
		for _, commit := range commits {
			names = append(names, commit.Subject)
		}
		return strings.Join(names, "|")
	}
	for _, c := range []struct {
		name   string
		filter CommitFilter
		want   string
	}{
		{"two bases", CommitFilter{Branch: "feature", Base: "main hotfix"}, "feature two|Merge main|feature one"},
		{"first parent", CommitFilter{Branch: "feature", Walk: WalkFirstParent}, "feature two|Merge main|feature one|base"},
		{"merges only", CommitFilter{Branch: "feature", Walk: WalkMerges}, "Merge main"},
		{"ancestry path", CommitFilter{Branch: "feature", Base: "v1", Walk: WalkAncestryPath}, "feature two|Merge main"},
		{"symmetric", CommitFilter{Branch: "feature", Base: "hotfix", Symmetric: true}, "feature two|Merge main|hotfix one|feature one"},
		{"raw", CommitFilter{Raw: "feature ^main ^hotfix"}, "feature two|Merge main|feature one"},
		{"raw with a conflicting branch", CommitFilter{Branch: "hotfix", Raw: "main..feature"}, "feature two|Merge main|feature one"},
	} {
		got := subjects(c.filter)
		// Commits made in the same second come in either order.
		sorted := func(text string) string {
			parts := strings.Split(text, "|")
			slices.Sort(parts)
			return strings.Join(parts, "|")
		}
		if sorted(got) != sorted(c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, bad := range []CommitFilter{{Raw: "--all"}, {Base: "main --all"}, {Raw: "main ^--output=x"}} {
		if _, err := session.(*gitSession).SearchCommits(context.Background(), CommitFilter{Raw: bad.Raw, Base: bad.Base, Limit: 5}); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if _, err := session.(*gitSession).SearchCommits(context.Background(), CommitFilter{Raw: "nosuchref", Limit: 5}); err == nil {
		t.Error("an unknown revision gave no error")
	}
}
