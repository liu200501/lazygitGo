//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestFlitIndexCacheIdentityUsesCanonicalRepositoryRoot(t *testing.T) {
	cache := t.TempDir()
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("cannot create repository symlink: %v", err)
	}
	first := codeSearchIndexDirectory(cache, root)
	second := codeSearchIndexDirectory(cache, alias)
	if first == "" || first != second {
		t.Fatalf("canonical repository cache directories = %q and %q, want one identity", first, second)
	}
	if strings.HasPrefix(first, root+string(filepath.Separator)) {
		t.Fatalf("index directory %q is inside working tree %q", first, root)
	}
}

func TestCodeSearchIndexBuildsAndRefreshesAutomatically(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\ninfo\n"})
	h.app.code.sidebar = codeSidebarSearch
	h.waitFor(t, "automatic background index build", func() bool {
		return h.app.code.searchIndex.status == flit.StatusReady && !h.app.code.searchIndex.busy
	})
	h.refresh()
	state := h.app.code.searchIndex
	if state.directory == "" || state.documents != 1 || state.bytes <= 0 || state.err != "" {
		t.Fatalf("automatically built index state = %+v", state)
	}
	for _, detail := range []string{"Build index", "Update index", "Delete search index", "Flit", "No local search index"} {
		if h.tester.HasText(detail) {
			t.Fatalf("automatic indexing exposes %q: %q", detail, h.texts())
		}
	}

	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "indexed repository search", func() bool {
		return !h.app.code.searchRunning && h.app.code.searchBackend == flit.BackendFlit
	})
	if len(h.app.code.searchResults) != 1 || h.app.code.searchSubmittedOptions.IndexDirectory != state.directory {
		t.Fatalf("indexed search did not capture its ready index: results=%+v options=%+v", h.app.code.searchResults, h.app.code.searchSubmittedOptions)
	}

	writeCodeTestFile(t, root, "source.txt", "info\nneedle introduced by a later edit\n")
	h.app.invalidateCodeSearchIndex()
	h.waitFor(t, "automatic stale-index rebuild", func() bool {
		current := h.app.code.searchIndex
		return !current.busy && current.status == flit.StatusReady && current.updated.After(state.updated)
	})
	if content, err := os.ReadFile(filepath.Join(root, "source.txt")); err != nil || string(content) != "info\nneedle introduced by a later edit\n" {
		t.Fatalf("automatic indexing changed repository content %q, %v", content, err)
	}
}

// searchLiveIndex searches paths with the workspace's open index.
func searchLiveIndex(t *testing.T, state *codeSearchIndexState, paths []string, o flit.Options) ([]flit.Match, error) {
	t.Helper()
	o.Live, o.IndexDirectory = state.live, state.directory
	matches, _, err := flit.Search(t.Context(), "", paths, o, 20)
	return matches, err
}

func TestRemoteWorkspaceNeverUsesOrCreatesLocalSearchIndex(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "unused-cache")
	a := newApp(fakeOpener{})
	a.pathCache = cache
	a.location.Root = "/srv/repository"
	a.location.Kind = "ssh"
	a.snapshot.Root = "/srv/repository"
	a.code.filesLoaded = true
	a.code.searchIndex = codeSearchIndexState{status: flit.StatusReady, directory: filepath.Join(cache, "index")}
	if got := a.codeSearchIndexDirectory(); got != "" {
		t.Fatalf("remote search captured local index %q", got)
	}
	a.ensureCodeSearchIndex()
	a.invalidateCodeSearchIndex()
	if a.code.searchIndex.busy || a.code.searchIndex.requested {
		t.Fatal("SSH workspace started local index inspection or construction")
	}
	if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SSH workspace created local cache %q: %v", cache, err)
	}
}

func TestCodeSearchQueriesDoNotInvalidateReadyIndex(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\ninfo\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		return h.app.code.searchIndex.status == flit.StatusReady && !h.app.code.searchIndex.busy
	})
	state := h.app.code.searchIndex

	for _, query := range []string{"needle", "info", "not-present"} {
		h.app.code.searchQuery = query
		h.app.beginCodeSearch()
		h.waitFor(t, "indexed query "+query, func() bool {
			return !h.app.code.searchRunning && h.app.code.searchSubmitted == query
		})
		if h.app.code.searchBackend != flit.BackendFlit {
			t.Fatalf("query %q used backend %v instead of its ready index", query, h.app.code.searchBackend)
		}
		current := h.app.code.searchIndex
		if current.busy || current.requested != state.requested || current.token != state.token ||
			!current.updated.Equal(state.updated) || current.directory != state.directory {
			t.Fatalf("query-only edit invalidated its ready index: before=%+v after=%+v", state, current)
		}
		if h.app.code.searchSubmittedOptions.IndexDirectory != state.directory {
			t.Fatalf("query %q did not reuse the ready index", query)
		}
	}
}

