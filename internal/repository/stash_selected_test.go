package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A stash of chosen files holds those files only, and the changes staged in
// the others stay as they were.
func TestStashSelectedFilesLeavesOtherStagedChangesOut(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
		return string(output)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.invalid")
	write("chosen.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	write("edited.txt", "a\n")
	write("gone.txt", "b\n")
	write("moved.txt", "c\nd\ne\n")
	git("add", ".")
	git("commit", "-m", "initial")

	write("chosen.txt", "one\n2\n3\n4\n5\n6\n7\n8\n9\n")
	git("add", "chosen.txt")
	write("chosen.txt", "one\n2\n3\n4\n5\n6\n7\n8\nnine\n")
	write("edited.txt", "staged\n")
	git("add", "edited.txt")
	write("edited.txt", "staged\nand more\n")
	git("rm", "-q", "gone.txt")
	git("mv", "moved.txt", "renamed.txt")
	write("added.txt", "new\n")
	git("add", "added.txt")
	write("loose.txt", "untracked\n")
	before := git("status", "--porcelain")

	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	stasher := session.(interface {
		StashSelectedFiles(context.Context, string, []File, bool) error
	})
	err = stasher.StashSelectedFiles(context.Background(), "one file", []File{{Path: "chosen.txt", Tracked: true, Staged: true, Status: "MM"}}, false)
	if err != nil {
		t.Fatal(err)
	}

	if got := git("stash", "show", "--include-untracked", "--name-status", "stash@{0}"); got != "M\tchosen.txt\n" {
		t.Fatalf("stashed:\n%s", got)
	}
	want := strings.Replace(before, "MM chosen.txt\n", "", 1)
	if got := git("status", "--porcelain"); got != want {
		t.Fatalf("left in the tree:\n%s\nwant:\n%s", got, want)
	}
	if got := git("show", ":edited.txt"); got != "staged\n" {
		t.Fatalf("staged edited.txt = %q", got)
	}
	// Applying it brings back the chosen file and touches nothing else.
	git("stash", "apply", "stash@{0}")
	if got, _ := os.ReadFile(filepath.Join(dir, "chosen.txt")); string(got) != "one\n2\n3\n4\n5\n6\n7\n8\nnine\n" {
		t.Fatalf("chosen.txt = %q", got)
	}
	others := func(status string) string {
		var kept []string
		for _, line := range strings.Split(status, "\n") {
			if !strings.HasSuffix(line, "chosen.txt") {
				kept = append(kept, line)
			}
		}
		return strings.Join(kept, "\n")
	}
	if got := git("status", "--porcelain"); others(got) != others(before) {
		t.Fatalf("after applying:\n%s\nbefore:\n%s", got, before)
	}
}
