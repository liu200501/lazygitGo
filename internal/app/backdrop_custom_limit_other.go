//go:build !windows

package app

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// limitEffectCheck watches how much memory the process has come to use: a limit
// of the system would be on addresses, of which Go and the graphics drivers
// reserve far more than they use, and macOS does not keep to one.
func limitEffectCheck() error {
	go func() {
		for {
			if mostMemoryUsed() > effectCheckMemory {
				os.Exit(1)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return nil
}

// mostMemoryUsed is the most memory the process has used at any time, in bytes, and
// 0 where that is not known.
func mostMemoryUsed() int64 {
	if runtime.GOOS == "linux" {
		// Its usage would begin with the peak of the process that started this one, so
		// that no effect would pass once the app itself had used more than the limit.
		status, err := os.ReadFile("/proc/self/status")
		if err != nil {
			return 0
		}
		return peakOfStatus(string(status))
	}
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) != nil {
		return 0
	}
	most := int64(usage.Maxrss)
	if runtime.GOOS != "darwin" {
		most <<= 10 // in KiB
	}
	return most
}

// peakOfStatus reads the peak from what Linux says of a process.
func peakOfStatus(status string) int64 {
	_, after, _ := strings.Cut(status, "\nVmHWM:")
	line, _, _ := strings.Cut(after, "\n")
	kib, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "kB")), 10, 64)
	if err != nil {
		return 0
	}
	return kib << 10
}

// holdEffectMarker makes the marker of an effect on screen, locked for as long as
// the file is open.
func holdEffectMarker(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return file, nil
}

// claimEffectMarker renames a marker that no running app holds.
func claimEffectMarker(path, to string) bool {
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil && os.Rename(path, to) == nil
}
