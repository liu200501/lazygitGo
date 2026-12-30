package app

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBackdropChoiceDrawsInNord(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, false)
	a.settings.Theme = "Nord"
	a.settingsChanged()
	redraw()
	tt.Frame()
	if a.settings.BackdropEffect != "" {
		t.Fatal("there is an effect by default:", a.settings.BackdropEffect)
	}
	plain := tt.Image()
	a.settings.BackdropEffect = "stars"
	a.settingsChanged()
	redraw()
	tt.Frame()
	lit := tt.Image()
	changed := 0
	for y := lit.Bounds().Min.Y; y < lit.Bounds().Max.Y; y++ {
		for x := lit.Bounds().Min.X; x < lit.Bounds().Max.X; x++ {
			if lit.At(x, y) != plain.At(x, y) {
				changed++
			}
		}
	}
	if changed < 50 {
		t.Fatal("no stars drawn in Nord:", changed)
	}
}

func TestRainFallsAndSplashesAtTheFoot(t *testing.T) {
	const w, h = 300, 200
	falling, splashing := 0, 0
	for i := range 40 {
		last := (*effectPace)(nil).rainDropAt(i, w, h, 0, 1, rainSplash)
		for step := 1; step < 120; step++ {
			drop := (*effectPace)(nil).rainDropAt(i, w, h, float64(step)/60, 1, rainSplash)
			switch {
			case drop.x < 0 || drop.x > w || drop.y < 0 || drop.y > h+drop.length:
				t.Fatalf("drop %d left the area: %+v", i, drop)
			case drop.splash >= 0:
				splashing++
				if drop.y != h {
					t.Fatalf("drop %d splashed above the foot: %+v", i, drop)
				}
			default:
				falling++
				if drop.turn == last.turn && drop.y < last.y {
					t.Fatalf("drop %d rose: %+v then %+v", i, last, drop)
				}
			}
			last = drop
		}
	}
	if falling == 0 || splashing == 0 {
		t.Fatalf("falling %d, splashing %d", falling, splashing)
	}
}

func TestRainAngleKeepsStraightDownApartFromUnset(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	down, left, far := 0.0, -20.0, 90.0
	for _, c := range []struct {
		angle *float64
		want  float64
		text  string
	}{{nil, defaultRainAngle, "↘ 7°"}, {&down, 0, "↓ 0°"}, {&left, -20, "↙ 20°"}, {&far, maxRainAngle, "↘ 45°"}} {
		// As the settings file keeps it.
		data, err := json.Marshal(appSettings{RainAngle: c.angle})
		if err != nil {
			t.Fatal(err)
		}
		var kept appSettings
		if err := json.Unmarshal(data, &kept); err != nil {
			t.Fatal(err)
		}
		got := normalizeRainAngle(kept.RainAngle)
		if got != c.want || rainAngleText(got) != c.text {
			t.Errorf("angle %v %q, want %v %q", got, rainAngleText(got), c.want, c.text)
		}
		setBackdrop(kept)
		if slant := rainSlant(); (slant > 0) != (c.want > 0) || (slant < 0) != (c.want < 0) {
			t.Errorf("%v degrees slants %v", c.want, slant)
		}
	}
}

func TestBackdropRestsInAnInactiveWindow(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	a.settings.BackdropEffect = "rain"
	a.settings.BackdropRests = true
	a.settingsChanged()
	redraw()
	tt.Frame()
	moves := func() bool {
		before := backdropClock.seconds
		for range 90 {
			tt.Advance(time.Second / 60)
		}
		return backdropClock.seconds > before+1
	}
	if !moves() {
		t.Fatal("the rain does not fall")
	}
	tt.SetWindowActive(false)
	at, still := backdropClock.seconds, tt.Image()
	if moves() || backdropClock.seconds != at {
		t.Fatal("the rain falls in an inactive window")
	}
	// Whatever else paints there leaves the picture as it was.
	redraw()
	tt.Frame()
	if !bytes.Equal(still.Pix, tt.Image().Pix) {
		t.Error("the resting picture changed")
	}
	tt.SetWindowActive(true)
	if jump := backdropClock.seconds - at; jump > 0.2 {
		t.Errorf("the rain jumped %.2f seconds on", jump)
	}
	if !moves() {
		t.Error("the rain did not go on")
	}
	a.settings.BackdropRests = false
	a.settingsChanged()
	tt.SetWindowActive(false)
	if !moves() {
		t.Error("the rain rests in an inactive window though the user has it go on")
	}
	// There it moves as smoothly as in the active one.
	pictures, last := 0, backdropClock.seconds
	for range 60 {
		tt.Advance(time.Second / 60)
		if backdropClock.seconds != last {
			pictures, last = pictures+1, backdropClock.seconds
		}
	}
	if pictures < backdropRate*2/3 {
		t.Errorf("%d pictures in a second in an inactive window", pictures)
	}
}

