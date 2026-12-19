package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stashVariantRepository has one file with a staged change, one with an
// unstaged change and one file changed both ways.
func stashVariantRepository(t *testing.T) (string, FullSession) {
	t.Helper()
	dir, session := newHistoryEditingSession(t)
	for _, name := range []string{"staged.txt", "unstaged.txt", "both.txt"} {
		writeHistoryCommit(t, dir, name, name+"\n", "add "+name)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("staged.txt", "staged edit\n")
	runGit(t, dir, "add", "staged.txt")
	write("unstaged.txt", "unstaged edit\n")
	write("both.txt", "both staged\n")
	runGit(t, dir, "add", "both.txt")
	write("both.txt", "both staged\nboth unstaged\n")
	return dir, session
}

func TestStashUnstagedChangesLeavesTheIndexAndHEADAlone(t *testing.T) {
	t.Parallel()
	dir, session := stashVariantRepository(t)
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := session.StashUnstagedChanges(context.Background(), "only unstaged"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("HEAD moved from %s to %s", head, got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "both.txt\nstaged.txt" {
		t.Fatalf("staged files = %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--name-only")); got != "" {
		t.Fatalf("unstaged changes remain: %q", got)
	}
	if got := gitOutput(t, dir, "show", ":both.txt"); got != "both staged\n" {
		t.Fatalf("the index lost its version of both.txt: %q", got)
	}
	if got := gitOutput(t, dir, "stash", "list"); !strings.Contains(got, "only unstaged") {
		t.Fatalf("stash list = %q", got)
	}
	if got := gitOutput(t, dir, "stash", "show", "--name-only", "stash@{0}"); strings.Contains(got, "staged.txt") && !strings.Contains(got, "unstaged.txt") {
		t.Fatalf("the stash holds the wrong files: %q", got)
	}
}

func TestStashUnstagedChangesRefusesWhenThereIsNothingToSeparate(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "a.txt", "a\n", "initial")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	if err := session.StashUnstagedChanges(context.Background(), ""); err == nil {
		t.Fatal("stashed unstaged changes with nothing staged")
	}
	runGit(t, dir, "add", "a.txt")
	if err := session.StashUnstagedChanges(context.Background(), ""); err == nil {
		t.Fatal("stashed unstaged changes with none present")
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); got != head {
		t.Fatalf("a refused stash moved HEAD to %s", got)
	}
}

func TestStashKeepingIndexLeavesTheStagedWorkInTheTree(t *testing.T) {
	t.Parallel()
	dir, session := stashVariantRepository(t)
	if err := session.StashKeepingIndex(context.Background(), "keep index"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "diff", "--cached", "--name-only")); got != "both.txt\nstaged.txt" {
		t.Fatalf("staged files = %q", got)
	}
	content, err := os.ReadFile(filepath.Join(dir, "unstaged.txt"))
	if err != nil || string(content) != "unstaged.txt\n" {
		t.Fatalf("the unstaged edit was not stashed away: %q, %v", content, err)
	}
	if got := gitOutput(t, dir, "stash", "list"); !strings.Contains(got, "keep index") {
		t.Fatalf("stash list = %q", got)
	}
}
