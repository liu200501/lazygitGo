package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A downpour looks the part without many more marks for the CPU to lay out, and rain
// short of it stays as it was.
func TestDownpourStaysCheap(t *testing.T) {
	const w = 1440
	marks := func(amount float64) int {
		now := rainMoment{sheet: ui.Rect{W: w, H: 900}, seconds: 30, speed: rainHaste(amount), amount: amount, bounce: defaultRainBounce, look: rippleLookFor(appSettings{})}
		return len(now.layOut(nil))
	}
	if rainPour(heavyRain) != 0 || rainHaste(heavyRain) != 1 || rainPour(maxRainAmount) != 1 {
		t.Error("it pours at the wrong amounts")
	}
	if got := rainCount(w, defaultRainAmount); got != 169 {
		t.Errorf("the usual rain has %d drops", got)
	}
	heavy, most := marks(heavyRain), marks(maxRainAmount)
	if most <= heavy || most > heavy*2 {
		t.Errorf("%d marks in heavy rain, %d in a downpour", heavy, most)
	}
	// The harder it rains, the more of it lands.
	landed := func(amount float64) (count int) {
		now := rainMoment{sheet: ui.Rect{W: w, H: 900}, seconds: 30, speed: rainHaste(amount), amount: amount, bounce: defaultRainBounce, look: rippleLookFor(appSettings{})}
		for _, m := range now.layOut(nil) {
			if m.kind == markLine && m.by > 850 {
				count++
			}
		}
		return count
	}
	if some, more, all := landed(heavyRain), landed(7.5), landed(maxRainAmount); more <= some || all <= more {
		t.Errorf("%d, %d and %d droplets as it rains harder", some, more, all)
	}
	if got := normalizeRainAmount(99); got != maxRainAmount {
		t.Errorf("amount %v", got)
	}
}
