package app

import (
	"context"
	"runtime"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// repositoryWatchRetryDelay is how long a failed watch is left alone. Setting
// one up can walk the whole tree, so a focus change must not repeat it at once.
// Polling keeps the repository current meanwhile.
const repositoryWatchRetryDelay = 10 * time.Minute

func (a *app) foregroundRepositoryWatcher() repository.WatchingSession {
	if time.Now().Before(a.repositoryWatchRetryAt) {
		return nil
	}
	if a.state != stateReady || a.location.IsRemote() ||
		a.repositoryWatchActive != nil && !a.repositoryWatchActive() {
		return nil
	}
	watched, _ := a.session.(repository.WatchingSession)
	return watched
}

// syncRepositoryWatch connects the foreground local repository's notifications
// to the same quiet refresh used by focus changes and the timer. Polling still
// keeps the repository current when watching fails, which is said once.
func (a *app) syncRepositoryWatch() {
	watched := a.foregroundRepositoryWatcher()
	if watched == nil {
		a.stopRepositoryWatch()
		return
	}
	if a.cancelRepositoryWatch != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	// Register cancellation before starting any filesystem work. In particular,
	// closing a page while a large tree is being walked must stop that walk.
	a.cancelRepositoryWatch = cancel
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		events, err := watched.Watch(ctx)
		if err != nil {
			a.updateChanged(func() bool {
				// A cancelled setup did not fail: the page left the foreground
				// or changed repository while it ran.
				if ctx.Err() != nil {
					return false
				}
				a.repositoryWatchRetryAt = time.Now().Add(repositoryWatchRetryDelay)
				a.stopRepositoryWatch()
				return a.warnRepositoryWatchFailed()
			})
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-events:
				if !ok {
					return
				}
				a.updateChanged(func() bool {
					if ctx.Err() != nil || generation != a.generation {
						return false
					}
					// A shell refreshes only its visible, focused page. The
					// existing focus/tab hooks catch everything else up.
					if a.externalRefresh != nil {
						a.externalRefresh()
						return false
					}
					a.requestQuietRefresh()
					// The notification starts a read but changes no pixels. Its
					// result repaints only if the repository actually changed.
					return false
				})
			}
		}
	}()
}

// warnRepositoryWatchFailed tells the user, once for each repository, that
// outside changes will be slower to appear. It reports whether it said so.
func (a *app) warnRepositoryWatchFailed() bool {
	if a.repositoryWatchWarnedRoot == a.snapshot.Root {
		return false
	}
	a.repositoryWatchWarnedRoot = a.snapshot.Root
	a.notifyTranslated("info", "Live updates are off", repositoryWatchAdvice(runtime.GOOS))
	return true
}

// repositoryWatchAdvice says how changes still arrive without a watch. Linux
// most often fails on its limit of watched directories, which can be raised.
func repositoryWatchAdvice(goos string) string {
	if goos == "linux" {
		return "Changes made in other apps appear every 10 seconds, or when you press F5. Raising fs.inotify.max_user_watches may restore live updates."
	}
	return "Changes made in other apps appear every 10 seconds, or when you press F5."
}

// stopRepositoryWatch releases OS watchers before a tab is closed or its
// repository is replaced. Cancelling is idempotent, so every shutdown path can
// call it without coordinating with the watch goroutine.
func (a *app) stopRepositoryWatch() {
	if a.cancelRepositoryWatch != nil {
		a.cancelRepositoryWatch()
		a.cancelRepositoryWatch = nil
	}
}
