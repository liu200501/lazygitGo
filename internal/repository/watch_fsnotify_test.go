//go:build !windows && !darwin

package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestAddWatchTreeHonorsCancellation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	watcher, err := fsnotify.NewBufferedWatcher(1)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = addWatchTree(ctx, watcher, root, func(string, os.DirEntry) bool { return false })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled walk returned %v, want context.Canceled", err)
	}
	if paths := watcher.WatchList(); len(paths) != 0 {
		t.Fatalf("the cancelled walk installed watches: %v", paths)
	}
}

// drainRepositoryEvents waits until the watcher has had nothing to say for a
// while, so that the next event is known to follow the next change.
func drainRepositoryEvents(events <-chan struct{}) {
	for {
		select {
		case <-events:
		case <-time.After(500 * time.Millisecond):
			return
		}
	}
}

// Ignored directories would use up the system's watches, but what Git still
// tracks inside one must be noticed, also after the rules or the index change.
func TestWatchSkipsIgnoredDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "init", "--initial-branch=main")
	write(".gitignore", "node_modules/\nbuild/\n")
	write("node_modules/pkg/lib/index.js", "a")
	write("build/keep/tracked.txt", "a")
	write("build/junk/out.o", "a")
	write("src/main.c", "a")
	runGit(t, dir, "add", ".gitignore", "src")
	runGit(t, dir, "add", "-f", "build/keep/tracked.txt")

	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := session.(WatchingSession).Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	quiet := func(name string) {
		t.Helper()
		drainRepositoryEvents(events)
		write(name, "changed")
		select {
		case <-events:
			t.Fatalf("a change in the ignored %s notified the watcher", name)
		case <-time.After(500 * time.Millisecond):
		}
	}
	noticed := func(name string) {
		t.Helper()
		drainRepositoryEvents(events)
		write(name, "changed again")
		waitRepositoryEvent(t, events)
	}

	quiet("node_modules/pkg/lib/index.js")
	quiet("build/junk/out.o")
	noticed("build/keep/tracked.txt")
	noticed("src/main.c")

	// Directories made later follow the same rules.
	write("web/node_modules/dep/a.js", "a")
	quiet("web/node_modules/dep/a.js")
	noticed("web/page.html")

	// Another repository inside this one answers to its own rules.
	write("vendor/lib/.git/HEAD", "ref: refs/heads/main\n")
	write("vendor/lib/build/own.c", "a")
	noticed("vendor/lib/build/own.c")

	// A file added by force, then rules that no longer ignore a directory.
	runGit(t, dir, "add", "-f", "node_modules/pkg/lib/index.js")
	noticed("node_modules/pkg/lib/index.js")
	quiet("build/junk/out.o")
	write(".gitignore", "node_modules/\n")
	noticed("build/junk/out.o")
}