// After a rest the effect goes on from the picture it had and gathers speed.
func TestBackdropEasesInAfterARest(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	a.settings.BackdropEffect = "rain"
	a.settings.BackdropRests = true
	a.settingsChanged()
	redraw()
	for range 120 {
		tt.Advance(time.Second / 60)
	}
	tt.SetWindowActive(false)
	at := backdropClock.seconds
	for range 300 {
		tt.Advance(time.Second / 60)
	}
	tt.SetWindowActive(true)
	gone := func() float64 {
		for range 12 {
			tt.Advance(time.Second / 60)
		}
		moved := backdropClock.seconds - at
		at = backdropClock.seconds
		return moved
	}
	first, second := gone(), gone()
	for range 60 {
		gone()
	}
	if full := gone(); first <= 0 || first > full/2 || second <= first || full < 0.15 {
		t.Errorf("moved %.3f, then %.3f, and at last %.3f in a fifth of a second", first, second, full)
	}
}

func TestBackdropScenesDrawAndRest(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	shot := func(effect string) []byte {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		for range 40 {
			tt.Advance(time.Second / 30)
		}
		return bytes.Clone(tt.Image().Pix)
	}
	plain := shot("")
	for name := range backdropScenes {
		if bytes.Equal(plain, shot(name)) {
			t.Errorf("%s draws nothing", name)
		}
	}
	if !bytes.Equal(plain, shot("")) {
		t.Error("something is left of the last scene")
	}
}

func TestBackdropScenesStayInTheWindow(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	for name, scene := range backdropScenes {
		if scene.layOut == nil {
			continue
		}
		for _, slant := range []float64{-1, 0, 1} {
			now := sceneMoment{sheet: sheet, floor: backdropFloor{step: true, y: 766, left: 8, right: 1272}}
			now.choice = sceneChoice{name: name, scene: scene, speed: 1, amount: 1, lie: defaultLie}
			if scene.windy {
				now.choice.slant = slant
			}
			for now.seconds = 0; now.seconds < 60; now.seconds += 1.7 {
				sprites := scene.layOut(now, nil)
				if len(sprites) == 0 || len(sprites) > maxFlutter {
					t.Fatalf("%s has %d things at %.1f", name, len(sprites), now.seconds)
				}
				seen := 0
				for _, m := range sprites {
					x0, y0, x1, y1 := m.bounds()
					if m.alpha < 0 || m.alpha > 1 || !(x1 >= x0) || !(y1 >= y0) {
						t.Fatalf("%s: %+v", name, m)
					}
					if name == "petals" && (m.size > 12 || m.soft != 0) {
						t.Fatalf("a petal %.0f across", 2*m.size)
					}
					if scene.lands && name != "leaves" && m.y > sheet.H {
						t.Fatalf("%s fell through the floor: %+v", name, m)
					}
					if x1 > 0 && x0 < sheet.W && y1 > 0 && y0 < sheet.H {
						seen++
					}
				}
				// Wind at 45 degrees needs a sky much wider than the window.
				if seen < len(sprites)/3 {
					t.Errorf("%s shows %d of %d at %.1f, slant %.0f", name, seen, len(sprites), now.seconds, slant)
				}
			}
		}
	}
}

func TestLightningIsSoftAndRare(t *testing.T) {
	lit, last := 0, 0.0
	const step = 1.0 / 30
	for i := range 30 * 600 {
		bright := lightningAt(float64(i) * step)
		if bright < 0 || bright > 1 || math.Abs(bright-last) > 0.5 {
			t.Fatalf("from %.2f to %.2f in one picture at %.2f", last, bright, float64(i)*step)
		}
		if bright > 0 {
			lit++
		}
		last = bright
	}
	if share := float64(lit) / (30 * 600); share < 0.03 || share > 0.12 {
		t.Errorf("lit for %.0f%% of the time", share*100)
	}
}