func TestCodeSearchWaitsForABusyIndexInsteadOfFailing(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})

	unlock := flit.Lock(h.app.code.searchIndex.directory)
	// Simulate a revalidation holding the shard lock: a ready index is still
	// offered, and the query waits for the lock instead of reporting an error.
	h.app.code.searchIndex.busy = true
	if h.app.codeSearchIndexDirectory() == "" {
		t.Fatal("a ready index that is revalidating was withheld from a new query")
	}
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	time.Sleep(100 * time.Millisecond)
	if !h.app.code.searchRunning {
		t.Fatalf("the query did not wait for the index lock; error %q", h.app.code.searchError)
	}
	unlock()
	h.waitFor(t, "query completed after the index lock was released", func() bool { return !h.app.code.searchRunning })
	if h.app.code.searchError != "" || len(h.app.code.searchResults) != 1 {
		t.Fatalf("results %+v, error %q; want the match", h.app.code.searchResults, h.app.code.searchError)
	}
}

func TestCodeSearchIndexChangesCancelAndCoalesceBuilds(t *testing.T) {
	originalRead := flit.ReadFile
	originalSchedule := scheduleCodeSearchIndexRebuild
	t.Cleanup(func() {
		flit.ReadFile = originalRead
		scheduleCodeSearchIndexRebuild = originalSchedule
	})
	var delays []time.Duration
	var rebuilds []func()
	scheduleCodeSearchIndexRebuild = func(delay time.Duration, run func()) {
		delays = append(delays, delay)
		rebuilds = append(rebuilds, run)
	}
	firstStarted := make(chan struct{})
	firstCanceled := make(chan struct{})
	var mu sync.Mutex
	readCalls := 0
	flit.ReadFile = func(ctx context.Context, filename string) ([]byte, bool) {
		mu.Lock()
		readCalls++
		call := readCalls
		mu.Unlock()
		if call == 1 {
			close(firstStarted)
			<-ctx.Done()
			close(firstCanceled)
			return nil, false
		}
		return originalRead(ctx, filename)
	}
	getReadCalls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return readCalls
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"source.txt": "first needle version\n"})
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the first index build did not start reading files")
	}
	if !h.app.code.searchIndex.busy {
		t.Fatal("the index state does not reflect its in-flight build")
	}

	// A new file version cancels the obsolete read immediately and schedules
	// its replacement instead of starting it inline with the save.
	writeCodeTestFile(t, root, "source.txt", "second needle version\n")
	h.app.invalidateCodeSearchIndex()
	select {
	case <-firstCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("file changes did not cancel the obsolete staging build")
	}
	if len(delays) != 1 || delays[0] != codeSearchIndexRebuildDelay {
		t.Fatalf("rebuild delays = %v, want one %s debounce", delays, codeSearchIndexRebuildDelay)
	}
	if !h.app.code.searchIndex.rebuildScheduled || h.app.code.searchIndex.status != flit.StatusStale {
		t.Fatalf("invalidation left the old index available: %+v", h.app.code.searchIndex)
	}
	h.waitFor(t, "obsolete build retirement", func() bool { return !h.app.code.searchIndex.busy })
	if got := getReadCalls(); got != 1 {
		t.Fatalf("a new build started before its debounce: %d reads", got)
	}
	rebuilds[0]()
	h.updates.waitForUpdate(t)
	h.waitFor(t, "debounced replacement build", func() bool {
		state := h.app.code.searchIndex
		return !state.busy && state.status == flit.StatusReady
	})
	if got := getReadCalls(); got != 2 {
		t.Fatalf("replacement build read files %d times, want once", got-1)
	}

	// Three notifications share one timer. The superseded callbacks cannot
	// start a build even if a test or scheduler fires them later.
	before := len(rebuilds)
	for version := 3; version <= 5; version++ {
		writeCodeTestFile(t, root, "source.txt", fmt.Sprintf("version %d needle\n", version))
		h.app.invalidateCodeSearchIndex()
	}
	if len(rebuilds) != before+3 {
		t.Fatalf("three changes scheduled %d callbacks, want %d", len(rebuilds), before+3)
	}
	rebuilds[before]()
	h.updates.waitForUpdate(t)
	rebuilds[before+1]()
	h.updates.waitForUpdate(t)
	if got := getReadCalls(); got != 2 {
		t.Fatalf("a superseded debounce callback started work: %d reads", got)
	}
	rebuilds[before+2]()
	h.updates.waitForUpdate(t)
	h.waitFor(t, "the coalesced incremental refresh", func() bool {
		state := h.app.code.searchIndex
		return !state.busy && state.status == flit.StatusReady
	})
	if got := getReadCalls(); got != 2 {
		t.Fatalf("coalesced changes caused %d full builds, want zero", got-2)
	}
	live := h.app.code.searchIndex.live
	if live == nil || live.Info().Documents != 1 {
		t.Fatal("expected one overlay entry")
	}
	matches, err := searchLiveIndex(t, &h.app.code.searchIndex, []string{"source.txt"}, flit.Options{Query: "version 5"})
	if err != nil || len(matches) != 1 {
		t.Fatalf("latest version missing: %v, %v", matches, err)
	}
}

