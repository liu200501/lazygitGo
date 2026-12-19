//go:build !windows && !darwin

package repository

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/fsnotify/fsnotify"
)

func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	watcher, err := fsnotify.NewBufferedWatcher(64)
	if err != nil {
		return nil, err
	}

	paths := s.git.RepoPaths
	worktreeGitDir := cleanWatchPath(paths.WorktreeGitDirPath())
	commonGitDir := cleanWatchPath(paths.RepoGitDirPath())
	var tree *worktreeWatch
	if worktree := cleanWatchPath(paths.WorktreePath()); worktree != "" {
		tree = newWorktreeWatch(worktree, func(path string, entry fs.DirEntry) bool {
			clean := filepath.Clean(path)
			// jj takes locks under .jj on every read; its real changes also reach .git.
			return clean == worktreeGitDir || clean == commonGitDir || entry.Name() == ".git" || entry.Name() == ".jj"
		}, watcher.Add)
		_, err = tree.walk(ctx, []string{worktree})
	}
	if err == nil && worktreeGitDir != "" {
		err = addWatchTree(ctx, watcher, worktreeGitDir, gitMetadataWatchExcluded(worktreeGitDir))
	}
	if err == nil && commonGitDir != "" && commonGitDir != worktreeGitDir {
		err = addWatchTree(ctx, watcher, commonGitDir, gitMetadataWatchExcluded(commonGitDir))
	}
	if err != nil {
		_ = watcher.Close()
		return nil, err
	}

	changes := make(chan struct{}, 1)
	loop := &repositoryWatcher{
		watcher: watcher, tree: tree, changes: changes,
		metadata: []string{worktreeGitDir, commonGitDir},
	}
	go loop.run(ctx)
	return debounceRepositoryEvents(changes), nil
}

// addWatchTree includes existing directories and skips excluded subtrees. New
// directories are added by runRepositoryWatcher as their Create events arrive.
// Checking the context at every entry keeps closing a repository responsive,
// even when its initial walk reaches a large directory tree.
func addWatchTree(
	ctx context.Context,
	watcher *fsnotify.Watcher,
	root string,
	excluded func(string, fs.DirEntry) bool,
) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && path != root && excluded(path, entry) {
			return filepath.SkipDir
		}
		if !entry.IsDir() {
			return nil
		}
		return watcher.Add(path)
	})
}

func gitMetadataWatchExcluded(root string) func(string, fs.DirEntry) bool {
	objects := filepath.Join(root, "objects")
	daemon := filepath.Join(root, fsmonitorDaemonDir)
	return func(path string, entry fs.DirEntry) bool {
		clean := filepath.Clean(path)
		return entry.IsDir() && (clean == objects || clean == daemon)
	}
}

// watchBatchDelay gathers the directories one operation creates, so that Git
// is asked about them together.
const watchBatchDelay = 50 * time.Millisecond

// repositoryWatcher owns watcher after Watch returns. Notification errors only
// lose the immediate path: the app's existing timer remains the fallback.
type repositoryWatcher struct {
	watcher  *fsnotify.Watcher
	tree     *worktreeWatch
	metadata []string // the private and the common Git directory
	changes  chan<- struct{}

	created []string // working-tree directories waiting to be watched
	recheck bool     // whether the skipped ones may be wanted now
}

func (w *repositoryWatcher) run(ctx context.Context) {
	defer safego.Recover()
	defer close(w.changes)
	defer w.watcher.Close()

	events := w.watcher.Events
	errors := w.watcher.Errors
	var batch <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			// Chmod matters too: on filesystems with executable-bit support,
			// it can be the only notification for a change to Git's status.
			if event.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
				w.follow(ctx, event.Name)
			}
			if w.changesRules(event.Name) {
				w.recheck = true
			}
			if batch == nil && (len(w.created) > 0 || w.recheck) {
				batch = time.After(watchBatchDelay)
			}
			w.notify()
		case <-batch:
			batch = nil
			dirs := w.created
			if w.recheck {
				for dir := range w.tree.skipped {
					if info, err := os.Lstat(dir); err == nil && info.IsDir() {
						dirs = append(dirs, dir)
					} else {
						delete(w.tree.skipped, dir)
					}
				}
			}
			w.created, w.recheck = nil, false
			// A file may have been written before its directory was watched.
			if added, _ := w.tree.walk(ctx, dirs); added > 0 {
				w.notify()
			}
		case _, ok := <-errors:
			if !ok {
				errors = nil
			}
		}
	}
}

func (w *repositoryWatcher) notify() {
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

// follow watches a directory created or moved in after the first walk. It is
// subject to the same exclusions, such as the file system monitor's cookies.
func (w *repositoryWatcher) follow(ctx context.Context, path string) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return
	}
	for _, dir := range w.metadata {
		if dir != "" && (path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))) {
			excluded := gitMetadataWatchExcluded(dir)
			if !excluded(path, fs.FileInfoToDirEntry(info)) {
				_ = addWatchTree(ctx, w.watcher, path, excluded)
			}
			return
		}
	}
	if w.tree != nil && !w.tree.excluded(path, fs.FileInfoToDirEntry(info)) {
		w.created = append(w.created, path)
	}
}

// changesRules reports whether a change to path can bring a skipped directory
// into view: a forced add, a checkout or an edited ignore rule.
func (w *repositoryWatcher) changesRules(path string) bool {
	if w.tree == nil || len(w.tree.skipped) == 0 {
		return false
	}
	return filepath.Base(path) == ".gitignore" ||
		path == filepath.Join(w.metadata[0], "index") ||
		path == filepath.Join(w.metadata[1], "info", "exclude")
}