// The effect shows over the Home picture, however solid the user made it.
func TestBackdropShowsOverTheHomePicture(t *testing.T) {
	skipsUnderRace(t) // Home says how long ago things were, which may not change meanwhile
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundOpacity = 1
	shot := func(effect string) []byte {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		for range 40 {
			tt.Advance(time.Second / 30)
		}
		return bytes.Clone(tt.Image().Pix)
	}
	plain := shot("")
	for _, effect := range []string{"stars", "rain", "snow", "aurora", "circuit", "fireworks", "lanterns", "ink", "country"} {
		if bytes.Equal(plain, shot(effect)) {
			t.Errorf("the picture hides %s", effect)
		}
	}
	// The caret of the path field blinks, so it may take a few looks.
	for range 6 {
		if bytes.Equal(plain, shot("")) {
			return
		}
	}
	t.Error("something is left of the last effect")
}

func TestThemeMenuLeadsToTheBackgroundEffect(t *testing.T) {
	_, tt, _ := newScreenshotHarness(t, true)
	button, ok := tt.Find("Theme")
	if !ok {
		t.Fatalf("no theme button: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	redraw()
	tt.Frame()
	if err := tt.Click("Background effect"); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		redraw()
		tt.Advance(time.Second / 30)
	}
	at, ok := tt.Find("Background effect")
	if !ok || at.Y < 100 || at.Y+at.H > 700 {
		t.Fatalf("Settings does not show the background effect: %+v %v", at, ok)
	}
	if soughtSetting != "" {
		t.Error("the setting was not looked for on the page")
	}
}

func TestSnowPilesUpAsDeepAsChosen(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	deepest := func(seconds, deep float64, step bool) (ledge, foot float32) {
		now := sceneMoment{sheet: sheet, seconds: seconds, choice: sceneChoice{scene: backdropScenes["snow"], speed: 1, amount: 1, deep: deep}}
		if step {
			now.floor = backdropFloor{step: true, y: 766, left: 8, right: 1272}
		}
		now.fallen = now.snowfall()
		for _, m := range layOutSnow(now, nil) {
			if m.kind != spriteBank {
				continue
			}
			for x := m.x; x < m.x+m.angle; x++ {
				if top := m.top(x); top < 0 || top > m.size {
					t.Fatalf("snow %v high in a bank of %v", top, m.size)
				}
			}
			if m.y == sheet.H {
				foot = m.size
			} else {
				ledge = m.size
			}
		}
		return ledge, foot
	}
	if ledge, foot := deepest(1800, 0, true); ledge != 0 || foot != 0 {
		t.Error("snow lies though none was asked for:", ledge, foot)
	}
	early, _ := deepest(60, 40, true)
	late, foot := deepest(1800, 40, true)
	if early <= 0 || early >= late || late < 39 || late > 40 {
		t.Errorf("40 deep: %v soon and %v later", early, late)
	}
	if foot > 4 {
		t.Error("snow hides the bar at the foot:", foot)
	}
	if _, foot := deepest(1800, 40, false); foot < 39 {
		t.Error("no snow at the foot of a window without a bar:", foot)
	}
	none, far := 0.0, 500.0
	if (backdropTune{}).deep() != defaultDeep || (backdropTune{Deep: &none}).deep() != 0 || (backdropTune{Deep: &far}).deep() != maxDeep {
		t.Error("the depth is not kept within its bounds")
	}
}

// The snow grows with the time it falls, its speed and its amount, whatever depth it
// may reach, and a change of them adds nothing at once.
func TestSnowGathersAsItFalls(t *testing.T) {
	fallen := func(seconds, speed, amount float64) float64 {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds, choice: sceneChoice{speed: speed, amount: amount}}
		return now.snowfall()[0]
	}
	minute := fallen(1060, 1, 1) - fallen(1000, 1, 1)
	if minute < 6 || minute > 13 {
		t.Errorf("a minute brings %.1f", minute)
	}
	for _, c := range []struct{ speed, amount, want float64 }{{2, 1, 2}, {0.5, 1, 0.5}, {1, 2, 2}, {1, 0.5, 0.5}, {2, 2, 4}} {
		if got := (fallen(1060, c.speed, c.amount) - fallen(1000, c.speed, c.amount)) / minute; math.Abs(got/c.want-1) > 0.1 {
			t.Errorf("speed %v and amount %v bring %.2f times the snow, want %v", c.speed, c.amount, got, c.want)
		}
	}
	if two := fallen(1120, 1, 1) - fallen(1000, 1, 1); math.Abs(two/minute-2) > 0.05 {
		t.Errorf("two minutes bring %.2f times the snow of one", two/minute)
	}
	if soon := fallen(30, 1, 1); soon > 3 {
		t.Errorf("%.1f lie after half a minute", soon)
	}

	now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, choice: sceneChoice{speed: 1, amount: 1, deep: 80}}
	snowLies.seconds = math.Inf(1)
	for now.seconds = 0.03; now.seconds < 120; now.seconds += 0.1 {
		now.gatherSnow()
	}
	before := now.gatherSnow()[0]
	if want := now.snowfall()[0]; math.Abs(before-want) > 0.1 {
		t.Errorf("%.2f gathered, want %.2f", before, want)
	}
	now.choice.speed, now.choice.amount = 3, 3
	now.seconds += 0.1
	if after := now.gatherSnow()[0]; after < before || after > before+0.3 {
		t.Errorf("the snow jumps from %.1f to %.1f with the settings", before, after)
	}
}

