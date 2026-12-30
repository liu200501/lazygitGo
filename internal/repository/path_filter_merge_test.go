package repository

import (
	"context"
	"slices"
	"testing"
)

// A merge shows the files it brought to the branch, so filtering by one of
// those files lists the merge too, not only the commits it merged.
func TestSearchCommitsByPathListsTheMergeThatBroughtTheChange(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	writeCompareFixture(t, dir, "a.txt", "a\n")
	writeCompareFixture(t, dir, "b.txt", "b\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")
	runGit(t, dir, "checkout", "-b", "topic")
	writeCompareFixture(t, dir, "a.txt", "changed\n")
	runGit(t, dir, "commit", "-am", "topic change")
	runGit(t, dir, "checkout", "main")
	writeCompareFixture(t, dir, "b.txt", "elsewhere\n")
	runGit(t, dir, "commit", "-am", "main change")
	runGit(t, dir, "merge", "--no-ff", "-m", "merge topic", "topic")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		filter CommitFilter
		want   []string
	}{
		{"brought by the merge", CommitFilter{Path: "a.txt"}, []string{"merge topic", "topic change", "base"}},
		{"already on the main line", CommitFilter{Path: "b.txt"}, []string{"main change", "base"}},
		{"with the author", CommitFilter{Path: "a.txt", Author: "Desktop Test"}, []string{"merge topic", "topic change", "base"}},
		{"without merges", CommitFilter{Path: "a.txt", NoMerges: true}, []string{"topic change", "base"}},
		{"merges only", CommitFilter{Path: "a.txt", Walk: WalkMerges}, []string{"merge topic"}},
	} {
		test.filter.Branch, test.filter.Limit = "main", 10
		commits, err := session.(*gitSession).SearchCommits(context.Background(), test.filter)
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		var got []string
		for _, commit := range commits {
			got = append(got, commit.Subject)
		}
		slices.Sort(got)
		slices.Sort(test.want)
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

// The commits of one side of a comparison take the same filter, and only that
// side's are searched.
func TestSearchCompareCommitsStaysInItsSide(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Desktop Test")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	for _, name := range []string{"a.txt", "b.txt"} {
		writeCompareFixture(t, dir, name, "one\n")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", "old "+name)
	}
	runGit(t, dir, "checkout", "-b", "topic")
	for _, name := range []string{"a.txt", "b.txt"} {
		writeCompareFixture(t, dir, name, "two\n")
		runGit(t, dir, "commit", "-am", "new "+name)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	search := func(exclude, include string, filter CommitFilter, skip int) []string {
		t.Helper()
		commits, more, err := session.(*gitSession).SearchCompareCommits(context.Background(), exclude, include, filter, skip)
		if err != nil || more {
			t.Fatalf("more %v, %v", more, err)
		}
		var got []string
		for _, commit := range commits {
			got = append(got, commit.Subject)
		}
		return got
	}
	if got := search("main", "topic", CommitFilter{Path: "a.txt"}, 0); !slices.Equal(got, []string{"new a.txt"}) {
		t.Errorf("by path: %q", got)
	}
	if got := search("main", "topic", CommitFilter{Base: "topic~1"}, 0); !slices.Equal(got, []string{"new b.txt"}) {
		t.Errorf("with a base: %q", got)
	}
	if got := search("main", "topic", CommitFilter{Query: "new"}, 1); !slices.Equal(got, []string{"new a.txt"}) {
		t.Errorf("the next page: %q", got)
	}
	if got := search("topic", "main", CommitFilter{Path: "a.txt"}, 0); len(got) != 0 {
		t.Errorf("the other side: %q", got)
	}
}