func TestCodeSearchIndexPeriodicRefreshRebuildsStaleIndex(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRefresh
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = originalSchedule })
	var intervals []time.Duration
	var refreshes []func()
	scheduleCodeSearchIndexRefresh = func(delay time.Duration, run func()) func() bool {
		intervals = append(intervals, delay)
		refreshes = append(refreshes, run)
		return nil
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})
	// The first build advances the index generation, so its initial timer is
	// superseded by the current generation's timer. Every timer uses the same
	// periodic interval; only the newest callback can affect the live state.
	if len(refreshes) == 0 {
		t.Fatal("periodic refresh was not scheduled")
	}
	for _, interval := range intervals {
		if interval != codeSearchIndexRefreshInterval {
			t.Fatalf("periodic refresh intervals = %v, want %s", intervals, codeSearchIndexRefreshInterval)
		}
	}
	updated := h.app.code.searchIndex.updated
	scheduledBefore := len(intervals)

	// An outside editor rewrites the file; the index does not know yet.
	writeCodeTestFile(t, root, "source.txt", "needle rewritten by another editor\n")

	// Fire the current generation's periodic freshness check the way the
	// 30 second timer would.
	refreshes[len(refreshes)-1]()
	h.updates.waitForUpdate(t)
	h.waitFor(t, "periodic rebuild after the file changed", func() bool {
		current := h.app.code.searchIndex
		return !current.busy && current.status == flit.StatusReady && current.updated.After(updated)
	})
	if len(intervals) <= scheduledBefore || intervals[len(intervals)-1] != codeSearchIndexRefreshInterval {
		t.Fatalf("periodic refresh did not re-arm itself: %v", intervals)
	}
}

func TestCodeSearchIndexUnchangedRefreshDoesNotRepaint(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRefresh
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = originalSchedule })
	var refreshes []func()
	scheduleCodeSearchIndexRefresh = func(_ time.Duration, run func()) func() bool {
		refreshes = append(refreshes, run)
		return nil
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	// Install the observer before starting any background work. The timer
	// also requests a file listing, which publishes on the same UI queue.
	var observing, timerRan, inspectionRan bool
	h.app.updateChanged = func(fn func() bool) {
		h.updates.update(func() {
			busy := h.app.code.searchIndex.busy
			repaint := fn()
			if !observing {
				return
			}
			if !busy && h.app.code.searchIndex.busy {
				timerRan = true
				if repaint {
					t.Error("the periodic timer callback itself requested a repaint")
				}
			}
			if busy && !h.app.code.searchIndex.busy {
				inspectionRan = true
				if repaint {
					t.Error("an unchanged index inspection requested a repaint")
				}
			}
		})
	}
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "unchanged needle\n"})
	h.waitFor(t, "the initial index", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})
	if len(refreshes) == 0 {
		t.Fatal("periodic refresh was not scheduled")
	}
	h.app.workspaceTab = sectionCode
	observing = true
	refreshes[len(refreshes)-1]()
	h.waitFor(t, "the periodic inspection and file list", func() bool {
		return timerRan && inspectionRan && !h.app.code.filesLoading
	})
	observing = false
	if state := h.app.code.searchIndex; state.status != flit.StatusReady || state.busy || state.err != "" {
		t.Fatalf("the unchanged index did not remain ready: %+v", state)
	}
}

func TestCodeSearchIndexPeriodicRefreshPausesForRemoteWorkspaces(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRefresh
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = originalSchedule })
	var intervals []time.Duration
	var refresh func()
	scheduleCodeSearchIndexRefresh = func(delay time.Duration, run func()) func() bool {
		intervals = append(intervals, delay)
		refresh = run
		return nil
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})
	if len(intervals) == 0 || refresh == nil {
		t.Fatalf("periodic refresh was not scheduled: %v", intervals)
	}
	scheduledBefore := len(intervals)

	// While the workspace is remote the local index must not be touched, and
	// the timer must not re-arm itself into a remote session.
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	refresh()
	h.updates.waitForUpdate(t)
	if h.app.code.searchIndex.busy {
		t.Fatal("the periodic check rebuilt the index while the workspace is remote")
	}
	if len(intervals) != scheduledBefore {
		t.Fatalf("the periodic refresh re-armed while remote: %v", intervals)
	}
	if h.app.code.searchIndex.refreshScheduled {
		t.Fatal("the periodic timer slot stayed occupied while remote")
	}

	// Returning to the local workspace re-arms the periodic check.
	h.app.location = workspace.Location{Kind: workspace.Local, Root: h.app.snapshot.Root}
	h.app.ensureCodeSearchIndex()
	if len(intervals) != scheduledBefore+1 || intervals[len(intervals)-1] != codeSearchIndexRefreshInterval {
		t.Fatalf("returning to the local workspace did not re-arm the periodic check: %v", intervals)
	}
	h.waitFor(t, "the re-armed freshness check settles", func() bool {
		return !h.app.code.searchIndex.busy
	})
}

