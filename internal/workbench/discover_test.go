package workbench

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDiscoverRepositories(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	repo := filepath.Join(root, "team", "project")
	nested := filepath.Join(repo, "sub", "project")
	linked := filepath.Join(root, "a linked tree")
	bare := filepath.Join(root, "archive.git")
	newRepo(t, repo)
	newRepo(t, nested)
	run(t, repo, "git", "worktree", "add", "--detach", linked)
	run(t, root, "git", "init", "--bare", bare)
	_ = os.Symlink(root, filepath.Join(root, "loop"))
	if err := os.MkdirAll(filepath.Join(root, "invalid", ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := (Git{}).Discover(context.Background(), root)
	if err != nil || len(got.Repos) != 3 || got.Skipped != 1 {
		t.Fatalf("scan: %+v %v", got, err)
	}
	found := map[string]bool{}
	for _, r := range got.Repos {
		found[r.Path] = true
	}
	for _, p := range []string{repo, nested, bare} {
		if !found[CleanPath(p)] {
			t.Fatalf("missing %s: %+v", p, found)
		}
	}
	only, err := (Git{}).Discover(context.Background(), linked)
	if err != nil || len(only.Repos) != 1 || only.Repos[0].ID != CleanPath(filepath.Join(repo, ".git")) {
		t.Fatalf("linked: %+v %v", only, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Git{}).Discover(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := (Git{}).Discover(context.Background(), filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing root")
	}
}

func TestDiscoverReportsWhatItFindsAndSkipsDependencies(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	newRepo(t, filepath.Join(root, "work", "app"))
	newRepo(t, filepath.Join(root, "work", "node_modules", "dep"))
	var mu sync.Mutex
	var seen []string
	var scanned atomic.Int64
	got, err := (Git{}).DiscoverWith(context.Background(), root, DiscoverOptions{
		Scanned: &scanned,
		Found: func(r Repo) {
			mu.Lock()
			seen = append(seen, r.Path)
			mu.Unlock()
		},
	})
	if err != nil || len(got.Repos) != 1 || len(seen) != 1 || seen[0] != got.Repos[0].Path {
		t.Fatalf("scan: %+v seen %v %v", got, seen, err)
	}
	if scanned.Load() < 3 {
		t.Fatalf("scanned %d folders", scanned.Load())
	}
}

func TestDiscoverHomeShorthand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	work := filepath.Join(home, "work")
	if err := os.Mkdir(work, 0755); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"~/work", "~/work/", "  ~/work  ", "\u200b~/work", "\ufeff~\u200b/work", "～/work", "〜/work", work} {
		result, err := (Git{}).Discover(context.Background(), input)
		if err != nil || result.Root != CleanPath(work) {
			t.Errorf("scan %q: root %q, error %v", input, result.Root, err)
		}
	}
	for input, want := range map[string]string{"~": home, "~/": home, "~other/work": "~other/work", "./~/work": "./~/work", filepath.Join(home, "~", "work"): filepath.Join(home, "~", "work")} {
		got, err := scanRoot(input)
		if err != nil || got != CleanPath(want) {
			t.Errorf("%q: got %q, %v; want %q", input, got, err, CleanPath(want))
		}
	}
}

func TestDiscoverReadsPastFirstDirectoryBatch(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	for i := range 520 {
		path := filepath.Join(root, fmt.Sprint(i))
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a", "z"} {
		newRepo(t, filepath.Join(root, name))
	}
	got, err := (Git{}).Discover(context.Background(), root)
	if err != nil || len(got.Repos) != 2 || filepath.Base(got.Repos[0].Path) != "a" || filepath.Base(got.Repos[1].Path) != "z" {
		t.Fatalf("scan %+v %v", got, err)
	}
}
