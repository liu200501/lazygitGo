package app

import (
	"runtime"
	"time"

	"github.com/FleetingEcho/flit"
)

// memoryDetails is where the app's memory is, measured at one moment.
type memoryDetails struct {
	At time.Time
	// Held is what the status bar shows: the process's memory without the
	// graphics driver's part.
	Held uint64
	// GoHeap is what the system charges the app for the Go heap.
	GoHeap uint64
	// WindowBuffers is the pictures of the window, and GraphicsDriver what the
	// system's graphics driver holds for it, on Windows of the graphics card's
	// memory. Elsewhere than on macOS and Windows both are zero.
	WindowBuffers, GraphicsDriver uint64
	Goroutines                    int
	// IndexBuild is what an index build in this tab holds beyond what the tab
	// held before it began. It is zero when no build is running.
	IndexBuild uint64
	// LanguageServers is what the language servers hold. It is listed in the
	// panel but is not part of Held or Total.
	LanguageServers uint64
	// Terminals is what runs in the terminals, nil without any. It is not part
	// of Held or Total either.
	Terminals *terminalsLoad
}

// Total is all the system counts for this process.
func (d memoryDetails) Total() uint64 { return d.Held + d.GraphicsDriver }

// GPU is what is held to draw the window.
func (d memoryDetails) GPU() uint64 { return d.WindowBuffers + d.GraphicsDriver }

// Other is what is neither the Go heap, the window nor the driver: system
// libraries and their data.
func (d memoryDetails) Other() uint64 {
	total := d.Total()
	return total - min(total, d.GoHeap+d.WindowBuffers+d.GraphicsDriver)
}

// collectMemoryDetails measures the process, off the UI thread.
func collectMemoryDetails(build *flit.Progress) memoryDetails {
	// What an index build holds is read from the live heap, which needs the
	// garbage collected first.
	if build.Building() {
		runtime.GC()
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	// Drawing allocates and frees the window's buffers in the middle of a
	// measurement, so the parts are read again until the total held still.
	var goHeap, buffers, held, driver uint64
	readSteadily(func() uint64 { return privateMemoryOfSelf() + graphicsDriverMemory() }, func() uint64 {
		goHeap, buffers = chargedRegions()
		held, driver = ownPrivateMemory(), graphicsDriverMemory()
		return held + driver
	})
	if goHeap == 0 {
		// The system does not tell the heap apart: the runtime's own count.
		goHeap = min(stats.HeapSys-stats.HeapReleased, held)
	}
	details := memoryDetails{
		At: time.Now(), Held: held,
		GoHeap:        goHeap,
		WindowBuffers: buffers, GraphicsDriver: driver,
		Goroutines:      runtime.NumGoroutine(),
		LanguageServers: languageServerMemory(),
	}
	if build.Building() {
		details.IndexBuild = build.Held(stats.HeapAlloc)
	}
	return details
}

// steadyWithin is how much the total may move during a measurement for its
// parts to be taken as belonging together.
const steadyWithin = 4 << 20

// readSteadily reads the parts, which returns the total as of after them, until
// that total is what it was before. It gives up after a few tries: the next
// measurement is a second away.
func readSteadily(total, parts func() uint64) {
	for range 4 {
		before := total()
		after := parts()
		if max(before, after)-min(before, after) <= steadyWithin {
			return
		}
	}
}

// memoryDetailsState is the panel the status bar's readout opens.
type memoryDetailsState struct {
	open bool
	// terminals is the dialog with all terminals, over the panel.
	terminals bool
	loading   bool
	data      *memoryDetails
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
	var shells []terminalShell
	if a.terminalShells != nil {
		shells = a.terminalShells()
	}
	var before *terminalsLoad
	if data := a.memoryDetails.data; data != nil {
		before = data.Terminals
	}
	go func() {
		defer a.recoverBackground()
		details := collectMemoryDetails(build)
		details.Terminals = measureTerminals(shells, before, time.Now())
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
func (a *app) indexBuilding() bool { return a.code.searchIndex.progress.Building() }

// followMemoryDetails measures again a while after each measurement, for as
// long as the panel is open. It stops by itself when the panel closes or the
// readout it hangs from is hidden, and never keeps two timers pending.
func (a *app) followMemoryDetails() {
	state := &a.memoryDetails
	if !state.open || state.followPending || a.update == nil {
		return
	}
	shown := func() bool { return a.statusActionVisible("resource-usage") || a.cardUsageShown() }
	if !shown() {
		state.open, state.terminals = false, false
		return
	}
	state.followPending = true
	update := a.update
	safeAfterFunc(memoryDetailsRefresh, func() {
		update(func() {
			state.followPending = false
			if state.open && shown() {
				a.refreshMemoryDetails()
			} else {
				state.open, state.terminals = false, false
			}
		})
	})
}
