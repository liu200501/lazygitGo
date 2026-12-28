package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// What rocks slides the way it leans, and is held up where it turns back.
func TestFlightFollowsItsLean(t *testing.T) {
	const step = 0.01
	kinds := map[flightKind]int{}
	for i := range 400 {
		f := flightOf(func(k int) float64 { return rainNoise(i, 300+k) }, i%2 == 0)
		kinds[f.kind]++
		fastest, slowest := 0.0, 9.0
		for at := step; at < 20; at += step {
			was, is, next := f.at(at-step), f.at(at), f.at(at+step)
			if d := math.Abs(is.aside-was.aside) + math.Abs(is.sink-was.sink) + math.Abs(is.lean-was.lean) + math.Abs(is.edge-was.edge) + math.Abs(is.flat-was.flat); d > 0.3 {
				t.Fatalf("flight %d leaps by %.2f at %.2f", i, d, at)
			}
			if math.Abs(is.edge) > 1 || math.Abs(is.flat) > 1 || math.Abs(is.aside) > 1 {
				t.Fatalf("flight %d is at %+v", i, is)
			}
			quick := 1 + (next.sink-is.sink)/step
			fastest, slowest = max(fastest, quick), min(slowest, quick)
			if pull := next.aside - 2*is.aside + was.aside; f.kind == flightRocks && math.Sin(0.33*at+f.other) < 0.4 && math.Abs(is.lean) > 0.1 && pull*is.lean <= 0 {
				t.Fatalf("flight %d is pulled against its lean at %.2f", i, at)
			}
		}
		if f.kind == flightRocks && (slowest > 0.3 || fastest < 1.6) {
			t.Errorf("flight %d falls at %.2f to %.2f of its speed", i, slowest, fastest)
		}
	}
	for _, kind := range []flightKind{flightRocks, flightTumbles, flightSpins} {
		if kinds[kind] < 40 {
			t.Errorf("%d of 400 come down in way %d", kinds[kind], kind)
		}
	}
}

// One comes to the floor without a leap, slides on a little and stays there.
func TestFlightComesToRest(t *testing.T) {
	for _, scene := range []string{"petals", "leaves"} {
		choice := sceneChoiceOf(appSettings{}, scene)
		choice.amount = 0.03
		kind, depths := spritePetal, &petalDepths
		if scene == "leaves" {
			kind, depths = spriteLeaf, &leafDepths
		}
		var was []backdropSprite
		pace, rested := &effectPace{}, 0
		for k := range 1500 {
			seconds := 30 + 0.02*float64(k)
			now := sceneMoment{choice: *choice, sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds, pace: pace}
			is := now.flutter(nil, kind, 4800, depths)
			for _, m := range is {
				if m.y > 801+40 {
					t.Fatalf("%s lie at %v, below the floor", scene, m.y)
				}
			}
			// The same one is of the same size in both.
			for _, m := range is {
				for _, w := range was {
					if m.size != w.size || m.tint != w.tint || m.y < 100 || w.y < 100 {
						continue
					}
					if far := math.Hypot(float64(m.x-w.x), float64(m.y-w.y)); far > 12 {
						t.Fatalf("one of the %s leaps %.1f at %.2f, from %v,%v to %v,%v", scene, far, seconds, w.x, w.y, m.x, m.y)
					}
					if m.y > 790 && m.x == w.x && m.y == w.y {
						rested++
					}
				}
			}
			was = is
		}
		if rested == 0 {
			t.Errorf("none of the %s come to rest", scene)
		}
	}
}
