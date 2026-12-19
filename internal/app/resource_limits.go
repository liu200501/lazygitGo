package app

import (
	"runtime"
	"runtime/debug"
	"sync/atomic"
)

// The app never takes the whole machine. It runs its own threads on at most
// half of the cores, keeps its heap within half of the memory, and runs at a
// lower priority (which the git processes it starts inherit), so another
// program, or the desktop itself, always has room to answer.
const (
	resourceCPUShare    = 0.5
	resourceMemoryShare = 0.5
	// A desktop app benefits from returning transient allocation spikes sooner
	// than the runtime's default 100% heap-growth target, even when the machine
	// has ample memory. Fifty keeps the trade-off moderate for large Git reads.
	resourceGCPercent = 50
)

// resourceLimitFor is how many threads may run Go code and how large the Go
// heap may grow before the collector works harder, for a machine with cpus
// cores and total bytes of memory. total 0 means unknown: no memory limit.
func resourceLimitFor(cpus int, total uint64) (procs int, memory int64) {
	procs = max(1, int(float64(cpus)*resourceCPUShare))
	// One core stays a single thread; two cores keep both, as one thread alone
	// would starve the window's own drawing.
	if cpus == 2 {
		procs = 2
	}
	if total > 0 {
		memory = int64(float64(total) * resourceMemoryShare)
	}
	return procs, memory
}

// applyResourceLimits puts the limits in place. It runs once at start.
func applyResourceLimits() {
	procs, memory := resourceLimitFor(runtime.NumCPU(), systemMemoryBytes())
	if procs < runtime.GOMAXPROCS(0) {
		runtime.GOMAXPROCS(procs)
	}
	if memory > 0 {
		debug.SetMemoryLimit(memory)
		memoryCeiling.Store(memory)
	}
	debug.SetGCPercent(resourceGCPercent)
	lowerProcessPriority()
	watchHeapDumpSignal()
}

// memoryCeiling is the most the heap may use: half of the machine's memory.
var memoryCeiling atomic.Int64

// memoryLimitFloor is the least the soft limit is ever set to, so a small heap
// is never collected in a tight loop.
const memoryLimitFloor = 1 << 30

// memoryLimitFor is the soft limit that follows the live heap: twice the live
// data and room to spare, never below the floor and never above the ceiling.
// It keeps a spike from sitting in memory long after it is garbage, while
// leaving the collector plenty of room, so it never thrashes.
func memoryLimitFor(live, ceiling int64) int64 {
	limit := max(2*live+(512<<20), memoryLimitFloor)
	if ceiling > 0 && limit > ceiling {
		limit = ceiling
	}
	return limit
}

// fitMemoryLimit sets the soft limit from the live heap.
func fitMemoryLimit(live int64) {
	ceiling := memoryCeiling.Load()
	if ceiling <= 0 {
		return
	}
	debug.SetMemoryLimit(memoryLimitFor(live, ceiling))
}
