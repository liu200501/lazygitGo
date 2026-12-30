package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryUsesGitLFS(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if repositoryUsesGitLFS(dir) {
		t.Fatal("an empty folder does not use LFS")
	}
	attributes := filepath.Join(dir, ".gitattributes")
	if err := os.WriteFile(attributes, []byte("*.txt text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if repositoryUsesGitLFS(dir) {
		t.Fatal("attributes without the lfs filter do not use LFS")
	}
	if err := os.WriteFile(attributes, []byte("*.txt text\n*.bin filter=lfs diff=lfs merge=lfs -text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !repositoryUsesGitLFS(dir) {
		t.Fatal("the lfs filter must be found")
	}
}
