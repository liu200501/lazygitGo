package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With core.autocrlf, Git warns about line endings while a diff succeeds. The
// warning belongs to neither the patch nor the line counts.
func TestLineEndingWarningsStayOutOfDiffs(t *testing.T) {
	// Not parallel: it turns back on what pinGitLineEndings turned off.
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "one\ntwo\n")
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "text")
	write("a.txt", "one\nTWO\nthree\n")
	write("new.txt", "fresh\n")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil || len(snapshot.Files) != 2 {
		t.Fatalf("files = %#v, %v", snapshot.Files, err)
	}
	for _, file := range snapshot.Files {
		if file.Path == "a.txt" && (file.LinesAdded != 2 || file.LinesDeleted != 1) {
			t.Errorf("line counts = +%d -%d, want +2 -1", file.LinesAdded, file.LinesDeleted)
		}
		diff, err := session.Diff(context.Background(), file, DiffOptions{ContextLines: 3})
		if err != nil || !strings.HasPrefix(diff.Patch, "diff --git ") {
			t.Errorf("diff of %s = %q, %v", file.Path, diff.Patch, err)
		}
	}
}