// No snow lies before the first flake has come down on that place, however fast or
// thick it falls, and then it grows without a jump.
func TestSnowLiesOnlyOnceItHasFallen(t *testing.T) {
	for _, speed := range []float64{minTune, 1, maxTune} {
		for _, amount := range []float64{minTune, 1, maxTune} {
			for _, step := range []bool{false, true} {
				now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, choice: sceneChoice{scene: backdropScenes["snow"], speed: speed, amount: amount, deep: 50}}
				if step {
					now.floor = backdropFloor{step: true, y: 766, left: 8, right: 1272}
				}
				landed, last := map[bool]bool{}, map[bool]float32{}
				for now.seconds = 0.03; now.seconds < 60; now.seconds += 0.1 {
					now.fallen = now.snowfall()
					for i := range now.snowFlakes() {
						_, speed := snowflake(i)
						if f := now.fall(i, speed, snowMelts, 0, 0, 0); f.turn > 1 || f.turn == 1 && f.rest >= 0 {
							landed[f.step] = true
						}
					}
					for _, m := range layOutSnow(now, nil) {
						if m.kind != spriteBank {
							continue
						}
						ledge := m.y < now.sheet.H
						if !landed[ledge] {
							t.Fatalf("speed %v, amount %v: snow lies after %.1f seconds, before any landed", speed, amount, now.seconds)
						}
						if m.size > last[ledge]+1.5 {
							t.Fatalf("speed %v, amount %v: the snow jumps from %v to %v", speed, amount, last[ledge], m.size)
						}
						last[ledge] = m.size
					}
				}
				if speed >= 1 && amount >= 1 && (last[step] < 4 || !step && last[true] != 0) {
					t.Errorf("speed %v, amount %v: the snow is %v high after a minute", speed, amount, last[step])
				}
			}
		}
	}
}

func TestBackdropStaysOutOfLightThemes(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	for _, effect := range []string{"stars", "rain", "snow", "circuit"} {
		a, tt, _ := newScreenshotHarness(t, true)
		// moves reports whether the effect runs, which it does only if drawn.
		moves := func() bool {
			redraw()
			tt.Frame()
			before := backdropClock.seconds
			for range 60 {
				tt.Advance(time.Second / 60)
			}
			return backdropClock.seconds > before+0.5
		}
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		if !moves() {
			t.Errorf("%s does not run in a dark theme", effect)
		}
		tt.SetDark(false)
		if moves() {
			t.Errorf("%s runs in a light theme", effect)
		}
		hidden := bytes.Clone(tt.Image().Pix)
		a.settings.BackdropEffect = ""
		a.settingsChanged()
		redraw()
		tt.Frame()
		if !bytes.Equal(hidden, tt.Image().Pix) {
			t.Errorf("%s shows in a light theme", effect)
		}
		a.settings.BackdropEffect, a.settings.BackdropInLight = effect, true
		a.settingsChanged()
		if !moves() {
			t.Errorf("%s does not run in a light theme though the user asked for it", effect)
		}
		a.settings.BackdropInLight = false
		a.settingsChanged()
		if moves() {
			t.Errorf("%s goes on in a light theme after it is switched off", effect)
		}
		tt.SetDark(true)
		if !moves() {
			t.Errorf("%s does not come back with the dark theme", effect)
		}
	}
}

