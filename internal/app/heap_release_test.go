package app

import "testing"

// Freed heap goes back at once when there is much of it, and otherwise at a
// quiet moment that follows enough work.
func TestTheHeapIsReleasedOnceQuiet(t *testing.T) {
	var r heapReleaser
	if r.due(10<<20, churnToFree, false) {
		t.Fatal("a busy app gave back a little idle heap")
	}
	if !r.due(10<<20, churnToFree, true) {
		t.Fatal("a quiet app kept what its work left")
	}
	if r.due(10<<20, churnToFree+1<<20, true) {
		t.Fatal("released again with nothing done since")
	}
	if !r.due(idleHeapToFree, churnToFree+1<<20, false) {
		t.Fatal("a lot of idle heap was kept while busy")
	}
}

// Parts read while the total moved are read again, but not for ever.
func TestMemoryPartsAreReadUntilTheTotalHolds(t *testing.T) {
	totals := []uint64{100 << 20, 142 << 20}
	reads := 0
	readSteadily(func() uint64 { return totals[min(reads, 1)] }, func() uint64 {
		reads++
		return totals[1]
	})
	if reads != 2 {
		t.Fatalf("read %d times after the total moved once, want 2", reads)
	}
	reads = 0
	readSteadily(func() uint64 { return 0 }, func() uint64 { reads++; return 100 << 20 })
	if reads != 4 {
		t.Fatalf("read %d times from a total that never holds, want 4", reads)
	}
}
