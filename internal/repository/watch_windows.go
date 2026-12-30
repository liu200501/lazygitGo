//go:build windows

package repository

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"fmt"

	"github.com/FleetingEcho/flit/dirwatch"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// Windows can watch a whole subtree with a single buffer. Register the worktree
// and its Git directories independently: linked worktrees can keep their refs
// outside the working tree, and a Git directory can be a junction.
func (s *gitSession) watchLocalRepository(ctx context.Context) (<-chan struct{}, error) {
	paths := s.git.RepoPaths
	if distro, dir, ok := WSLLocation(paths.WorktreePath()); ok {
		return watchWSLRepository(ctx, distro, dir)
	}
	worktree := cleanWatchPath(paths.WorktreePath())
	gitDir := cleanWatchPath(paths.WorktreeGitDirPath())
	commonDir := cleanWatchPath(paths.RepoGitDirPath())
	changes := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(ctx)
	var readers sync.WaitGroup
	add := func(root string, relevant func(string) bool) error {
		if root == "" {
			return nil
		}
		ready := make(chan error, 1)
		readers.Go(func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					safego.Report(recovered)
					select {
					case ready <- fmt.Errorf("directory watch panic: %v", recovered):
					default:
					}
				}
			}()
			readDirectoryTree(ctx, root, relevant, changes, ready)
		})
		return <-ready // the first read must be armed before Watch returns
	}

	var metadata, excluded []string
	for _, dir := range []string{gitDir, commonDir} {
		if dir != "" {
			metadata = append(metadata, strings.ToLower(dir))
			excluded = append(excluded, strings.ToLower(filepath.Join(dir, "objects")),
				strings.ToLower(filepath.Join(dir, fsmonitorDaemonDir)))
		}
	}
	outside := func(path string, dirs []string) bool {
		for _, dir := range dirs {
			if path == dir || strings.HasPrefix(path, dir+`\`) {
				return false
			}
		}
		return true
	}
	workingChange := func(name string) bool {
		// jj takes locks under .jj on every read; its real changes also reach .git.
		return !strings.Contains(`\`+strings.ToLower(name), `\.git\`) &&
			!strings.Contains(`\`+strings.ToLower(name), `\.jj\`) &&
			outside(strings.ToLower(filepath.Join(worktree, name)), metadata)
	}
	metadataChange := func(dir string) func(string) bool {
		return func(name string) bool { return outside(strings.ToLower(filepath.Join(dir, name)), excluded) }
	}

	err := add(worktree, workingChange)
	if err == nil {
		err = add(gitDir, metadataChange(gitDir))
	}
	if err == nil && !strings.EqualFold(commonDir, gitDir) {
		err = add(commonDir, metadataChange(commonDir))
	}
	if err != nil {
		cancel()
		readers.Wait()
		return nil, err
	}
	go func() {
		defer safego.Recover()
		readers.Wait()
		cancel()
		close(changes)
	}()
	return debounceRepositoryEvents(changes), nil
}

func readDirectoryTree(ctx context.Context, root string, relevant func(string) bool, changes chan<- struct{}, ready chan<- error) {
	_ = dirwatch.Read(ctx, root, ready, func(batch []byte) {
		// An empty batch lost its names, so it warrants a quiet refresh.
		if len(batch) == 0 || hasRepositoryChange(batch, relevant) {
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	})
}

// A record that is incomplete is handled like an overflow.
func hasRepositoryChange(batch []byte, relevant func(string) bool) bool {
	found := false
	complete := dirwatch.EachChange(batch, func(_ uint32, name string) bool {
		found = relevant(name)
		return !found
	})
	return found || !complete
}
