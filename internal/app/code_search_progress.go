package app

import (
	"context"
	"runtime"
	"sync/atomic"
)

// codeSearchBuildProgress is what the memory panel can say about an index build
// in progress. The build runs on a background goroutine, so every field is
// atomic. Active is only true while documents are being read and indexed, which
// is the only time the build holds memory of its own.
type codeSearchBuildProgress struct {
	active   atomic.Bool
	done     atomic.Int64
	total    atomic.Int64
	baseline atomic.Uint64
}

type codeSearchBuildProgressKey struct{}

func withCodeSearchBuildProgress(ctx context.Context, progress *codeSearchBuildProgress) context.Context {
	return context.WithValue(ctx, codeSearchBuildProgressKey{}, progress)
}

func codeSearchBuildProgressFrom(ctx context.Context) *codeSearchBuildProgress {
	progress, _ := ctx.Value(codeSearchBuildProgressKey{}).(*codeSearchBuildProgress)
	return progress
}

// begin marks the start of indexing. It records the live heap first, after a
// collection, so the figure shown later is what the build added to it.
func (p *codeSearchBuildProgress) begin(total int) {
	if p == nil {
		return
	}
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	p.baseline.Store(stats.HeapAlloc)
	p.total.Store(int64(total))
	p.done.Store(0)
	p.active.Store(true)
}

func (p *codeSearchBuildProgress) end() {
	if p != nil {
		p.active.Store(false)
	}
}

func (p *codeSearchBuildProgress) advance() {
	if p != nil {
		p.done.Add(1)
	}
}

// building reports whether an index build is holding memory right now.
func (p *codeSearchBuildProgress) building() bool {
	return p != nil && p.active.Load()
}

// held is the live heap beyond what it was when the build began. Other work in
// the tab can move it a little, so the panel calls it an estimate.
func (p *codeSearchBuildProgress) held(liveHeap uint64) uint64 {
	if p == nil {
		return 0
	}
	if baseline := p.baseline.Load(); liveHeap > baseline {
		return liveHeap - baseline
	}
	return 0
}
