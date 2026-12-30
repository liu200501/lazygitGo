package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeWithMoveAsideKeepsTheUntrackedFile(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	backup, err := session.MergeBranchWithOptions(context.Background(), "topic", MergeDefault, MergeOptions{MoveAside: []string{"topic.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "topic.txt")); string(got) != "topic\n" {
		t.Fatalf("merged file = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(backup, "topic.txt")); string(got) != "mine\n" {
		t.Fatalf("the moved file was not kept in %s: %q", backup, got)
	}
	if !strings.Contains(backup, MergeBackupDirName) {
		t.Fatalf("backup outside the git directory: %s", backup)
	}
	if status := gitOutput(t, dir, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Fatalf("the backup must not show in the working tree: %q", status)
	}
}

func TestMergeWithMoveAsideRefusesTrackedAndOutsidePaths(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	for _, path := range []string{"base.txt", "../outside.txt", "/etc/passwd"} {
		if _, err := session.MergeBranchWithOptions(context.Background(), "topic", MergeDefault, MergeOptions{MoveAside: []string{path}}); err == nil {
			t.Fatalf("%q must be refused", path)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "base.txt")); string(got) != "base\n" {
		t.Fatalf("a refused path was touched: %q", got)
	}
}

func TestMergeWithAutoStashCarriesLocalChangesAcross(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	lines := "a\nb\nc\nd\ne\nf\ng\n"
	commitFileForTest(t, dir, "base.txt", lines, "lines")
	runGit(t, dir, "checkout", "-b", "topic2")
	commitFileForTest(t, dir, "base.txt", strings.Replace(lines, "a\n", "A\n", 1), "first line")
	runGit(t, dir, "checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte(strings.Replace(lines, "g\n", "G\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	// Without the option Git refuses; with it the merge goes through.
	if err := session.MergeBranchWith(context.Background(), "topic2", MergeDefault); err == nil {
		t.Fatal("a plain merge over local changes must fail")
	}
	if _, err := session.MergeBranchWithOptions(context.Background(), "topic2", MergeDefault, MergeOptions{AutoStash: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "base.txt"))
	if string(got) != "A\nb\nc\nd\ne\nf\nG\n" {
		t.Fatalf("both changes must survive, got %q", got)
	}
	if list := gitOutput(t, dir, "stash", "list"); strings.TrimSpace(list) != "" {
		t.Fatalf("the stash must be applied and dropped: %q", list)
	}
}
