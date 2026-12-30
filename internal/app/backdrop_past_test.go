package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// More snow or rain comes from above the window, and less of it lands first: what is in
// the air stays as it is, whether it comes to storm or not.
func TestMoreSnowAndRainComeFromAbove(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	const frame = 1.0 / 30
	type at struct{ x, y float64 }
	wind := 12.0
	snow := func() func(amount float64) []at {
		pace, seconds := &effectPace{}, 0.0
		return func(amount float64) (seen []at) {
			seconds += frame
			choice := *sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"snow": {Amount: amount, Wind: &wind}}}, "snow")
			choice.stormsAt(pace.ease(1, seconds, choice.storm, stormRises))
			pace.follow(1, seconds, choice.speed, 0)
			now := sceneMoment{choice: choice, sheet: sheet, seconds: seconds, ahead: pace.ahead, sway: pace.sway, pace: pace}
			for _, m := range layOutSnow(now, nil) {
				if m.kind == spriteFlake {
					seen = append(seen, at{float64(m.x), float64(m.y)})
				}
			}
			return seen
		}
	}
	rain := func() func(amount float64) []at {
		pace, seconds := &effectPace{}, 0.0
		return func(amount float64) (seen []at) {
			seconds += frame
			now := rainMoment{sheet: sheet, seconds: seconds, amount: amount, bounce: 1, slant: 0.2, look: rippleLookFor(appSettings{}), pace: pace}
			now.speed = 1 + 0.35*pace.ease(1, seconds, rainPour(amount), 2)
			pace.follow(1, seconds, now.speed, 0)
			for _, m := range now.layOut(nil) {
				// The drops that fall, and not what they break into.
				if m.kind == markLine && m.by-m.ay > 12 {
					seen = append(seen, at{float64(m.bx), float64(m.by)})
				}
			}
			return seen
		}
	}
	// reach is more than one falls in a picture: in a blizzard those close by go some 19.
	for _, c := range []struct {
		name          string
		next          func(amount float64) []at
		warm          int
		reach         float64
		few, more, no float64
	}{{"snow", snow(), 90 * 30, 16, 1, 3, 0.25}, {"a blizzard", snow(), 90 * 30, 24, 1.2, maxSnow, 1}, {"rain", rain(), 10 * 30, 60, 1, heavyRain, 0.5}, {"a downpour", rain(), 10 * 30, 60, 3, maxRainAmount, 1}} {
		for range c.warm {
			c.next(c.few)
		}
		// strangers is how many are in after, below the top and above the floor, that were
		// nowhere near before.
		strangers := func(before, after []at) (count int) {
			for _, a := range after {
				if a.y < c.reach || a.y > float64(sheet.H)-2*c.reach || a.x < 2*c.reach || a.x > float64(sheet.W)-2*c.reach {
					continue
				}
				nearest := math.Inf(1)
				for _, b := range before {
					nearest = min(nearest, math.Hypot(a.x-b.x, a.y-b.y))
				}
				if nearest > c.reach {
					count++
				}
			}
			return count
		}
		before := c.next(c.few)
		few := len(before)
		for step := range 12 * 30 {
			after := c.next(c.more)
			if n := strangers(before, after); n > 0 {
				t.Fatalf("%s: %d of %d come out of nothing, %d pictures after there is to be more", c.name, n, len(after), step)
			}
			before = after
		}
		if len(before) <= few {
			t.Errorf("%s: %d fall of %d before", c.name, len(before), few)
		}
		for step := range 12 * 30 {
			after := c.next(c.no)
			if n := strangers(after, before); n > 0 {
				t.Fatalf("%s: %d of %d are gone in the air, %d pictures after there is to be less", c.name, n, len(before), step)
			}
			before = after
		}
	}
}

// A shader's curtain is as thick as it was when it set out, and the wind has carried it as
// far as it blew since.
func TestCurtainFallsAsItSetOut(t *testing.T) {
	past := &fallPast{}
	const step, change = 0.4, 20.0
	for run := 0.0; run < 30; run += 1.0 / 30 {
		level, slant := 0.0, 0.1
		if run >= change {
			level, slant = 1, 0.5
		}
		past.follow(run, step, level, slant)
	}
	for i := range pastSteps {
		then := float64(past.last-i) * step
		level, blown := 1.0, 0.5*(past.run-then)
		if then < change {
			level, blown = 0, 0.5*(past.run-change)+0.1*(change-then)
		}
		if past.levels[i] != level || math.Abs(past.blown-past.blows[i]-blown) > 0.03 {
			t.Fatalf("%.1f ago: level %v, blown %.3f, want %v and %.3f", past.run-then, past.levels[i], past.blown-past.blows[i], level, blown)
		}
	}
	if past.clear() {
		t.Error("nothing falls")
	}
}
