package repository

import (
	"context"
	"path/filepath"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// repositoryEventDelay joins the small storm of notifications produced by one
// editor save or Git operation into one refresh request. The polling fallback
// remains in place for filesystems that cannot deliver watcher events.
const repositoryEventDelay = 120 * time.Millisecond

// WatchingSession reports coalesced working-tree and Git-metadata changes.
// Implementations close the returned channel when ctx is cancelled. Watching
// is optional: sessions without it keep the app's timer-based refresh.
type WatchingSession interface {
	Watch(context.Context) (<-chan struct{}, error)
}

// Watch observes both the working tree and the repository's metadata. A linked
// worktree has separate private and common Git directories, so both are watched.
// Changes inside object storage do not request a refresh.
func (s *gitSession) Watch(ctx context.Context) (<-chan struct{}, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.sshClient != nil {
		// A local watcher would observe the GUI machine. SSH sessions already
		// have timer and focus refreshes.
		notifications := make(chan struct{})
		go func() {
			defer safego.Recover()
			defer close(notifications)
			<-ctx.Done()
		}()
		return notifications, nil
	}
	return s.watchLocalRepository(ctx)
}

func cleanWatchPath(path string) string {
	if path == "" {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(absolute)
}

// fsmonitorDaemonDir holds the cookie files Git's built-in file system
// monitor writes for every status query. Watching it would turn each refresh
// into the cause of the next one.
const fsmonitorDaemonDir = "fsmonitor--daemon"

// debounceRepositoryEvents publishes one refresh after a burst of changes. The
// producer closes changes once cancellation has released its directory watches.
func debounceRepositoryEvents(changes <-chan struct{}) <-chan struct{} {
	notifications := make(chan struct{}, 1)
	go func() {
		defer safego.Recover()
		defer close(notifications)
		var timer *time.Timer
		var delayed <-chan time.Time
		for {
			select {
			case _, ok := <-changes:
				if !ok {
					if timer != nil {
						timer.Stop()
					}
					return
				}
				if timer == nil {
					timer = time.NewTimer(repositoryEventDelay)
				} else {
					timer.Reset(repositoryEventDelay)
				}
				delayed = timer.C
			case <-delayed:
				select {
				case notifications <- struct{}{}:
				default:
				}
				delayed = nil
			}
		}
	}()
	return notifications
}
