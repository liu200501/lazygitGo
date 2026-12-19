package app

import (
	"runtime"
	"runtime/debug"
	"time"
)

// memoryDetails is where the app's memory is, measured at one moment.
type memoryDetails struct {
	At time.Time
	// Held is what the system says the app holds for itself, shared libraries
	// left out: the number the status bar shows, for this process alone.
	Held uint64
	// HeapLive is the Go heap's live data after a collection; HeapIdle is memory
	// the collector has freed that the app has not given back yet.
	HeapLive, HeapIdle, Stacks uint64
	Goroutines                 int
	// IndexBuild is what an index build in this tab holds beyond what the tab
	// held before it began. It is zero when no build is running.
	IndexBuild uint64
	// LanguageServers is what the language servers hold. It is listed in the
	// panel but is not part of Held or the status bar's figure.
	LanguageServers uint64
}

// Other is what is held beyond the Go heap and the thread stacks: the graphics
// stack, the runtime's own tables and cgo allocations.
func (d memoryDetails) Other() uint64 {
	used := d.HeapLive + d.HeapIdle + d.Stacks
	if d.Held <= used {
		return 0
	}
	return d.Held - used
}

// collectMemoryDetails measures the process. It collects garbage first, so the
// live figure describes data that is still reachable, which takes a moment: it
// runs off the UI thread.
func collectMemoryDetails(build *codeSearchBuildProgress) memoryDetails {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	details := memoryDetails{
		At: time.Now(), Held: ownPrivateMemory(),
		HeapLive: stats.HeapAlloc, HeapIdle: stats.HeapIdle - stats.HeapReleased,
		Stacks: stats.StackInuse, Goroutines: runtime.NumGoroutine(),
		LanguageServers: languageServerMemory(),
	}
	if build.building() {
		details.IndexBuild = build.held(stats.HeapAlloc)
	}
	return details
}

// memoryDetailsState is the panel the status bar's readout opens.
type memoryDetailsState struct {
	open    bool
	loading bool
	data    *memoryDetails
	// followPending is set while a timer for the next measurement is waiting.
	followPending bool
}

// openMemoryDetails opens the panel, measuring again unless the last
// measurement is a few seconds old.
func (a *app) openMemoryDetails() {
	a.memoryDetails.open = true
	if a.memoryDetails.data == nil || time.Since(a.memoryDetails.data.At) > memoryDetailsRefresh {
		a.refreshMemoryDetails()
	} else {
		a.followMemoryDetails()
	}
}

// refreshMemoryDetails measures again, off the UI thread.
func (a *app) refreshMemoryDetails() {
	if a.memoryDetails.loading {
		return
	}
	a.memoryDetails.loading = true
	update := a.update
	build := a.code.searchIndex.progress
	go func() {
		defer a.recoverBackground()
		details := collectMemoryDetails(build)
		if update == nil {
			return
		}
		update(func() {
			a.memoryDetails.loading = false
			a.memoryDetails.data = &details
			a.followMemoryDetails()
		})
	}()
}

// returnIdleMemory hands the heap the collector has freed back to the system,
// then measures again.
func (a *app) returnIdleMemory() {
	if a.memoryDetails.loading {
		return
	}
	a.memoryDetails.loading = true
	update := a.update
	build := a.code.searchIndex.progress
	go func() {
		defer a.recoverBackground()
		debug.FreeOSMemory()
		details := collectMemoryDetails(build)
		if update != nil {
			update(func() {
				a.memoryDetails.loading = false
				a.memoryDetails.data = &details
				a.followMemoryDetails()
			})
		}
	}()
}

// ownPrivateMemory is this process's own memory, without shared libraries.
func ownPrivateMemory() uint64 {
	if held := privateMemoryOfSelf(); held > 0 {
		return held
	}
	_, rss, _ := readProcessTree()
	return rss
}

// memoryDetailsRefresh is how often the panel measures again while it is open.
const memoryDetailsRefresh = time.Second

// indexBuilding reports whether this tab is building its code search index.
func (a *app) indexBuilding() bool { return a.code.searchIndex.progress.building() }

// followMemoryDetails measures again a second after each measurement, for as
// long as the panel is open. It stops by itself when the panel closes or the
// readout it hangs from is hidden, and never keeps two timers pending.
func (a *app) followMemoryDetails() {
	state := &a.memoryDetails
	if !state.open || state.followPending || a.update == nil {
		return
	}
	if !a.statusActionVisible("resource-usage") {
		state.open = false
		return
	}
	state.followPending = true
	update := a.update
	time.AfterFunc(memoryDetailsRefresh, func() {
		update(func() {
			state.followPending = false
			if state.open && a.statusActionVisible("resource-usage") {
				a.refreshMemoryDetails()
			} else {
				state.open = false
			}
		})
	})
}
