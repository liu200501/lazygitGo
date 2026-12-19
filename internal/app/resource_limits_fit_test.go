package app

import "testing"

func TestMemoryLimitFollowsLiveHeapWithinBounds(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct{ live, ceiling, want int64 }{
		{100 << 20, 16 * gb, gb},
		{442 << 20, 16 * gb, 2*(442<<20) + 512<<20},
		{20 * gb, 16 * gb, 16 * gb},
		{100 << 20, 512 << 20, 512 << 20},
		{100 << 20, 0, gb},
	} {
		if got := memoryLimitFor(c.live, c.ceiling); got != c.want {
			t.Errorf("memoryLimitFor(%d,%d)=%d want %d", c.live, c.ceiling, got, c.want)
		}
	}
}