// backdropPictures is how many pictures of the effect show in a second while
// step runs over and over, and how far it moves in one.
func backdropPictures(a *app, tt *ui.Tester, step func()) (pictures, moved float64) {
	first, start := backdropClock.seconds, a.keyWindow.Now()
	for a.keyWindow.Now().Sub(start) < 1500*time.Millisecond {
		for _, frame := range []func(){step, func() { tt.Advance(time.Millisecond) }} {
			before := backdropClock.seconds
			frame()
			if backdropClock.seconds != before {
				pictures++
			}
		}
	}
	took := a.keyWindow.Now().Sub(start).Seconds()
	return pictures / took, (backdropClock.seconds - first) / took
}

func TestBackdropKeepsUpWithScrolling(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}); backdropScrollsUntil = time.Time{} })
	for _, effect := range []string{"snow", "aurora", "circuit", "fireworks", "ink", "country"} {
		a, tt, _ := newScreenshotHarness(t, true)
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		tt.Frame()
		check := func(what string, least, most float64, step func()) {
			t.Helper()
			backdropPictures(a, tt, step)
			pictures, moved := backdropPictures(a, tt, step)
			if pictures < least || pictures > most {
				t.Errorf("%s %s: %.1f pictures a second, want %v to %v", effect, what, pictures, least, most)
			}
			// It goes at its own pace all the same.
			if moved < 0.8 || moved > 1.2 {
				t.Errorf("%s %s: moved %.2f seconds in one", effect, what, moved)
			}
		}
		rest := func() {}
		scroll := func() { tt.Scroll(ui.Point{X: 640, Y: 400}, 0, 4) }
		// The Tester's display refreshes some 60 times a second.
		check("while scrolling", 50, 70, scroll)
		check("after scrolling", 10, 63, rest)
		if now := a.keyWindow.Now(); now.Before(backdropScrollsUntil) {
			t.Errorf("%s: still scrolling at rest", effect)
		}
		tt.SetWindowActive(false)
		check("in a window left alone", 10, 32, rest)
		check("scrolling in it", 50, 70, scroll)
		tt.SetWindowActive(true)
		a.openSettings()
		redraw()
		tt.Frame()
		check("while scrolling in a dialog", 50, 70, scroll)
	}
}

// Home's panels let the effect through as far as the user set, with no picture
// chosen, or one that is switched off.
func TestHomePanelsLetTheEffectThrough(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt := newBackgroundPickerShot(t)
	a.settings.HomeBackgroundDisabled = true
	// The list has room for three rows, so the other two are empty.
	a.recentRepositories = a.recentRepositories[:1]
	a.changed()
	// lit is how much of the list's empty part the effect changes.
	lit := func(opacity float64, dark bool) int {
		tt.SetDark(dark)
		a.settings.HomePanelOpacity = opacity
		shot := func(effect string) *image.RGBA {
			a.settings.BackdropEffect = effect
			a.settingsChanged()
			redraw()
			// Long enough for the snow to have come down as far as the list.
			for range 25 * 30 {
				tt.Advance(time.Second / 30)
			}
			return tt.Image()
		}
		plain, with := shot(""), shot("snow")
		scale := with.Bounds().Dx() / 1280
		changed := 0
		list := a.homeListRect
		for y := int(list.Y+recentListPadding+recentComfortableRowHeight+2) * scale; y < int(list.Y+list.H-2)*scale; y++ {
			for x := 500 * scale; x < 1100*scale; x++ {
				if plain.RGBAAt(x, y) != with.RGBAAt(x, y) {
					changed++
				}
			}
		}
		return changed
	}
	if n := lit(1, true); n != 0 {
		t.Errorf("solid panels let the effect through: %d pixels", n)
	}
	for _, opacity := range []float64{0, 0.1} {
		if n := lit(opacity, true); n < 100 {
			t.Errorf("panels at %v hide the effect: %d pixels changed", opacity, n)
		}
	}
	if n := lit(0.1, false); n != 0 {
		t.Errorf("a light theme without the effect thins its panels: %d pixels", n)
	}
}

