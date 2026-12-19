//go:build !linux && !windows

package app

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func systemMemoryBytes() uint64 {
	output, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0
	}
	total, _ := strconv.ParseUint(strings.TrimSpace(string(output)), 10, 64)
	return total
}

// readProcessTree on these systems counts this process and the children it has
// finished with, from its own accounting.
func readProcessTree() (cpuSeconds float64, rss uint64, ok bool) {
	var self, children syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &self) != nil || syscall.Getrusage(syscall.RUSAGE_CHILDREN, &children) != nil {
		return 0, 0, false
	}
	seconds := func(t syscall.Timeval) float64 { return float64(t.Sec) + float64(t.Usec)/1e6 }
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return seconds(self.Utime) + seconds(self.Stime) + seconds(children.Utime) + seconds(children.Stime),
		memory.Sys - memory.HeapReleased, true
}

func privateMemoryOfSelf() uint64 { return 0 }

func languageServerMemory() uint64 { return 0 }
