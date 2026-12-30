package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A list of authors is read once; after that a repository that has only grown
// is asked for its new commits, and one that has not changed is not read at all.
func TestAuthorsAreCachedAndBroughtUpToDate(t *testing.T) {
	cache := t.TempDir()
	SetAuthorCacheDirectory(cache)
	t.Cleanup(func() { SetAuthorCacheDirectory("") })

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Ada Lovelace")
	runGit(t, dir, "config", "user.email", "ada@example.com")
	runGit(t, dir, "commit", "--allow-empty", "-m", "one")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	first, err := session.Authors(ctx)
	if err != nil || !slices.Equal(first, []string{"Ada Lovelace"}) {
		t.Fatalf("first = %v, %v", first, err)
	}
	files, _ := filepath.Glob(filepath.Join(cache, "authors-*.json"))
	if len(files) != 1 {
		t.Fatalf("cache files = %v", files)
	}

	// Unchanged: the stored list is the answer, even if it were altered.
	stored, _ := os.ReadFile(files[0])
	if again, _ := session.Authors(ctx); !slices.Equal(again, first) {
		t.Fatalf("again = %v", again)
	}

	runGit(t, dir, "commit", "--allow-empty", "--author=Grace Hopper <grace@example.com>", "-m", "two", "-m", "Co-authored-by: J. Doe <j@example.com>")
	grown, err := session.Authors(ctx)
	want := []string{"Ada Lovelace", "Grace Hopper", "J. Doe <j@example.com>"}
	if err != nil || !slices.Equal(grown, want) {
		t.Fatalf("grown = %v, %v", grown, err)
	}
	updated, _ := os.ReadFile(files[0])
	if string(updated) == string(stored) {
		t.Fatal("the cache was not brought up to date")
	}
	// A walk that is not plain is read in full and kept apart.
	if got, err := session.(interface {
		AuthorsForScope(context.Context, CommitFilter) ([]string, error)
	}).AuthorsForScope(ctx, CommitFilter{Walk: WalkFirstParent}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("first-parent = %v, %v", got, err)
	}
}

func TestParseShortstat(t *testing.T) {
	if got := parseShortstat(" 3 files changed, 10 insertions(+), 2 deletions(-)\n"); got != (DiffCount{Added: 10, Removed: 2, Files: 3}) {
		t.Fatalf("got %+v", got)
	}
	if got := parseShortstat(" 1 file changed, 4 deletions(-)\n"); got != (DiffCount{Removed: 4, Files: 1}) {
		t.Fatalf("got %+v", got)
	}
	if got := parseShortstat(""); got != (DiffCount{}) {
		t.Fatalf("got %+v", got)
	}
}