// The panels of an open repository hide the effect as far as the user set, with no
// picture chosen.
func TestRepositoryPanelsHideTheEffect(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	shot := func(effect string, opacity float64) *image.RGBA {
		a.settings.BackdropEffect, a.settings.HomePanelOpacity = effect, opacity
		a.settingsChanged()
		redraw()
		tt.Frame()
		return tt.Image()
	}
	for _, effect := range []string{"stars", "rain", "leaves", "petals", "snow", skyEffect} {
		plain := shot("", 0)
		shot(effect, 0)
		// Long enough for the effect to fill the window.
		for range 20 * 30 {
			tt.Advance(time.Second / 30)
		}
		// lit is how much light the effect adds to the middle of the window's panels.
		lit := func(opacity float64) (sum int) {
			with := shot(effect, opacity)
			for y := with.Bounds().Dy() / 2; y < with.Bounds().Dy()*9/10; y++ {
				for x := with.Bounds().Dx() / 2; x < with.Bounds().Dx()*9/10; x++ {
					a, b := plain.RGBAAt(x, y), with.RGBAAt(x, y)
					sum += max(int(a.R), int(b.R)) - min(int(a.R), int(b.R))
				}
			}
			return sum
		}
		clear, half, solid := lit(0), lit(0.5), lit(1)
		if clear == 0 || half >= clear*3/4 || half <= clear/4 || solid != 0 {
			t.Errorf("%s adds %d to clear panels, %d to half solid ones and %d to solid ones", effect, clear, half, solid)
		}
	}
}

