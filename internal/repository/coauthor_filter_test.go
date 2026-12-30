package repository

import (
	"context"
	"slices"
	"testing"
)

// The author filter covers both Git's author identity and the people named by
// Co-authored-by trailers, without weakening the other search fields.
func TestSearchCommitsIncludesCoAuthors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Ada Lovelace")
	runGit(t, dir, "config", "user.email", "ada@example.com")
	runGit(t, dir, "commit", "--allow-empty", "--date=2020-01-01T12:00:00Z", "-m", "ordinary work; Grace explained it")
	runGit(t, dir, "commit", "--allow-empty", "--date=2020-01-02T12:00:00Z", "-m", "other work", "-m", "Co-authored-by: J. Doe <j@example.com>")
	runGit(t, dir, "commit", "--allow-empty", "--date=2020-01-03T12:00:00Z", "--author=Grace Hopper <grace@example.com>", "-m", "Grace's own work")
	runGit(t, dir, "commit", "--allow-empty", "--date=2020-01-04T12:00:00Z", "-m", "Feature work", "-m", "Co-authored-by: Grace Hopper <grace@example.com>")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	search := func(filter CommitFilter) []Commit {
		t.Helper()
		if filter.Limit <= 0 {
			filter.Limit = 20
		}
		commits, err := session.SearchCommits(ctx, filter)
		if err != nil {
			t.Fatal(err)
		}
		return commits
	}
	subjects := func(filter CommitFilter) []string {
		var names []string
		for _, commit := range search(filter) {
			names = append(names, commit.Subject)
		}
		return names
	}
	if got, want := subjects(CommitFilter{Author: "grace"}), []string{"Feature work", "Grace's own work"}; !slices.Equal(got, want) {
		t.Fatalf("author/co-author search = %q, want %q", got, want)
	}
	// A message query is ANDed with the co-author identity, and a dot in an
	// identity is literal rather than a regular-expression wildcard.
	if got := subjects(CommitFilter{Query: "Feature", Author: "grace"}); !slices.Equal(got, []string{"Feature work"}) {
		t.Fatalf("message and co-author search = %q", got)
	}
	if got := subjects(CommitFilter{Author: "J."}); !slices.Equal(got, []string{"other work"}) {
		t.Fatalf("literal co-author search = %q", got)
	}
	if got := subjects(CommitFilter{Author: "J. Doe <j@example.com>"}); !slices.Equal(got, []string{"other work"}) {
		t.Fatalf("full co-author suggestion search = %q", got)
	}
	// Both searches share pagination and de-duplicate a person matching both.
	if got := subjects(CommitFilter{Author: "grace", Limit: 1}); !slices.Equal(got, []string{"Feature work"}) {
		t.Fatalf("first co-author page = %q", got)
	}
	if got := subjects(CommitFilter{Author: "grace", Limit: 1, Skip: 1}); !slices.Equal(got, []string{"Grace's own work"}) {
		t.Fatalf("second co-author page = %q", got)
	}
	hash := search(CommitFilter{Author: "grace"})[0].Hash
	if got := search(CommitFilter{Query: hash[:8], Author: "grace"}); len(got) != 1 || got[0].Hash != hash {
		t.Fatalf("hash search did not recognize its co-author: %#v", got)
	}
	authors, err := session.Authors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(authors, "Grace Hopper") || !slices.Contains(authors, "J. Doe <j@example.com>") {
		t.Fatalf("co-authors are missing from the suggestions: %#v", authors)
	}

	// The popup follows the branch being searched rather than advertising a
	// person found only on another branch.
	runGit(t, dir, "checkout", "-b", "other")
	runGit(t, dir, "commit", "--allow-empty", "-m", "other branch", "-m", "Co-authored-by: Outside Only <outside@example.com>")
	inMain, err := session.(*gitSession).AuthorsForScope(ctx, CommitFilter{Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(inMain, "Outside Only <outside@example.com>") || !slices.Contains(inMain, "J. Doe <j@example.com>") {
		t.Fatalf("branch-scoped suggestions = %#v", inMain)
	}
}
