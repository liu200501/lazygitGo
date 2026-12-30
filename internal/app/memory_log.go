package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"strings"
	"time"
)

// Debugging memory use: with LAZYGITGO_MEMLOG=<file> the app appends a line
// every two seconds saying what it holds and what each tab has loaded, and
// writes a heap profile beside the file at each new peak. It names no
// repository or file.
const (
	memoryLogEnv      = "LAZYGITGO_MEMLOG"
	memoryLogEvery    = 2 * time.Second
	memoryLogPeakStep = 50 << 20
)

// startMemoryLog runs until stop is closed. post runs a function on the UI
// thread, where the tabs may be read.
func (s *shell) startMemoryLog(stop <-chan struct{}, post func(func())) {
	name := os.Getenv(memoryLogEnv)
	if name == "" {
		return
	}
	go func() {
		defer recoverBackgroundLog()
		ticker := time.NewTicker(memoryLogEvery)
		defer ticker.Stop()
		var peak uint64
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
			answer := make(chan string, 1)
			post(func() { answer <- s.memoryLogTabs() })
			var tabs string
			select {
			case <-stop:
				return
			case tabs = <-answer:
			}
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			live := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
			metrics.Read(live)
			held := ownPrivateMemory()
			graphics := graphicsDriverMemory()
			charged, buffers := chargedRegions()
			line := fmt.Sprintf("%s held=%dMB graphics=%dMB goheap=%dMB buffers=%dMB inuse=%dMB live=%dMB heap=%dMB idle=%dMB released=%dMB stacks=%dMB goroutines=%d%s\n",
				time.Now().Format("15:04:05"), held>>20, graphics>>20, charged>>20, buffers>>20, stats.HeapInuse>>20, live[0].Value.Uint64()>>20, stats.HeapAlloc>>20,
				(stats.HeapIdle-stats.HeapReleased)>>20, stats.HeapReleased>>20, stats.StackInuse>>20,
				runtime.NumGoroutine(), tabs)
			file, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				continue
			}
			_, _ = file.WriteString(line)
			_ = file.Close()
			if held >= peak+memoryLogPeakStep {
				peak = held
				profile := filepath.Join(filepath.Dir(name), fmt.Sprintf("heap-%dMB.pprof", held>>20))
				if out, err := os.OpenFile(profile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
					_ = pprof.Lookup("heap").WriteTo(out, 0)
					_ = out.Close()
				}
			}
		}
	}()
}

// memoryLogTabs is one short entry for each tab: * marks the one shown.
func (s *shell) memoryLogTabs() string {
	var out strings.Builder
	for i, t := range s.tabs {
		a := t.app
		index, shown := a.code.searchIndex, ""
		if i == s.active {
			shown = "*"
		}
		fmt.Fprintf(&out, " | tab%d%s remote=%t files=%d openFiles=%d indexed=%d indexKB=%d building=%t live=%t",
			i, shown, a.location.IsRemote(), len(a.code.files), len(a.code.documents),
			index.documents, index.bytes>>10, index.busy, index.live != nil || index.remote != nil)
	}
	return out.String()
}