// A night on the water tells one story: the boats come out and light their lamps,
// a fish goes over for a jar of wine, a big one is landed or lost, and all go home.
func TestInkLandscapeTellsItsStory(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	won, lost, robbed, leapt := 0, 0, 0, 0
	for count := 1; count <= inkBoatsMost; count++ {
		now := sceneMoment{sheet: sheet, choice: sceneChoice{scene: backdropScenes["ink"], speed: 1, amount: 1, boats: count}}
		for round := range 12 {
			night := inkNightOf(round)
			plans := night.plans(count)
			if len(plans) != max(count-1, 1) {
				t.Fatalf("%d plans for %d boats", len(plans), count)
			}
			last := map[float32]inkFigure{}
			gave, drank, fought, big, egret, leaper := 0, 0, 0, 0, 0, 0
			for at := 0.01; at < inkRound; at += 0.2 {
				now.seconds = float64(round)*inkRound + at
				boats := map[float32]inkFigure{}
				for _, f := range now.inkBoats() {
					switch f.kind {
					case inkGoods:
						gave++
					case inkEgret:
						egret++
					case inkLeaper:
						leaper++
					}
					if f.kind != inkFerry && f.kind != inkAngler {
						continue
					}
					// A boat keeps to a row of its own, which its size tells.
					if _, twice := boats[f.size]; twice {
						t.Fatalf("two boats in one row")
					}
					boats[f.size] = f
					seen := f.x > -f.size && f.x < sheet.W+f.size
					if (at < 0.1 || at > inkRound-0.3) && seen {
						t.Errorf("%d boats, night %d: one is there at %.1f", count, round, at)
					}
					if f.y < sheet.H*0.72 || f.y > sheet.H*0.95 {
						t.Fatalf("a boat is not on the water: %+v", f)
					}
					before, ok := last[f.size]
					if ok && math.Abs(float64(f.x-before.x)) > 12 {
						t.Fatalf("%d boats, night %d: one jumps from %.0f to %.0f at %.1f", count, round, before.x, f.x, at)
					}
					if fish := f.load % 10; f.load < 0 || fish > 3 {
						t.Fatalf("%d boats, night %d: %d on board at %.1f", count, round, f.load, at)
					}
					if at > 60 && at < 90 && seen && f.lamp < 0.9 {
						t.Errorf("%d boats, night %d: no lamp burns at %.1f", count, round, at)
					}
					if f.mood > 1.9 {
						drank++
					}
					if f.act >= inkFights && f.act < inkFights+1.1 {
						fought++
					}
					if f.kind == inkAngler && f.load%20 >= inkBig {
						big++
					}
				}
				if len(boats) != count {
					t.Fatalf("%d boats are there, want %d", len(boats), count)
				}
				// Two that pass or meet do not run into each other.
				inSight := func(f inkFigure) bool { return f.x > 0 && f.x < sheet.W }
				for a, one := range boats {
					for b, other := range boats {
						if a < b && inSight(one) && inSight(other) && math.Abs(float64(one.x-other.x)) < float64(a+b)*0.8 && math.Abs(float64(one.y-other.y)) < 12 {
							t.Fatalf("%d boats, night %d: two collide at %.1f", count, round, at)
						}
					}
				}
				last = boats
			}
			if count > 1 && (gave < 20 || drank < 40) || count == 1 && gave+drank > 0 || fought < 80 || big > 0 != night.won || egret > 0 != night.egret || leaper > 0 != night.leaps || egret > 0 && leaper > 0 {
				t.Errorf("%d boats, night %d %+v: gave %d, drank %d, fought %d, big %d, egret %d, leaper %d", count, round, night, gave, drank, fought, big, egret, leaper)
			}
			if night.won {
				won++
			} else {
				lost++
			}
			robbed, leapt = robbed+egret, leapt+leaper
		}
	}
	if won == 0 || lost == 0 || robbed == 0 || leapt == 0 {
		t.Errorf("won %d, lost %d, robbed %d, leapt %d", won, lost, robbed, leapt)
	}
	// Birds come by in the day, and do not always.
	now := sceneMoment{sheet: sheet, seconds: 10, choice: sceneChoice{scene: backdropScenes["ink"], speed: 1, amount: 1}}
	birds := func(seconds float64, night bool) bool {
		now.seconds = seconds
		return slices.ContainsFunc(now.inkFigures(night), func(f inkFigure) bool { return f.kind == inkBird })
	}
	if !birds(10, false) || birds(45, false) || birds(10, true) {
		t.Error("the birds do not come by now and then")
	}
}

// A boat is behind the hills whose feet are nearer than it, and before the others.
func TestInkHillsHideTheBoatsBehindThem(t *testing.T) {
	feet := inkFeet()
	for k, foot := range feet {
		if k > 0 && foot <= feet[k-1] {
			t.Fatalf("the feet %v are not in order, the farthest first", feet)
		}
		near := float32(k+4) / 6
		if inkBehind(foot-0.001) > near {
			t.Errorf("a boat beyond the foot at %v is not hidden", foot)
		}
		if inkBehind(foot+0.001) <= near {
			t.Errorf("a boat before the foot at %v is hidden", foot)
		}
	}
	if inkBehind(0) < 1 {
		t.Error("what is on no row is hidden")
	}
}

func TestFishingBoatsSetting(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	for _, c := range []struct{ kept, want int }{{0, 0}, {1, 1}, {5, 5}, {9, 5}, {-3, 0}} {
		setBackdrop(appSettings{BackdropEffect: "ink", BackdropTunes: map[string]backdropTune{"ink": {Boats: &c.kept}}})
		if got := currentScene.Load().boats; got != c.want {
			t.Errorf("%d boats kept shows %d, want %d", c.kept, got, c.want)
		}
	}
	setBackdrop(appSettings{BackdropEffect: "ink"})
	if got := currentScene.Load().boats; got != inkBoatsUsual {
		t.Errorf("%d boats when none were chosen, want %d", got, inkBoatsUsual)
	}
	// None is kept as such, and leaves the water empty.
	none := 0
	kept, err := json.Marshal(backdropTune{Boats: &none})
	var read backdropTune
	if err != nil || json.Unmarshal(kept, &read) != nil || read.boats() != 0 {
		t.Errorf("no boats are kept as %s", kept)
	}
	now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, choice: sceneChoice{scene: backdropScenes["ink"], speed: 1, amount: 1}}
	for now.seconds = 0; now.seconds < 4*inkRound; now.seconds += 0.5 {
		for _, f := range now.inkBoats() {
			if f.kind != inkLeaper && f.kind != inkRing {
				t.Fatalf("kind %d is on the water after %.1f seconds, with no boats", f.kind, now.seconds)
			}
		}
	}
}

