package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// With the river, the shells leave the far shore, and nothing burns on over the water.
// The light and the smoke in the air are never more than the shader takes, and come and
// go without a jump, however many shells there are.
func TestFireworksOverTheRiver(t *testing.T) {
	scene := backdropScenes["fireworks"]
	sheet := ui.Rect{X: 40, Y: 30, W: 1280, H: 800}
	for _, random := range []bool{false, true} {
		now := sceneMoment{sheet: sheet, choice: sceneChoice{scene: scene, speed: 1, amount: maxTune, random: random, river: true, seed: 5}}
		shore := float32(now.fireworkFoot())
		if shore <= sheet.Y+sheet.H/2 || shore >= sheet.Y+sheet.H {
			t.Fatalf("the shore is at %v", shore)
		}
		lit, smoky, before := false, false, float32(0)
		for step := range 100 * 30 {
			now.seconds = float64(step+1) / 30
			for _, m := range now.layOutFireworks(nil, scene.night) {
				if !m.glow && min(m.ay, m.by) > shore+7 {
					t.Fatalf("at %v a spark burns over the water: %+v", now.seconds, m)
				}
			}
			air := now.fireworkAir(scene.night)
			lit, smoky = lit || air.lit, smoky || air.smoky
			sum := float32(0)
			for i := range airLights {
				if air.lights[i][3] < 0 || air.puffs[i][3] < 0 || air.puffs[i][3] > 1 {
					t.Fatalf("at %v: %+v", now.seconds, air)
				}
				sum += air.puffs[i][3]
			}
			if jump := sum - before; jump > 0.4 || jump < -0.4 {
				t.Fatalf("at %v the smoke jumps from %v to %v", now.seconds, before, sum)
			}
			before = sum
		}
		if !lit || !smoky {
			t.Errorf("random %v: lit %v, smoky %v", random, lit, smoky)
		}
	}
}

func TestRiversideIsOffUntilTurnedOn(t *testing.T) {
	of := func(tune backdropTune) bool {
		return sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"fireworks": tune}}, "fireworks").river
	}
	if of(backdropTune{}) || !of(backdropTune{River: true}) {
		t.Error("the river does not follow its switch")
	}
}
