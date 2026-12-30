package app

import "testing"

// The status bar's figure comes from the system, not the Go runtime.
func TestDarwinFootprintIsRead(t *testing.T) {
	held := privateMemoryOfSelf()
	if held < 1<<20 || held > 1<<40 {
		t.Fatalf("footprint = %d", held)
	}
	const size = 200 << 20
	block := make([]byte, size)
	for i := 0; i < len(block); i += 4096 {
		block[i] = 1
	}
	if grown := privateMemoryOfSelf(); grown < held+size/2 {
		t.Fatalf("footprint went from %d to %d after touching %d bytes", held, grown, size)
	}
	block[0]++
}

// The graphics driver's memory is read from the same measurement and stays
// within the footprint.
func TestDarwinGraphicsMemoryIsApart(t *testing.T) {
	footprint, graphics := selfMemory()
	if footprint == 0 || graphics > footprint {
		t.Fatalf("footprint = %d, graphics = %d", footprint, graphics)
	}
}