// The effect waits for the first page: while the app opens the last workspace
// nothing of it shows, and then it plays from its beginning, also in a window that
// is not the active one yet. A window that was put away starts it again.
func TestBackdropWaitsForTheFirstPage(t *testing.T) {
	t.Cleanup(func() { backdropOpen = true; setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	run := func(seconds int) {
		for end := a.keyWindow.Now().Add(time.Duration(seconds) * time.Second); a.keyWindow.Now().Before(end); {
			tt.Advance(time.Second / 60)
		}
	}
	ready := a.state
	setBackdrop(appSettings{})
	backdropOpen = false
	a.state = stateLoading
	a.settings.BackdropEffect = "fireworks"
	a.settings.BackdropRests = true
	a.settingsChanged()
	redraw()
	tt.Frame()
	before := backdropClock.seconds
	run(5)
	if backdropOpen || backdropClock.seconds != before || backdropClock.turn == backdropTurn.Load() {
		t.Fatal("the effect plays while the app opens")
	}
	a.state = ready
	redraw()
	run(1)
	if at := backdropClock.seconds; !backdropOpen || at <= 0 || at > 1.2 {
		t.Fatalf("the effect is at %.2f seconds a second after the page came", at)
	}
	run(4)
	if at := backdropClock.seconds; at < 4 {
		t.Fatalf("the effect does not play: %.2f", at)
	}

	// Chosen while the window is not the active one, it waits at its beginning,
	// and not at zero, which shows it well under way.
	tt.SetWindowActive(false)
	a.settings.BackdropEffect = "lanterns"
	a.settingsChanged()
	redraw()
	run(3)
	if at := backdropClock.seconds; at <= 0 || at > 0.1 {
		t.Errorf("an effect that rests waits at %.2f seconds", at)
	}
	tt.SetWindowActive(true)
	run(3)
	if at := backdropClock.seconds; at < 2 || at > 3.2 {
		t.Errorf("it is at %.2f seconds, 3 after the window became active", at)
	}

	hideWindowForTray(&trayCloseTestWindow{})
	run(1)
	if at := backdropClock.seconds; at > 1.2 {
		t.Errorf("a window opened again goes on at %.2f seconds", at)
	}
}

// Each effect plays from its beginning whenever it is chosen: next to nothing is
// there at first, what comes sets out from the window's edge, and it fills up.
func TestBackdropPlaysFromItsBeginning(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	choose := func(effect string) {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		redraw()
		tt.Frame()
	}
	run := func(seconds int) {
		for range seconds * 60 {
			tt.Advance(time.Second / 60)
		}
	}
	for _, effect := range []string{"stars", "rain", "snow", "lanterns", "ink", "stars"} {
		choose(effect)
		if at := backdropClock.seconds; at <= 0 || at > 0.3 {
			t.Errorf("%s starts at %.2f seconds", effect, at)
		}
		run(3)
		at := backdropClock.seconds
		a.settings.BackdropTunes = map[string]backdropTune{effect: {Amount: 1.5}}
		a.settingsChanged()
		run(1)
		if backdropClock.seconds < at {
			t.Errorf("%s starts again with another amount", effect)
		}
	}
	sheet := ui.Rect{W: 1280, H: 800}
	for _, effect := range []string{"snow", "petals", "leaves", "bubbles", "fireflies"} {
		scene := backdropScenes[effect]
		count := func(seconds float64) int {
			now := sceneMoment{sheet: sheet, seconds: seconds, choice: sceneChoice{scene: scene, speed: 1, amount: 1, lie: 6}}
			return len(scene.layOut(now, nil))
		}
		if first, soon, later, full := count(0.05), count(6), count(20), count(400); first > full/20 || soon <= first || later <= soon || full < later || full < count(0)/2 {
			t.Errorf("%s has %d at first, %d soon, %d later and %d in full", effect, first, soon, later, full)
		}
	}
}
