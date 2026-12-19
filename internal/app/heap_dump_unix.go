//go:build !windows

package app

import (
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sync"
	"syscall"
)

var heapDumpOnce sync.Once

// heapDumpPath is where SIGUSR1 writes the heap profile.
func heapDumpPath() string { return filepath.Join(os.TempDir(), "lazygitgo-heap.pprof") }

// watchHeapDumpSignal writes a heap profile of live data when the process gets
// SIGUSR1 (`kill -USR1 <pid>`), so memory can be examined in a running app
// without a special build. It reads nothing from the repository.
func watchHeapDumpSignal() {
	heapDumpOnce.Do(func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGUSR1)
		go func() {
			for range signals {
				func() {
					defer func() { _ = recover() }()
					runtime.GC()
					file, err := os.OpenFile(heapDumpPath(), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
					if err != nil {
						return
					}
					defer file.Close()
					_ = pprof.Lookup("heap").WriteTo(file, 0)
				}()
			}
		}()
	})
}
