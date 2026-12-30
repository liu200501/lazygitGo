package repository

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func traceSubjects(t *testing.T, commits []Commit, err error) []string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	subjects := make([]string, len(commits))
	for i, commit := range commits {
		subjects[i] = commit.Subject
	}
	return subjects
}

func traceLines(last string) string {
	var text strings.Builder
	for i := range 20 {
		text.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	return text.String() + last + "\n"
}

// A branch that changed the file under its old name, merged after the rename,
// and the history from before the rename are all listed, and a file that later
// took the old name is not.
func TestFileCommitsTraceEveryName(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "old.txt", traceLines("a"), "create")
	runGit(t, dir, "checkout", "-b", "side")
	writeHistoryCommit(t, dir, "old.txt", "side\n"+traceLines("a"), "side edit")
	runGit(t, dir, "checkout", "main")
	runGit(t, dir, "mv", "old.txt", "new.txt")
	runGit(t, dir, "commit", "-m", "rename")
	runGit(t, dir, "merge", "--no-ff", "-m", "merge side", "side")
	writeHistoryCommit(t, dir, "new.txt", "new\n", "edit new")

	ctx := context.Background()
	commits, err := session.FileCommits(ctx, "new.txt", 10, 0)
	got := traceSubjects(t, commits, err)
	for _, want := range []string{"edit new", "rename", "side edit", "create"} {
		if !slices.Contains(got, want) {
			t.Fatalf("history = %v, lacks %q", got, want)
		}
	}
	names, err := session.(FileNameTracer).FileHistoryNames(ctx, "new.txt", "")
	if err != nil || !slices.Equal(names, []string{"new.txt", "old.txt"}) {
		t.Fatalf("names = %v, %v", names, err)
	}

	writeHistoryCommit(t, dir, "old.txt", "unrelated\n", "another file takes the name")
	commits, err = session.FileCommits(ctx, "new.txt", 10, 0)
	got = traceSubjects(t, commits, err)
	if slices.Contains(got, "another file takes the name") || !slices.Contains(got, "create") {
		t.Fatalf("history after the name was reused = %v", got)
	}

	// Opened from before the rename, the history goes on under the new name.
	origin := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "side"))
	runGit(t, dir, "rm", "old.txt")
	runGit(t, dir, "commit", "-m", "drop the other file")
	commits, err = session.FileCommitsIncluding(ctx, "old.txt", origin, 20, 0)
	got = traceSubjects(t, commits, err)
	for _, want := range []string{"edit new", "rename", "side edit", "create"} {
		if !slices.Contains(got, want) {
			t.Fatalf("history from before the rename = %v, lacks %q", got, want)
		}
	}
}
