package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

const (
	codeSearchIndexRefreshInterval           = 10 * time.Minute
	codeSearchIndexBackgroundRefreshInterval = 5 * time.Minute
	codeSearchIndexRebuildDelay              = 1500 * time.Millisecond
)

const defaultCodeSearchIndexLimitGiB = flit.DefaultSourceLimit >> 30

// setCodeSearchIndexLimitGiB applies the chosen budget; 0 takes the default.
func setCodeSearchIndexLimitGiB(gib int) {
	if gib <= 0 {
		gib = defaultCodeSearchIndexLimitGiB
	}
	flit.SetSourceLimit(int64(gib) << 30)
}

// scheduleCodeSearchIndexRefresh keeps periodic freshness checks off the UI
// thread. Tests invoke the callback directly.
var scheduleCodeSearchIndexRefresh = func(delay time.Duration, run func()) func() bool {
	timer := safeAfterFunc(delay, run)
	return timer.Stop
}

// scheduleCodeSearchIndexRebuild coalesces file notifications without holding
// up searches. Tests drive this separately from the periodic freshness timer.
var scheduleCodeSearchIndexRebuild = func(delay time.Duration, run func()) {
	safeAfterFunc(delay, run)
}

type codeSearchIndexState struct {
	live             *flit.Live
	remote           *remoteSearchIndex
	compact          bool
	status           flit.Status
	directory        string
	requested        bool
	refreshQueued    bool
	refreshScheduled bool
	rebuildScheduled bool
	rebuildSeq       uint64
	refreshCancel    func() bool
	busy             bool
	// opening is set while a saved index is being loaded and, on this computer,
	// compared with the files, which is not shown as indexing.
	opening    bool
	documents  int
	bytes      int64
	updated    time.Time
	built      time.Duration
	oversized  string
	largeFiles string
	err        string
	token      uint64
	cancel     context.CancelFunc
	// progress is the build in flight, for the memory panel; nil otherwise.
	progress *flit.Progress
}

func codeSearchIndexDirectory(cacheDir, root string) string {
	if cacheDir == "" {
		return ""
	}
	return flit.Directory(filepath.Join(cacheDir, codeSearchCacheDirName), root)
}

// A ready index that is only being revalidated (busy) still answers searches:
// invalidation moves it out of Ready before any rebuild starts.
func (a *app) codeSearchIndexDirectory() string {
	if a.codeIndexHeld() || a.codeSearchIndexStopped() || a.location.IsRemote() ||
		a.code.searchIndex.status != flit.StatusReady || !a.flitCodeSearchEnabled() {
		return ""
	}
	return a.code.searchIndex.directory
}

// codeSearchIndexWillRebuild says an out-of-date index is about to be rebuilt,
// so a search should wait for it instead of being refused.
func (a *app) codeSearchIndexWillRebuild() bool {
	return !a.location.IsRemote() && a.code.searchIndexWanted && a.code.searchIndex.status == flit.StatusStale &&
		!a.codeSearchIndexStopped() && a.flitCodeSearchEnabled() && !a.codeIndexHeld()
}

func (a *app) resetCodeSearchIndex() {
	if l := a.code.searchIndex.live; l != nil {
		l.Stop()
	}
	if a.code.searchIndex.cancel != nil {
		a.code.searchIndex.cancel()
	}
	if a.code.searchIndex.refreshCancel != nil {
		a.code.searchIndex.refreshCancel()
	}
	if remote := a.code.searchIndex.remote; remote != nil {
		// A build may hold it; closing waits, so not on this thread.
		safego.Go(remote.close)
	}
	token := a.code.searchIndex.token + 1
	a.code.searchIndex = codeSearchIndexState{token: token}
	a.code.wholeFiles = nil
}

func (a *app) codeSearchIndexActiveNow() bool {
	if a.code.searchIndexActive != nil {
		return a.code.searchIndexActive()
	}
	return true
}

func (a *app) codeSearchIndexRefreshDelay() time.Duration {
	if !a.codeSearchIndexActiveNow() || a.code.searchIndex.status == flit.StatusUnavailable {
		return codeSearchIndexBackgroundRefreshInterval
	}
	return codeSearchIndexRefreshInterval
}

// resumeCodeSearchIndex immediately revalidates a workspace the user can see
// again, then restores its active polling interval. Inactive tabs do no work.
func (a *app) resumeCodeSearchIndex() {
	if !a.codeSearchIndexActiveNow() || a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	state := &a.code.searchIndex
	if state.refreshCancel != nil {
		state.refreshCancel()
		state.refreshCancel = nil
	}
	state.refreshScheduled = false
	state.requested = false
	// A pending debounce must not delay validation after activation.
	state.rebuildScheduled = false
	state.rebuildSeq++
	a.ensureCodeSearchIndex()
}

