package app

import (
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// In a light theme the effect shows as strongly as the user chose, which is a little
// more than half until then, and on a panel no more than that.
func TestBackdropStrengthInLight(t *testing.T) {
	var shown []float32
	scene := *backdropScenes["country"]
	scene.paint = func(_ *ui.Painter, _ ui.Rect, _ sceneMoment, _ [4]s.Color, strength float32) {
		shown = append(shown, strength)
	}
	sheet, before, clock, paused, kept := ui.Rect{W: 800, H: 600}, backdropSheet, backdropClock, backdropPaused, backdropSettings
	t.Cleanup(func() {
		backdropSheet, backdropClock, backdropPaused = before, clock, paused
		setBackdrop(kept)
	})
	least, some, most, far := 0.2, 0.7, 1.0, 9.0
	for _, c := range []struct {
		chosen      *float64
		page, panel float32
	}{{nil, 0.55, 0.4}, {&least, 0.2, 0.2}, {&some, 0.7, 0.4}, {&most, 1, 0.4}, {&far, 1, 0.4}} {
		setBackdrop(appSettings{BackdropEffect: "country", BackdropInLight: true, BackdropTunes: map[string]backdropTune{"country": {Day: c.chosen}}})
		shown = nil
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
				choice := &sceneChoice{name: "country", scene: &scene, speed: 1, amount: 1}
				// It has long come up.
				backdropClock.turn, backdropClock.seconds = backdropTurn.Load(), 60
				backdropSheet, backdropPaused = sheet, true
				drawScene(p, false, sheet, choice, backdropDay())
				drawScene(p, false, ui.Rect{X: 100, Y: 100, W: 300, H: 200}, choice, 0.3)
				drawScene(p, true, sheet, choice, 1)
			})
		}, 800, 600)
		tt.Frame()
		tt.Close()
		if len(shown) < 3 || shown[0] != c.page || shown[1] != c.panel || shown[2] != 1 {
			t.Errorf("behind the page, on a panel and at night it shows with %v, not %v", shown, c)
		}
	}
	for effect, want := range map[string]float64{"stars": 0.55, "rain": 0.8, "country": 0.55, "fireworks": 0.55, "snow": 0.85} {
		if got := (backdropTune{}).day(effect); got != want {
			t.Errorf("%s shows with %v until the user chooses", effect, got)
		}
	}
}

// The user sets it below the switch for light themes, for each effect on its own.
func TestBackdropStrengthSetting(t *testing.T) {
	kept := backdropSettings
	t.Cleanup(func() { setBackdrop(kept) })
	a := newApp(fakeOpener{})
	a.settings.BackdropEffect = "country"
	a.settingsChanged()
	tt := ui.NewTester(func() { ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.appearanceSettings) }, 900, 1800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if tt.HasText("Strength in light themes") {
		t.Error("it can be set while the effect is hidden")
	}
	a.settings.BackdropInLight = true
	a.settingsChanged()
	redraw()
	tt.Frame()
	// The slider is right of what it says.
	says, ok := tt.Find("55%")
	if !ok {
		t.Fatal("no strength shows")
	}
	tt.ClickAt(ui.Point{X: says.X + 42 + 8 + 179, Y: says.Y + says.H/2})
	tt.Frame()
	if got := a.settings.BackdropTunes["country"].day("country"); got != 1 || backdropDay() != 1 {
		t.Errorf("the slider's end sets %v", got)
	}
	if got := a.settings.BackdropTunes["stars"].day("stars"); got != 0.55 {
		t.Errorf("the stars change too, to %v", got)
	}
}

// What the GPU draws can be drawn by the Tester too.
func TestCountryShaders(t *testing.T) {
	skipsUnderRace(t)
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	shots, frames := os.Getenv("MYGO_SHOTS"), 30
	if shots != "" {
		frames = 5 * 30
	}
	for _, effect := range []string{"country"} {
		a, tt, _ := newScreenshotHarness(t, true)
		a.settings.BackdropInLight = true
		for _, dark := range []bool{true, false} {
			tt.SetDark(dark)
			picture := func(effect string) int {
				a.settings.BackdropEffect = effect
				a.settingsChanged()
				redraw()
				for range frames {
					tt.Advance(time.Second / 30)
				}
				sum := 0
				for _, v := range tt.Image().Pix {
					sum += int(v)
				}
				return sum
			}
			if picture("") == picture(effect) {
				t.Errorf("%s does not show, dark %v", effect, dark)
			}
			if shots != "" {
				name := effect + "-light"
				if dark {
					name = effect + "-dark"
				}
				saveScreenshot(t, shots, name, tt)
			}
		}
	}
}
