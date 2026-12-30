package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A blizzard comes from the user's amount for snow alone, blows on the way the wind does,
// and has no more flakes for the CPU to lay out.
func TestBlizzardStaysCheap(t *testing.T) {
	snow := func(amount, wind float64) *sceneChoice {
		return sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"snow": {Amount: amount, Wind: &wind}}}, "snow")
	}
	flakes := func(choice *sceneChoice) int {
		return sceneMoment{choice: *choice, sheet: ui.Rect{W: 1440, H: 900}}.snowFlakes()
	}
	usual, heavy, most := snow(1, 6), snow(maxTune, 6), snow(maxSnow, 6)
	if usual.storm != 0 || heavy.storm != 0 || heavy.speed != 1 || heavy.amount != maxTune || heavy.slant != usual.slant {
		t.Errorf("it storms at %+v", heavy)
	}
	if most.storm != 1 || most.speed <= heavy.speed || most.slant <= heavy.slant {
		t.Errorf("no blizzard: %+v", most)
	}
	if left := snow(maxSnow, -6); left.slant >= 0 {
		t.Errorf("it blows against the wind: %v", left.slant)
	}
	if a, b := flakes(heavy), flakes(most); b > a || b < a/2 {
		t.Errorf("%d flakes in heavy snow, %d in a blizzard", a, b)
	}
	if petals := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": {Amount: maxSnow}}}, "petals"); petals.amount != maxTune || petals.storm != 0 {
		t.Errorf("petals storm: %+v", petals)
	}
}

// Gusts take some of the snow that lies there and give it back, never leap, go on the way
// the wind blows, and leave snow alone where there is no blizzard.
func TestGustsBlowSnowOffTheBank(t *testing.T) {
	bank := backdropSprite{kind: spriteBank, size: 50, angle: 1440}
	calm := bank.top(700)
	least, most := calm, float32(0)
	before := float32(-1)
	for gusts := 0.0; gusts < 4*math.Pi; gusts += 0.24 / 30 {
		bank.soft, bank.squash = 1, float32(math.Mod(gusts, 2*math.Pi))
		top := bank.top(700)
		if before >= 0 && abs32(top-before) > 0.5 {
			t.Fatalf("the snow leaps from %.1f to %.1f", before, top)
		}
		before, least, most = top, min(least, top), max(most, top)
	}
	if most != calm || least > calm*0.75 || least < calm*(1-stormScours) {
		t.Errorf("%.1f of snow goes from %.1f to %.1f", calm, least, most)
	}
	for _, wind := range []float64{1, -1} {
		if here, there := snowGust(300, wind, 1), snowGust(300+wind*0.02/0.0047, wind, 1.02); math.Abs(here-there) > 0.02 {
			t.Errorf("wind %v: a gust of %.3f comes on as %.3f", wind, here, there)
		}
	}
	if (sceneMoment{seconds: 60, choice: *sceneChoiceOf(appSettings{}, "snow")}).stormWind() != 0 {
		t.Error("gusts without a blizzard")
	}
}