// ensureCodeSearchIndex validates and, when necessary, rebuilds the local
// index without blocking rendering. During compaction the old live generation
// continues to serve queries until its replacement has caught up.
func (a *app) ensureCodeSearchIndex() {
	// Indexing starts only once the user has opened the Editor page or asked
	// for a code search, whatever else asks to check the index.
	if !a.code.searchIndexWanted {
		return
	}
	state := &a.code.searchIndex
	if a.location.IsRemote() {
		a.ensureRemoteSearchIndex()
		return
	}
	if a.codeIndexHeld() || a.codeSearchIndexStopped() ||
		a.snapshot.Root == "" || !a.code.filesLoaded || !a.flitCodeSearchEnabled() {
		return
	}
	if state.status == flit.StatusUnavailable {
		// Oversized workspaces never enter the immediate build path again.
		// Occasionally move back to Missing for a stat-only budget recheck;
		// file invalidations still make the workspace retry immediately.
		if state.refreshScheduled {
			return
		}
		state.refreshScheduled = true
		token := state.token
		state.refreshCancel = scheduleCodeSearchIndexRefresh(codeSearchIndexBackgroundRefreshInterval, func() {
			a.updateChanged(func() bool {
				current := &a.code.searchIndex
				if token != current.token || current.status != flit.StatusUnavailable {
					return false
				}
				current.refreshScheduled = false
				current.refreshCancel = nil
				if a.codeSearchIndexActiveNow() {
					current.status = flit.StatusMissing
					current.requested = false
				}
				a.ensureCodeSearchIndex()
				return false
			})
		})
		return
	}
	if state.directory == "" {
		state.directory = codeSearchIndexDirectory(a.pathCache, a.snapshot.Root)
	}
	removeLegacyCodeSearchIndexes(a.pathCache)
	if !state.refreshScheduled {
		state.refreshScheduled = true
		token := state.token
		state.refreshCancel = scheduleCodeSearchIndexRefresh(a.codeSearchIndexRefreshDelay(), func() {
			a.updateChanged(func() bool {
				current := &a.code.searchIndex
				if token != current.token {
					// A newer generation owns the schedule slot now.
					return false
				}
				current.refreshScheduled = false
				current.refreshCancel = nil
				// Free the slot even when the workspace went remote or the
				// root is gone, or periodic checks would never re-arm once the
				// workspace is local again. The next local ensure call re-arms.
				if a.location.IsRemote() || a.snapshot.Root == "" {
					return false
				}
				if a.codeSearchIndexActiveNow() {
					if current.live != nil {
						a.requestCodeFiles()
					}
					current.requested = false
					if current.busy {
						current.refreshQueued = true
					}
				}
				// Active workspaces revalidate now. Inactive ones only re-arm
				// their slower timer; activation or a search validates directly.
				a.ensureCodeSearchIndex()
				return false
			})
		})
	}
	if state.requested || state.busy || state.rebuildScheduled || state.directory == "" || !flit.Supported() {
		return
	}
	state.requested = true
	if state.status != flit.StatusReady {
		state.status = flit.StatusChecking
	}
	state.busy = true
	state.opening = state.status != flit.StatusReady && !state.compact && savedCodeSearchIndex(state.directory)
	opening := state.opening
	state.err = ""
	state.token++
	token, root := state.token, a.snapshot.Root
	// The scheduling closure captured the previous generation: let this one
	// replace it without leaving a stale timer able to retire the new request.
	state.refreshScheduled = false
	directory, paths := state.directory, append([]string(nil), a.code.files...)
	whole := a.codeFilesPartial()
	skipNames := !a.settings.SmartSearchSkipDisabled
	excluded := a.searchExclusions()
	parent := a.repositoryWork.Context()
	compact := state.compact
	state.compact = false
	ctx, cancel := context.WithCancel(parent)
	state.cancel = cancel
	progress := &flit.Progress{}
	state.progress = progress
	largeLimit := largeLimitBytes(a.settings.FlitLargeFileGiB)
	go func() {
		defer a.recoverBackground()
		if opening && !usableCodeSearchIndex(directory, root, excluded) {
			// Flit is about to build it again, which is shown.
			a.updateChanged(func() bool {
				current := &a.code.searchIndex
				if token != current.token {
					return false
				}
				current.opening = false
				return a.workspaceTab == sectionCode
			})
		}
		if whole {
			var err error
			if paths, err = listWholeFolder(ctx, root, excluded, skipNames, wholeFolderLimit); err != nil && ctx.Err() == nil {
				a.wholeFolderFailed(token, err)
				return
			}
		}
		live, info, rebuilt, err := flit.Open(parent, ctx, directory, root, paths, flit.OpenOptions{
			Excluded: excluded, LargeLimit: largeLimit, Rebuild: compact, Progress: progress,
		})
		a.updateChanged(func() bool {
			current := &a.code.searchIndex
			if live != nil && (token != current.token || root != a.snapshot.Root || ctx.Err() != nil) {
				live.Close()
			}
			if token != current.token || root != a.snapshot.Root {
				return false
			}
			current.busy = false
			current.opening = false
			current.cancel = nil
			current.progress = nil
			if ctx.Err() != nil {
				current.requested = false
				current.refreshQueued = false
				// A newer file notification normally owns a debounce timer. If
				// cancellation came from elsewhere, respect that gate as well.
				a.ensureCodeSearchIndex()
				return false
			}
			if live != nil {
				if old := current.live; old != nil {
					old.ReplaceWith(live)
				}
				current.live = live
				if whole {
					// New files are found by the next check: walking all of it
					// after each search would take too long.
					a.code.wholeFiles = paths
				} else {
					if !slices.Equal(paths, a.code.files) {
						live.SetPaths(slices.Clone(a.code.files))
					}
					live.ListFiles = localCodeFileList(root, a.editorOnlyWorkspace())
				}
				go a.runLiveFlit(live)
			} else if compact && current.live != nil && info.Status != flit.StatusUnavailable {
				info = current.live.Info()
			} else if current.live != nil {
				current.live.Stop()
				current.live = nil
			}
			previous := *current
			current.status = info.Status
			current.documents = info.Documents
			current.bytes = info.Bytes
			current.updated = info.Updated
			current.built = info.Built
			current.oversized = codeSearchLargeFileNames(info.Skipped)
			current.largeFiles = codeSearchLargeFileNames(info.Large)
			current.err = safeError(err)
			visibleChanged := previous.status != current.status || previous.documents != current.documents ||
				previous.bytes != current.bytes || previous.updated != current.updated || previous.err != current.err
			queued := current.refreshQueued
			current.refreshQueued = false
			if queued {
				current.requested = false
			}
			a.ensureCodeSearchIndex()
			if (rebuilt || (info.Status == flit.StatusReady && a.code.searchNotice != "" && a.code.searchBuffersOnly)) && a.code.searchSubmitted != "" && !a.code.searchReplaceRunning {
				a.beginCodeSearch()
			}
			return visibleChanged && a.workspaceTab == sectionCode
		})
	}()
}

