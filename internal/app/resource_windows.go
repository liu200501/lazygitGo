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
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return hundredNanos(kernel) + hundredNanos(user), memory.Sys - memory.HeapReleased, true
}

func privateMemoryOfSelf() uint64 { return 0 }

func languageServerMemory() uint64 { return 0 }
