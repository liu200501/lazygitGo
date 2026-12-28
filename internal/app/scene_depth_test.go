package app

import (
	"math"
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

// So do petals.
func TestOtherEffectsHaveDepth(t *testing.T) {
	for at := 1; at < 3; at++ {
		if far, near := petalDepths[at-1], petalDepths[at]; near.size[0] <= far.size[1] || near.speed[0] <= far.speed[1] || near.gust[0] <= far.gust[1] {
			t.Errorf("petals of depth %d do not stand out from what is behind them", at)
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

// The tree stands on the side the user chose whatever the wind, which blows away from it
// until the user turns it, and as many petals come off it as there are to be.
func TestCherryTreeStandsWhereChosen(t *testing.T) {
	at := func(tune backdropTune, seconds float64) sceneMoment {
		choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": tune}}, "petals")
		return sceneMoment{choice: *choice, sheet: ui.Rect{X: 10, Y: 5, W: 1280, H: 800}, seconds: seconds}
	}
	east := 40.0
	for _, c := range []struct {
		tune backdropTune
		left bool
		wind float64
	}{{backdropTune{}, false, -1}, {backdropTune{Left: true}, true, 1}, {backdropTune{Wind: &east}, false, 1}, {backdropTune{Left: true, Wind: &east}, true, 1}} {
		now := at(c.tune, 60)
		room, _ := now.gardenRoom()
		left := now.choice.left
		if left != c.left || left && room.X != now.sheet.X || !left && room.X+room.W != now.sheet.X+now.sheet.W {
			t.Errorf("%+v: the tree stands at %v", c.tune, room)
		}
		if now.choice.slant*c.wind <= 0 {
			t.Errorf("%+v: the wind is %v", c.tune, now.choice.slant)
		}
	}
	few, many := 0, 0
	for seconds := 30.0; seconds < 60; seconds++ {
		few += len(at(backdropTune{Amount: 0.5}, seconds).shed(nil))
		many += len(at(backdropTune{Amount: 2}, seconds).shed(nil))
	}
	if few == 0 || many < 3*few {
		t.Errorf("%d petals come off the tree at a small amount and %d at a large one", few, many)
	}

	// Another wind takes a petal on from where it is.
	now := at(backdropTune{}, 0)
	now.pace = &effectPace{}
	var before []backdropSprite
	for now.seconds = 0.1; now.seconds < 40; now.seconds += 0.1 {
		before = now.shed(nil)
	}
	before = now.shed(nil)
	now.choice.slant = 1
	after := now.shed(nil)
	if len(before) == 0 || len(after) < len(before)-1 {
		t.Fatalf("%d petals, then %d", len(before), len(after))
	}
	for _, m := range after {
		nearest := math.Inf(1)
		for _, was := range before {
			nearest = min(nearest, math.Hypot(float64(m.x-was.x), float64(m.y-was.y)))
		}
		if nearest > 20 {
			t.Errorf("a petal leaps %.0f as the wind turns", nearest)
		}
	}
}

// Every petal comes down to the ground, those off the tree and those close by too, and the
// more there are the more lie there.
func TestPetalsComeToLieOnTheGround(t *testing.T) {
	for _, sheet := range []ui.Rect{{W: 1280, H: 800}, {W: 2560, H: 1400}} {
		at := func(amount, seconds float64) sceneMoment {
			choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": {Amount: amount}}}, "petals")
			return sceneMoment{choice: *choice, sheet: sheet, seconds: seconds}
		}
		lying := func(sprites []backdropSprite) (count, large int) {
			for _, m := range sprites {
				if m.y > sheet.H-4 {
					count++
					if m.size > 9.5 {
						large++
					}
				}
			}
			return count, large
		}
		last := 0
		for _, amount := range []float64{0.5, 1, 2, 3} {
			count, large := lying(layOutPetals(at(amount, 400), nil))
			if count < last*13/10 || count == 0 {
				t.Errorf("%v: %d lie on the ground at %v, after %d", sheet, count, amount, last)
			}
			if amount == 3 && large == 0 {
				t.Errorf("%v: no large petal lies on the ground", sheet)
			}
			last = count
		}
		if off, _ := lying(at(1, 400).shed(nil)); off < shedPetals/2 {
			t.Errorf("%v: %d petals off the tree lie on the ground", sheet, off)
		}
	}
	// None goes on its way down: it is there until it has lain its time.
	now := sceneMoment{choice: *sceneChoiceOf(appSettings{}, "petals"), sheet: ui.Rect{W: 1280, H: 800}, pace: &effectPace{}}
	var before []backdropSprite
	for now.seconds = 0.1; now.seconds < 60; now.seconds += 0.1 {
		sprites := now.shed(nil)
		if len(sprites) < len(before) {
			lay := 0
			for _, m := range before {
				if m.y > now.sheet.H-4 && m.alpha < 0.1 {
					lay++
				}
			}
			if lay < len(before)-len(sprites) {
				t.Fatalf("%d petals vanish in the air at %.1f", len(before)-len(sprites)-lay, now.seconds)
			}
		}
		before = sprites
	}
}

// Looking up, petals set out small from high up and come toward the eye: they grow many
// times over, and those close by lose focus. The wind takes them on from where they are.
func TestPetalsFromBelowComeCloser(t *testing.T) {
	choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": {Below: true}}}, "petals")
	now := sceneMoment{choice: *choice, sheet: ui.Rect{W: 1280, H: 800}, pace: &effectPace{}}
	before, first := map[int]backdropSprite{}, map[int]float32{}
	most, soft := float32(0), 0
	for now.seconds = 0.05; now.seconds < 60; now.seconds += 0.05 {
		if now.seconds > 40 {
			now.choice.slant = 0.4
		}
		sprites := map[int]backdropSprite{}
		for _, m := range layOutPetals(now, nil) {
			sprites[m.own] = m
			if m.alpha < 0 || m.alpha > 1 || m.soft < 0 || m.size > 60 {
				t.Fatalf("%+v", m)
			}
			if m.soft > 1 {
				soft++
			}
			was, ok := before[m.own]
			if !ok || m.size < 0.7*was.size {
				// It sets out anew.
				first[m.own] = m.size
				continue
			}
			if m.size < was.size {
				t.Fatalf("a petal shrinks from %.2f to %.2f", was.size, m.size)
			}
			if off := math.Hypot(float64(m.x-was.x), float64(m.y-was.y)); off > 60 {
				t.Fatalf("a petal leaps %.0f at %.1f", off, now.seconds)
			}
			most = max(most, m.size/first[m.own])
		}
		if now.seconds > 20 && len(sprites) < 15 {
			t.Fatalf("%d petals show at %.1f", len(sprites), now.seconds)
		}
		before = sprites
	}
	if most < 4 || soft == 0 {
		t.Errorf("petals grow %.1f times, and %d are out of focus", most, soft)
	}
}

// The wind blows as hard as the user chose: not at all, or so that petals are carried
// farther, whichever way it goes.
func TestWindBlowsAsHardAsChosen(t *testing.T) {
	still, hard, wild := 0.0, 2.0, 99.0
	slant := func(tune backdropTune) float64 {
		return sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": tune}}, "petals").slant
	}
	usual := slant(backdropTune{})
	if got := slant(backdropTune{Blow: &still}); got != 0 {
		t.Errorf("without wind petals fall aslant by %v", got)
	}
	if got := slant(backdropTune{Blow: &hard}); math.Abs(got-2*usual) > 1e-9 {
		t.Errorf("in twice the wind the slant is %v, and %v as usual", got, usual)
	}
	if got := (backdropTune{Blow: &wild}).blow(); got != maxBlow {
		t.Errorf("the wind blows at %v", got)
	}
}

// Only what the view that shows is painted with is held, and nothing once another effect
// shows.
func TestBlossomsHoldOneView(t *testing.T) {
	skipsUnderRace(t)
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before; setBackdrop(appSettings{}) })
	settings := appSettings{BackdropEffect: "petals"}
	setBackdrop(settings)
	paint := func(below bool) {
		ui.RenderDraw(160, 100, 1, func(p *ui.Painter, r ui.Rect) {
			choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": {Below: below}}}, "petals")
			paintBlossoms(p, r, sceneMoment{choice: *choice, sheet: r, seconds: 20}, choice.scene.night, 1)
		})
	}
	paint(false)
	if view := autumnPictures.view; view == nil || gardenPicture.canvas == nil {
		t.Fatal("the level view is not painted")
	} else if w, h := view.Size(); w*10 != h*16 || view.Bytes() > 10<<20 {
		t.Errorf("the picture is %d by %d, %d bytes", w, h, view.Bytes())
	}
	paint(true)
	if autumnPictures.view != nil || gardenPicture.canvas != nil || canopyPicture.front == nil {
		t.Error("the level view is held though the user looks up")
	}
	paint(false)
	if canopyPicture.front != nil {
		t.Error("the crown is held though the user looks level")
	}
	settings.BackdropEffect = "snow"
	setBackdrop(settings)
	if autumnPictures.view != nil || gardenPicture.canvas != nil {
		t.Error("the picture is held though it snows")
	}
}

// Seen from below they do not burst in: the far ones come first, a few at a time, and
// only then those that pass close by.
func TestPetalsFromBelowComeInLayers(t *testing.T) {
	choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"petals": {Below: true}}}, "petals")
	now := sceneMoment{choice: *choice, sheet: ui.Rect{W: 1280, H: 800}, pace: &effectPace{}}
	seen := map[int]bool{}
	var counts [40]int
	settled := 0
	for now.seconds = 0.1; now.seconds < 40; now.seconds += 0.1 {
		second := int(now.seconds)
		sprites := now.petalsTowards(nil)
		for _, m := range sprites {
			if !seen[m.own] {
				seen[m.own] = true
				counts[second]++
				// One may slide in from beside the window.
				if m.alpha > 0.1 && m.x > 0 && m.x < now.sheet.W {
					t.Fatalf("at %.1f petal %d is there all at once", now.seconds, m.own)
				}
			}
			if now.seconds < 8 && m.size > 8 {
				t.Fatalf("at %.1f a petal %.1f large is close already", now.seconds, m.size)
			}
		}
		settled = max(settled, len(sprites))
	}
	t.Logf("set out in each second %v, at most %d at a time", counts, settled)
	most := 0
	for _, n := range counts {
		most = max(most, n)
	}
	if early := counts[0] + counts[1]; early > settled/10 || most > settled/6 {
		t.Errorf("%d petals come in the first two seconds and up to %d in one, of %d", early, most, settled)
	}
	now.seconds = 60
	sprites := now.petalsTowards(nil)
	if far, near := sprites[len(sprites)/4], sprites[len(sprites)-1]; near.size < 4*far.size {
		t.Errorf("petals are only %.1f to %.1f large", far.size, near.size)
	}
}

// To look up, or level once more, plays the effect from its beginning. Another look of the
// same view goes on.
func TestAnotherViewStartsAnew(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	for _, name := range []string{"petals", "leaves"} {
		set := func(tune backdropTune) int64 {
			setBackdrop(appSettings{BackdropEffect: name, BackdropTunes: map[string]backdropTune{name: tune}})
			return backdropTurn.Load()
		}
		wind := 2.0
		level := set(backdropTune{})
		if now := set(backdropTune{Blow: &wind}); now != level {
			t.Errorf("%s start anew with another wind", name)
		}
		up := set(backdropTune{Below: true})
		if up == level {
			t.Errorf("%s go on as the user looks up", name)
		}
		if set(backdropTune{}) == up {
			t.Errorf("%s go on as the user looks level", name)
		}
	}
}
