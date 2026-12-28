package lanterns

import (
	"math"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

func TestLanternsRiseTheChosenWay(t *testing.T) {
	kept := Way
	t.Cleanup(func() { Way = kept })
	for way, sign := range map[string]float64{"": 0, "up": 0, "up-right": 1, "up-left": -1} {
		if Way = way; leanOf(100, 0)*sign < 0 || (leanOf(100, 0) == 0) != (sign == 0) {
			t.Errorf("%q leans %v", way, leanOf(100, 0))
		}
	}
	Way = "random"
	left, right := false, false
	for setsOut := range 2000 {
		lean, next := leanOf(float64(setsOut), 0), leanOf(float64(setsOut)+1, 0)
		left, right = left || lean < -0.3, right || lean > 0.3
		if math.Abs(next-lean) > 0.12 {
			t.Fatalf("the wind turns from %v to %v in a second", lean, next)
		}
	}
	if !left || !right {
		t.Error("at random they rise to one side alone")
	}
	for _, way := range []string{"up-right", "up-left", "random"} {
		Way = way
		if n := len(rising(&draw.Canvas{W: 1280, H: 800, Time: 400, Amount: 1})); n < 30 {
			t.Errorf("%d lanterns rise %s", n, way)
		}
	}
}

// A nearer layer stands out from what is behind it.
func TestLanternsHaveDepth(t *testing.T) {
	for i := 1; i < len(depths); i++ {
		if far, near := depths[i-1], depths[i]; near.size[0] <= far.size[1] || near.pace[0] <= far.pace[1] || near.wind[0] <= far.wind[1] {
			t.Errorf("lanterns of depth %d do not stand out from what is behind them", i)
		}
	}
}

// They rise one after the other, all from the foot.
func TestLanternsComeFromTheFoot(t *testing.T) {
	last := 0
	for step := range 200 {
		c := &draw.Canvas{W: 1280, H: 800, Time: float64(step+1) / 10, Amount: 1}
		all := rising(c)
		if len(all) > last+2 {
			t.Fatalf("%d lanterns set out at once at %.1f", len(all)-last, c.Time)
		}
		last = len(all)
		for _, l := range all {
			if rose := c.H - l.y; rose > c.Time*30 {
				t.Fatalf("a lantern is %.0f up at %.1f seconds", rose, c.Time)
			}
		}
	}
	if last < 5 {
		t.Errorf("only %d lanterns after 20 seconds", last)
	}
	if n := len(rising(&draw.Canvas{W: 1280, H: 800, Amount: 1, Resting: true})); n < 60 {
		t.Errorf("%d lanterns are in a sky that rests", n)
	}
}
