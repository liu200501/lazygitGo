package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A watcher must not need a descriptor per file: large repositories have more
// files than the process may open. Not parallel, because the limit it lowers
// belongs to the whole process.
func TestWatchNeedsNoDescriptorPerFile(t *testing.T) {
	const limit, dirs, filesPerDir = 256, 20, 30
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for d := range dirs {
		sub := filepath.Join(dir, fmt.Sprintf("dir%02d", d))
		if err := os.Mkdir(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		for f := range filesPerDir {
			if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("%02d.txt", f)), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}

	var saved syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &saved); err != nil {
		t.Fatal(err)
	}
	lowered := saved
	lowered.Cur = limit
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lowered); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &saved); err != nil {
			t.Error(err)
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := session.(WatchingSession).Watch(ctx)
	if err != nil {
		t.Fatalf("watching %d files with a limit of %d descriptors: %v", dirs*filesPerDir, limit, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dir19", "29.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-events:
	case <-time.After(time.Second):
		t.Fatal("an edit did not notify within a second")
	}

	cancel()
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-time.After(4 * time.Second):
			t.Fatal("cancelling did not close the repository watcher")
		}
	}
}

func TestWatchIgnoresObjectStorageAndJJLocks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for _, sub := range []string{".jj", filepath.Join("nested", ".git")} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	// Let the setup above reach the file system event log before listening.
	time.Sleep(500 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := session.(WatchingSession).Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		filepath.Join(".git", "objects", "new"),
		filepath.Join(".jj", "lock"),
		filepath.Join("nested", ".git", "index"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-events:
		t.Fatal("a change the app does not read notified the watcher")
	case <-time.After(time.Second):
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitRepositoryEvent(t, events)
}
