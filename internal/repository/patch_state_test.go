package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A file Git only calls modified because its line endings changed its size does
// not change the state Undo compares, before or after the index is refreshed.
func TestRepositoryStateIgnoresUnconfirmedModifications(t *testing.T) {
	// Not parallel: it turns back on what pinGitLineEndings turned off.
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "text")
	if err := os.WriteFile(path, []byte("one\r\ntwo\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	git := session.(*gitSession)
	before, err := git.patchRepositoryStateWithIgnored(false)
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt") // Refreshes the index; the content is the same.
	after, err := git.patchRepositoryStateWithIgnored(false)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("refreshing the index changed the state of an unchanged repository")
	}
}
