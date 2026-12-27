//go:build windows

package app

import (
	"runtime"
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	length               uint32
	memoryLoad           uint32
	totalPhys            uint64
	availPhys            uint64
	totalPageFile        uint64
	availPageFile        uint64
	totalVirtual         uint64
	availVirtual         uint64
	availExtendedVirtual uint64
}

func systemMemoryBytes() uint64 {
	status := memoryStatusEx{length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return 0
	}
	return status.totalPhys
}

// readProcessTree on Windows counts this process only.
func readProcessTree() (cpuSeconds float64, rss uint64, ok bool) {
	var creation, exit, kernel, user syscall.Filetime
	handle, err := syscall.GetCurrentProcess()
	if err != nil || syscall.GetProcessTimes(handle, &creation, &exit, &kernel, &user) != nil {
		return 0, 0, false
	}
	hundredNanos := func(t syscall.Filetime) float64 {
		return float64(uint64(t.HighDateTime)<<32|uint64(t.LowDateTime)) / 1e7
	}
	held := privateMemoryOfSelf()
	if held == 0 {
		// The system did not answer: what the Go runtime holds.
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		held = memory.Sys - memory.HeapReleased
	}
	return hundredNanos(kernel) + hundredNanos(user), held, true
}

// processMemoryCounters is PROCESS_MEMORY_COUNTERS_EX2. Before Windows 10 22H2
// it ends at privateUsage.
type processMemoryCounters struct {
	size                       uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
	privateUsage               uintptr
	privateWorkingSetSize      uintptr
	sharedCommitUsage          uint64
}

var getProcessMemoryInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// privateMemoryOfSelf is the memory only this process uses, the graphics
// driver's and the system libraries' data in it included: Task Manager's
// Memory column. It is zero when the system does not answer.
func privateMemoryOfSelf() uint64 {
	handle, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0
	}
	return privateMemoryOf(handle)
}

func privateMemoryOf(handle syscall.Handle) uint64 {
	if getProcessMemoryInfo.Find() != nil {
		return 0
	}
	var counters processMemoryCounters
	read := func(size uintptr) bool {
		counters.size = uint32(size)
		ok, _, _ := getProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), size)
		return ok != 0
	}
	if read(unsafe.Sizeof(counters)) {
		return uint64(counters.privateWorkingSetSize)
	}
	if read(unsafe.Offsetof(counters.privateWorkingSetSize)) {
		return uint64(counters.privateUsage)
	}
	return 0
}

func languageServerMemory() uint64 { return 0 }

func readProcessUse(pid int) (processUse, bool) {
	const queryLimitedInformation = 0x1000
	handle, err := syscall.OpenProcess(queryLimitedInformation, false, uint32(pid))
	if err != nil {
		return processUse{}, false
	}
	defer syscall.CloseHandle(handle)
	var creation, exit, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(handle, &creation, &exit, &kernel, &user) != nil {
		return processUse{}, false
	}
	ticks := func(t syscall.Filetime) int64 { return int64(t.HighDateTime)<<32 | int64(t.LowDateTime) }
	return processUse{cpuSeconds: float64(ticks(kernel)+ticks(user)) / 1e7, memory: privateMemoryOf(handle), created: ticks(creation)}, true
}
