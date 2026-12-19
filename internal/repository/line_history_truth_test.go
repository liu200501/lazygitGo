package repository

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// lineHistoryRepo is a repository whose f.txt holds the numbers 1 to 20.
func lineHistoryRepo(t *testing.T) (string, func(...string), func(string, ...string)) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) { t.Helper(); runGit(t, dir, args...) }
	git("init", "--initial-branch=main")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	write := func(name string, lines ...string) {
		t.Helper()
		writeFile(t, filepath.Join(dir, name), strings.Join(lines, "\n")+"\n")
	}
	write("f.txt", numberedLines()...)
	git("add", ".")
	git("commit", "-m", "start")
	return dir, git, write
}

func numberedLines(changes ...string) []string {
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	// changes are pairs of a line number, from 1, and its new text.
	for i := 0; i+1 < len(changes); i += 2 {
		var at int
		fmt.Sscan(changes[i], &at)
		lines[at-1] = changes[i+1]
	}
	return lines
}

func lineSubjects(t *testing.T, dir, path string, first, last int, ref string) ([]string, error) {
	t.Helper()
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := session.(LineHistoryPagedSession).LineHistoryFrom(context.Background(), path, first, last, ref, 0, false, nil)
	var subjects []string
	for _, change := range changes {
		subjects = append(subjects, change.Commit.Subject)
	}
	return subjects, err
}

func wantLineSubjects(t *testing.T, dir, path string, first, last int, ref string, want ...string) {
	t.Helper()
	got, err := lineSubjects(t, dir, path, first, last, ref)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%s:%d-%d %s = %q, %v; want %q", path, first, last, ref, got, err, want)
	}
}

// A file renamed and not yet committed still has its history.
func TestLineHistoryFollowsAnUncommittedRename(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	write("f.txt", numberedLines("5", "five")...)
	git("commit", "-am", "change five")
	git("mv", "f.txt", "g.txt")
	write("g.txt", slices.Concat([]string{"new on top"}, numberedLines("5", "five"))...)
	wantLineSubjects(t, dir, "g.txt", 6, 6, "", "change five", "start")
	if _, err := lineSubjects(t, dir, "g.txt", 1, 1, ""); !errors.Is(err, ErrLinesNotCommitted) {
		t.Errorf("an added line: %v", err)
	}
	write("brand-new.txt", "a")
	if _, err := lineSubjects(t, dir, "brand-new.txt", 1, 1, ""); !errors.Is(err, ErrLinesNotCommitted) {
		t.Errorf("an untracked file: %v", err)
	}
}

// Settings that change what Git prints must not change what is searched.
func TestLineHistoryIgnoresSettingsThatWouldChangeItsResults(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	write("f.txt", numberedLines("3", "three")...)
	git("commit", "-am", "change three")
	write("f.txt", numberedLines("3", "three", "6", "six")...)
	git("commit", "-am", "change six")

	// Edits around line 6, not committed: with hunks joined, the line would
	// be searched as lines 3 to 9, and pick up line 3's commit.
	git("config", "diff.interHunkContext", "10")
	write("f.txt", numberedLines("3", "edit", "6", "six", "9", "edit")...)
	wantLineSubjects(t, dir, "f.txt", 6, 6, "", "change six", "start")

	// A file marked as not to be diffed still has its lines counted.
	git("config", "--unset", "diff.interHunkContext")
	writeFile(t, filepath.Join(dir, ".git", "info", "attributes"), "f.txt -diff\n")
	write("f.txt", slices.Concat([]string{"a", "b", "c"}, numberedLines("3", "three", "6", "six"))...)
	wantLineSubjects(t, dir, "f.txt", 9, 9, "", "change six", "start")
}

// A history goes on past renames whatever the user's rename settings say.
func TestLineHistoryFollowsRenamesDespiteSettings(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	write("other.txt", "one", "two", "three", "four", "five", "six")
	git("add", ".")
	git("commit", "-m", "add other")
	write("f.txt", numberedLines("5", "five")...)
	git("commit", "-am", "change five")
	git("mv", "f.txt", "g.txt")
	git("mv", "other.txt", "moved.txt")
	write("g.txt", numberedLines("5", "five", "20", "end")...)
	write("moved.txt", "one", "two", "three", "four", "five", "six", "seven")
	git("commit", "-am", "rename both")
	git("config", "diff.renames", "false")
	git("config", "diff.renameLimit", "1")
	wantLineSubjects(t, dir, "g.txt", 5, 5, "", "change five", "start")
}

// Another branch that renamed the file is searched under its name there.
func TestLineHistoryFindsAFileRenamedOnTheBranchSearched(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	git("checkout", "-b", "up")
	git("mv", "f.txt", "g.txt")
	git("commit", "-m", "rename")
	write("g.txt", numberedLines("5", "five")...)
	git("commit", "-am", "change five upstream")
	git("checkout", "main")
	wantLineSubjects(t, dir, "f.txt", 5, 5, "up", "change five upstream", "start")

	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	since, err := session.(LineHistoryOnSession).LineHistoryOn(context.Background(), "f.txt", 5, 5, "up", nil)
	if err != nil || len(since) != 1 || since[0].Commit.Subject != "change five upstream" {
		t.Errorf("since the split: %+v, %v", since, err)
	}
}

// The message under a commit's subject is kept, to be searched.
func TestLineHistoryReadsTheCommitMessageBody(t *testing.T) {
	t.Parallel()
	dir, git, write := lineHistoryRepo(t)
	write("f.txt", numberedLines("5", "five")...)
	git("commit", "-am", "change five", "-m", "why it\nchanged")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := session.(LineHistorySession).LineHistory(context.Background(), "f.txt", 5, 5, nil)
	if err != nil || len(changes) != 2 || changes[0].Body != "why it\nchanged" || !strings.Contains(changes[0].Patch, "+five") {
		t.Fatalf("changes: %+v, %v", changes, err)
	}
}
