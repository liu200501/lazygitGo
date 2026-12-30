//go:build !windows

package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRefusedResetHardOffersTheCommandToRepeatWithSudo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir, session := mergeMethodFixture(t)
	sub := filepath.Join(dir, "locked")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	commitFileForTest(t, dir, "locked/f.txt", "committed\n", "locked file")
	if err := os.WriteFile(filepath.Join(sub, "f.txt"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Git replaces a file by writing a new one beside it, which a folder the
	// user cannot write to refuses, as a folder owned by another user does.
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })

	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	err := session.ResetToCommit(context.Background(), Commit{Hash: head, ShortHash: head[:7]}, ResetHard)
	err = session.ClassifyPermission(err)
	denied, ok := AsPermissionError(err)
	if !ok {
		t.Fatalf("the refused reset was not reported as a permission error: %v", err)
	}
	if len(denied.Args) == 0 || denied.Args[0] != "reset" || !slices.Contains(denied.Args, "--hard") {
		t.Fatalf("args = %v", denied.Args)
	}
	if DangerOf(denied.Args) != "reset-hard" {
		t.Fatalf("danger = %q", DangerOf(denied.Args))
	}
}

func TestDangerOf(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]string{
		"clean -fdx": "clean", "reset --hard abc": "reset-hard", "reset --soft abc": "",
		"checkout -- f": "overwrite", "restore -- .": "overwrite", "merge topic": "", "stash pop": "",
	} {
		if got := DangerOf(strings.Fields(args)); got != want {
			t.Errorf("DangerOf(%q) = %q, want %q", args, got, want)
		}
	}
}
