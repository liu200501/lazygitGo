package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// What is nearer is larger and faster in every layer, and only a few are close by, for
// them not to hide what is written.
func TestRainAndSnowFallInThreeDepths(t *testing.T) {
	var layers [3]int
	for i := range 4000 {
		near, speed := snowflake(i)
		layers[near.layer]++
		if look := snowDepths[near.layer]; near.in < 0 || near.in > 1 || speed < look.speed[0] || speed > look.speed[1] {
			t.Fatalf("flake %d at %+v falls at %v", i, near, speed)
		}
	}
	if layers[0] < layers[1] || layers[1] < 5*layers[2] || layers[2] == 0 {
		t.Errorf("flakes from far to near: %v", layers)
	}
	for at := 1; at < 3; at++ {
		far, near := snowDepths[at-1], snowDepths[at]
		if near.size[0] <= far.size[1] || near.speed[0] <= far.speed[1] || near.swing[0] <= far.swing[1] {
			t.Errorf("snow of depth %d does not stand out from what is behind it", at)
		}
		if far, near := rainDepths[at-1], rainDepths[at]; near.length[0] <= far.length[1] || near.speed[0] <= far.speed[1] || near.width[0] <= far.width[1] {
			t.Errorf("rain of depth %d does not stand out from what is behind it", at)
		}
	}

	// The far drops land further up the floor, and none that is close by lands.
	sheet := ui.Rect{W: 1280, H: 800}
	now := rainMoment{sheet: sheet, speed: 1, amount: defaultRainAmount, bounce: defaultRainBounce, look: rippleLookFor(appSettings{})}
	blurred, high := 0, 0
	for now.seconds = 20; now.seconds < 30; now.seconds += 0.1 {
		for _, m := range now.layOut(nil) {
			if m.kind == markBlur {
				blurred++
			}
			if m.kind == markRipple && m.ay < sheet.H-9 {
				high++
			}
		}
	}
	if blurred == 0 || high == 0 {
		t.Errorf("%d drops close by, %d ripples far off", blurred, high)
	}
}

// So do petals and lanterns, and a nearer star is larger, brighter and faster.
func TestOtherEffectsHaveDepth(t *testing.T) {
	for at := 1; at < 3; at++ {
		if far, near := petalDepths[at-1], petalDepths[at]; near.size[0] <= far.size[1] || near.speed[0] <= far.speed[1] || near.gust[0] <= far.gust[1] {
			t.Errorf("petals of depth %d do not stand out from what is behind them", at)
		}
		if far, near := lanternDepths[at-1], lanternDepths[at]; near.size[0] <= far.size[1] || near.pace[0] <= far.pace[1] || near.wind[0] <= far.wind[1] {
			t.Errorf("lanterns of depth %d do not stand out from what is behind them", at)
		}
	}
	for i := 1; i < len(spaceStars); i++ {
		a, b := &spaceStars[i-1], &spaceStars[i]
		if a.size > b.size {
			a, b = b, a
		}
		if a.size < b.size && (a.speed > b.speed || a.alpha > b.alpha) {
			t.Fatalf("a smaller star is faster or brighter: %+v, %+v", *a, *b)
		}
	}

	// The stars of a shell that fly toward the eye spread wider than those that fly away.
	round, toward, back := fireworkFlower{stars: 120}, 0, 0
	for i := range round.stars {
		dx, dy, dz := round.way(i, 1, 0.3, 0.95, 0)
		if long := dx*dx + dy*dy + dz*dz; long < 0.9 || long > 1.1 {
			t.Fatalf("star %d flies %v far", i, long)
		}
		if dz > 0 {
			toward++
		} else {
			back++
		}
	}
	if toward < 40 || back < 40 {
		t.Errorf("%d stars fly toward the eye and %d away", toward, back)
	}
}

// With MYGO_SHOTS it writes pictures of both, as a GPU draws them.
func TestRainAndSnowScreenshots(t *testing.T) {
	shots := os.Getenv("MYGO_SHOTS")
	if shots == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	// The Tester draws what a GPU would.
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	for _, effect := range []string{"snow", "rain"} {
		a, tt, _ := newScreenshotHarness(t, true)
		a.settings.BackdropInLight = true
		for _, dark := range []bool{true, false} {
			tt.SetDark(dark)
			a.settings.BackdropEffect = effect
			a.settingsChanged()
			redraw()
			for range 400 {
				tt.Advance(time.Second / 10)
			}
			name := "depth-new-" + effect
			if !dark {
				name += "-light"
			}
			saveScreenshot(t, shots, name, tt)
		}
	}
}