// savedCodeSearchIndex says directory holds an index of an earlier run.
func savedCodeSearchIndex(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, flit.ManifestFile))
	return err == nil && info.Mode().IsRegular()
}

// usableCodeSearchIndex says Flit can bring the saved index up to date, reading
// only the files that changed, rather than build it again.
func usableCodeSearchIndex(directory, root string, excluded []string) bool {
	manifest, err := flit.LoadManifest(directory)
	if err != nil || manifest.Version != flit.ManifestVersion || manifest.Files == nil {
		return false
	}
	resolved, err := flit.ResolveRoot(root)
	return err == nil && manifest.Root == resolved &&
		slices.Equal(manifest.ExcludedDirectories, flit.NormalizeExcludedDirectories(excluded))
}

// codeSearchLargeFileNames is one line for each file, with its size.
func codeSearchLargeFileNames(files []flit.LargeFile) string {
	lines := make([]string, len(files))
	for i, file := range files {
		lines[i] = file.Name + " (" + formatRemoteTransferBytes(file.Size) + ")"
		if file.Indexing {
			lines[i] += " …"
		}
	}
	return strings.Join(lines, "\n")
}

// invalidateCodeSearchIndex marks the old generation unusable immediately.
// A burst of changes cancels obsolete staging work and shares one delayed
// rebuild; searches are refused until the
// new build finishes rather than answered from the old one.
func (a *app) invalidateCodeSearchIndex() {
	if a.codeIndexHeld() || a.codeSearchIndexStopped() || a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	state := &a.code.searchIndex
	if state.status != flit.StatusMissing {
		state.status = flit.StatusStale
	}
	state.requested = false
	state.refreshQueued = false
	if state.cancel != nil {
		state.cancel()
	}
	state.rebuildScheduled = true
	state.rebuildSeq++
	sequence, token := state.rebuildSeq, state.token
	scheduleCodeSearchIndexRebuild(codeSearchIndexRebuildDelay, func() {
		a.updateChanged(func() bool {
			current := &a.code.searchIndex
			if token != current.token || sequence != current.rebuildSeq {
				return false
			}
			current.rebuildScheduled = false
			if a.location.IsRemote() || a.snapshot.Root == "" || !a.codeSearchIndexActiveNow() {
				return false
			}
			current.requested = false
			a.ensureCodeSearchIndex()
			return a.workspaceTab == sectionCode
		})
	})
}

// holdFirstCodeSearchIndex leaves a folder that has no index yet without one
// until the user starts it, as when they stopped it: the index icon turns red
// and stays so across restarts. An existing index keeps itself current.
func (a *app) holdFirstCodeSearchIndex() {
	if a.location.IsRemote() || a.snapshot.Root == "" {
		return
	}
	if directory := codeSearchIndexDirectory(a.pathCache, a.snapshot.Root); directory != "" {
		if _, err := flit.LoadManifest(directory); err == nil {
			return
		}
	}
	a.stopCodeSearchIndex()
}

var legacyIndexCleanups sync.Map

// removeLegacyCodeSearchIndexes deletes, once per session, the indexes an
// earlier version left in its own folder. Nothing reads them: the new engine
// builds its own beside them as the Code page is used.
func removeLegacyCodeSearchIndexes(cacheDir string) {
	if cacheDir == "" {
		return
	}
	if _, done := legacyIndexCleanups.LoadOrStore(cacheDir, true); done {
		return
	}
	cacheCleanupAsync(func() {
		_ = os.RemoveAll(filepath.Join(cacheDir, legacyCodeSearchCacheDirName))
	})
}
