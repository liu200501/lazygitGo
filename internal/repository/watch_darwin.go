package repository

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"github.com/FleetingEcho/flit/dirwatch"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// macOS watches with FSEvents. It follows a whole tree without opening it, so
// the size of a repository does not matter; kqueue needs a descriptor for every
// file and runs out on large ones.
func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	paths := s.git.RepoPaths
	watch := &fsWatch{changes: make(chan struct{}, 1)}
	var roots []string
	var err error
	// FSEvents names files by their real paths, so /tmp arrives as /private/tmp.
	// Matching ignores case, as the usual macOS volume does.
	resolve := func(dir string) (string, error) {
		if dir = cleanWatchPath(dir); dir == "" {
			return "", nil
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return "", err
		}
		roots = append(roots, real)
		return strings.ToLower(real), nil
	}
	if watch.worktree, err = resolve(paths.WorktreePath()); err != nil {
		return nil, err
	}
	for _, dir := range []string{paths.WorktreeGitDirPath(), paths.RepoGitDirPath()} {
		real, err := resolve(dir)
		if err != nil {
			return nil, err
		}
		if real != "" {
			watch.metadata = append(watch.metadata, real)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stop, err := dirwatch.Watch(outermostDirs(roots), func(e dirwatch.Event) bool {
		if e.Lost || watch.relevant(e.Path) {
			watch.notify()
			return false
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	go func() {
		defer safego.Recover()
		defer watch.close()
		<-ctx.Done()
		stop()
	}()
	return debounceRepositoryEvents(watch.changes), nil
}

// outermostDirs drops the directories that another one in the list already
// covers, since one stream follows everything below its paths.
func outermostDirs(dirs []string) []string {
	var outer []string
	for i, dir := range dirs {
		covered := false
		for j, other := range dirs {
			if i != j && (strings.HasPrefix(dir, other+"/") || dir == other && j < i) {
				covered = true
				break
			}
		}
		if !covered {
			outer = append(outer, dir)
		}
	}
	return outer
}

type fsWatch struct {
	worktree string
	metadata []string

	mu      sync.Mutex
	closed  bool
	changes chan struct{}
}

func (w *fsWatch) notify() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	select {
	case w.changes <- struct{}{}:
	default:
	}
}

func (w *fsWatch) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	close(w.changes)
}

// relevant reports whether a change at path can alter what the app shows.
func (w *fsWatch) relevant(path string) bool {
	path = strings.ToLower(path)
	// The Git directories come first: they usually lie inside the worktree.
	// A linked worktree's private one lies inside the common one.
	inMetadata := false
	for _, dir := range w.metadata {
		rest, ok := strings.CutPrefix(path, dir)
		if !ok || rest != "" && rest[0] != '/' {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
		if first == "objects" || first == fsmonitorDaemonDir {
			return false
		}
		inMetadata = true
	}
	if inMetadata {
		return true
	}
	if rest, ok := strings.CutPrefix(path, w.worktree+"/"); ok {
		// jj takes locks under .jj on every read; its real changes also reach .git.
		for part := range strings.SplitSeq(rest, "/") {
			if part == ".git" || part == ".jj" {
				return false
			}
		}
	}
	return true
}
