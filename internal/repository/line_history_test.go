package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Lines carried onto another branch find the commits there that changed them
// since the branches split, whatever the local commits moved or added.
func TestLineHistoryOnFollowsLinesOntoAnotherBranch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	write := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	original := []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	write(original...)
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "base")

	runGit(t, dir, "checkout", "-b", "up")
	changed := slices.Clone(original)
	changed[4] = "FIVE"
	write(changed...)
	runGit(t, dir, "commit", "-am", "upstream changes five")
	changed[8] = "NINE"
	write(changed...)
	runGit(t, dir, "commit", "-am", "upstream changes nine")

	runGit(t, dir, "checkout", "-b", "gone", "main")
	write(slices.Concat(original[:4], original[5:])...)
	runGit(t, dir, "commit", "-am", "upstream drops five")

	runGit(t, dir, "checkout", "main")
	write(slices.Concat([]string{"local a", "local b"}, original)...)
	runGit(t, dir, "commit", "-am", "local adds two lines on top")

	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	on := session.(LineHistoryOnSession)
	ctx := context.Background()
	// "five" is line 7 here, after the two local lines.
	got, err := on.LineHistoryOn(ctx, "a.txt", 7, 7, "up", nil)
	if err != nil || len(got) != 1 || got[0].Commit.Subject != "upstream changes five" {
		t.Fatalf("lines on up: %+v, %v", got, err)
	}
	if _, err := on.LineHistoryOn(ctx, "a.txt", 1, 1, "up", nil); !errors.Is(err, ErrLinesAddedLocally) {
		t.Fatalf("a local line: %v", err)
	}
	if _, err := on.LineHistoryOn(ctx, "a.txt", 7, 7, "gone", nil); !errors.Is(err, ErrLinesGone) {
		t.Fatalf("a removed line: %v", err)
	}
	if got, err := on.LineHistoryOn(ctx, "a.txt", 4, 4, "up", nil); err != nil || len(got) != 0 {
		t.Fatalf("an untouched line: %+v, %v", got, err)
	}
	if _, err := on.LineHistoryOn(ctx, "a.txt", 7, 7, "--output=x", nil); err == nil {
		t.Fatal("a revision that looks like an option was accepted")
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("the search changed the working tree: %q", status)
	}
	if head := git("rev-parse", "--abbrev-ref", "HEAD"); head != "main" {
		t.Fatalf("HEAD moved to %s", head)
	}
}