func TestCodeSearchResumeOverridesPendingRebuildDebounce(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRebuild
	t.Cleanup(func() { scheduleCodeSearchIndexRebuild = originalSchedule })
	var pending []func()
	scheduleCodeSearchIndexRebuild = func(_ time.Duration, run func()) {
		pending = append(pending, run)
	}
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})

	h.app.invalidateCodeSearchIndex()
	if len(pending) != 1 || !h.app.code.searchIndex.rebuildScheduled {
		t.Fatal("invalidation did not create a pending rebuild")
	}
	h.app.resumeCodeSearchIndex()
	if !h.app.code.searchIndex.busy || h.app.code.searchIndex.rebuildScheduled {
		t.Fatalf("activation waited for the debounce: %+v", h.app.code.searchIndex)
	}
	h.waitFor(t, "activation-driven freshness check", func() bool {
		return !h.app.code.searchIndex.busy && h.app.code.searchIndex.status == flit.StatusReady
	})
	pending[0]()
	h.updates.waitForUpdate(t)
	if h.app.code.searchIndex.busy {
		t.Fatal("the superseded debounce restarted work after activation")
	}
}

func TestCodeSearchIndexBackgroundBackoffAndImmediateResume(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRefresh
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = originalSchedule })
	var intervals []time.Duration
	var latestRefresh func()
	scheduleCodeSearchIndexRefresh = func(delay time.Duration, run func()) func() bool {
		intervals = append(intervals, delay)
		latestRefresh = run
		return func() bool { return true }
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	active := true
	h.app.code.searchIndexActive = func() bool { return active }
	root := useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})
	if latestRefresh == nil || intervals[len(intervals)-1] != codeSearchIndexRefreshInterval {
		t.Fatalf("active index refresh interval = %v", intervals)
	}
	previous := h.app.code.searchIndex.updated

	// While inactive, a periodic tick only re-arms the slower timer. It does
	// not walk the changed source tree or start a rebuild.
	active = false
	writeCodeTestFile(t, root, "source.txt", "written while the window is inactive\n")
	backgroundTicks := intervals
	latestRefresh()
	h.updates.waitForUpdate(t)
	if !h.app.code.searchIndex.updated.Equal(previous) || h.app.code.searchIndex.busy {
		t.Fatalf("inactive polling inspected or rebuilt the index: %+v", h.app.code.searchIndex)
	}
	if len(intervals) != len(backgroundTicks)+1 || intervals[len(intervals)-1] != codeSearchIndexBackgroundRefreshInterval {
		t.Fatalf("inactive polling did not back off: %v", intervals)
	}
	backgroundTicks = append([]time.Duration(nil), intervals...)

	// Activation revalidates immediately, discovers the outside edit and
	// restores the active interval instead of waiting for the slow timer.
	active = true
	h.app.resumeCodeSearchIndex()
	h.waitFor(t, "immediate index validation after activation", func() bool {
		current := h.app.code.searchIndex
		return !current.busy && current.status == flit.StatusReady && current.updated.After(previous)
	})
	if len(intervals) <= len(backgroundTicks) || intervals[len(intervals)-1] != codeSearchIndexRefreshInterval {
		t.Fatalf("activation did not restore active polling: %v", intervals)
	}
}

func TestCodeSearchIndexPeriodicRefreshQueuesBehindABuild(t *testing.T) {
	originalSchedule := scheduleCodeSearchIndexRefresh
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = originalSchedule })
	var refresh func()
	scheduleCodeSearchIndexRefresh = func(_ time.Duration, run func()) func() bool {
		refresh = run
		return nil
	}

	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.waitFor(t, "automatic background index build", func() bool {
		state := h.app.code.searchIndex
		return state.status == flit.StatusReady && !state.busy
	})
	if refresh == nil {
		t.Fatal("periodic refresh was not scheduled")
	}

	// A build is in flight when the timer fires: the check is queued behind
	// it instead of overlapping a second build.
	h.app.code.searchIndex.busy = true
	refresh()
	h.updates.waitForUpdate(t)
	if !h.app.code.searchIndex.refreshQueued {
		t.Fatal("periodic refresh did not queue behind the in-flight build")
	}
	h.app.code.searchIndex.busy = false
	h.app.code.searchIndex.refreshQueued = false
}
