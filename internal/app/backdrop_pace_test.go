package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Another speed, or another way to rise, changes what comes and not where things
// are. It is told by how far they go in the next picture, long after the start.
func TestSettingsDoNotMakeAnEffectLeap(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	const frame = 1.0 / 30
	for _, effect := range []string{"snow", "petals", "leaves", "bubbles", "fireflies"} {
		scene := backdropScenes[effect]
		pace := &effectPace{}
		choice := sceneChoice{scene: scene, speed: 1, amount: 1, lie: 30}
		seconds := 0.0
		next := func() []backdropSprite {
			seconds += frame
			pace.follow(1, seconds, choice.speed, 0)
			return scene.layOut(sceneMoment{choice: choice, sheet: sheet, seconds: seconds, ahead: pace.ahead, sway: pace.sway, pace: pace}, nil)
		}
		// leaps is how many are not near where one of that kind and tint was.
		leaps := func(before, after []backdropSprite) (count int) {
			for _, a := range after {
				nearest := math.Inf(1)
				for _, b := range before {
					if a.kind == b.kind && a.tint == b.tint {
						nearest = min(nearest, math.Hypot(float64(a.x-b.x), float64(a.y-b.y)))
					}
				}
				if nearest > 12 {
					count++
				}
			}
			return count
		}
		for range 300 * 30 {
			next()
		}
		for _, speed := range []float64{3, 0.25, 2, 1} {
			// Some always end their way and set out anew.
			usual := 0
			before := next()
			for range 30 {
				after := next()
				usual = max(usual, leaps(before, after), leaps(after, before))
				before = after
			}
			choice.speed = speed
			after := next()
			if n := leaps(before, after); n > usual+2 {
				t.Errorf("%s: %d of %d leap at speed %v, usually %d", effect, n, len(after), speed, usual)
			}
			if gone := leaps(after, before); gone > usual+2 {
				t.Errorf("%s: %d of %d are gone at speed %v", effect, gone, len(before), speed)
			}
			for range 60 * 30 {
				next()
			}
		}
	}
}

func TestFireworksGoOnAtAnotherSpeed(t *testing.T) {
	pace := &effectPace{}
	at := func(seconds, speed float64) float64 {
		pace.follow(1, seconds, speed, fireworkDark)
		return sceneMoment{seconds: seconds, ahead: pace.ahead, choice: sceneChoice{speed: speed}}.fireworkTime()
	}
	if got := at(600, 1); got != 600 {
		t.Fatalf("the show is at %v", got)
	}
	for _, c := range []struct{ seconds, speed, want float64 }{{600, 3, 600}, {610, 3, 630}, {610, 0.25, 630}, {614, 0.25, 631}} {
		if got := at(c.seconds, c.speed); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("at %v seconds and speed %v the show is at %v, want %v", c.seconds, c.speed, got, c.want)
		}
	}
}
