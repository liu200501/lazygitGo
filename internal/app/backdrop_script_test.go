package app

import (
	"context"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/medieval"
	"github.com/FleetingEcho/lazygitGo/internal/app/effects/space"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func medievalSource(t testing.TB) string {
	t.Helper()
	return cleanEffectSource(medievalExample)
}

// waitsForScripts has the window wait for a drawn effect as long as it takes.
func waitsForScripts(t testing.TB) {
	kept := scriptPatience
	scriptPatience = time.Minute
	t.Cleanup(func() { scriptPatience = kept })
}

// An effect of the app is the same, to the last pixel on amd64, compiled in as it is run
// step by step from its code in the dialog: in either theme, on the GPU's way and the other,
// at any time, in the window and in a panel of it.
func TestExamplesAreTheAppsOwnEffects(t *testing.T) {
	for _, effect := range []struct {
		name, source string
		own          func() *scriptProgram
	}{{"medieval", medievalExample, medievalEffect}, {"lanterns", lanternExample, lanternEffect}, {"space", spaceExample, spaceEffect}} {
		t.Run(effect.name, func(t *testing.T) { sameAsAlone(t, cleanEffectSource(effect.source), effect.own()) })
	}
}

func sameAsAlone(t *testing.T, source string, own *scriptProgram) {
	skipsUnderRace(t)
	waitsForScripts(t)
	// Other processors than amd64 may multiply and add in one step in the app's own
	// code, which rounds once. A script takes the two one by one, so a few edges differ.
	allowed := 0
	if runtime.GOARCH != "amd64" {
		allowed = 500 // of 2304000 values
	}
	before := shadersRun
	t.Cleanup(func() { shadersRun = before })
	for _, look := range []struct {
		name      string
		dark, gpu bool
	}{{"day", false, false}, {"night", true, false}, {"day on the GPU", false, true}, {"night on the GPU", true, true}} {
		t.Run(look.name, func(t *testing.T) {
			shadersRun = func(*ui.Painter) bool { return look.gpu }
			program, err := readScript(context.Background(), source)
			if err != nil {
				t.Fatal(err)
			}
			if err := program.compile(func() {}); err != nil {
				t.Fatal(err)
			}
			if program.rate != own.rate {
				t.Errorf("it shows %v pictures in a second", program.rate)
			}
			var now sceneMoment
			var part ui.Rect
			var strength float32
			painted := 0
			// Each has a window of its own, as what one draws leaves traces in what
			// the renderer keeps.
			window := func(paint func(p *ui.Painter)) *ui.Tester {
				own.forget()
				tt := ui.NewTester(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
						painted++
						p.AnimationFrameRate(backdropRate) // so that the next frame paints again
						if now.seconds >= 0 {
							paint(p)
						}
					})
				}, 960, 600)
				now.seconds = -1
				tt.SetDark(look.dark)
				tt.Frame()
				return tt
			}
			moment := func(p *ui.Painter) scriptMoment {
				moment := scriptNow(p, p.Theme(), now.sheet, now.run(), now.choice.amount)
				moment.resting, moment.seed, moment.space = now.seconds == 0, now.choice.seed, space.Chosen
				moment.rise = lanternRise{way: "up", turn: int64(painted), seconds: now.seconds}
				return moment
			}
			builtIn := window(func(p *ui.Painter) { own.show(p, now.sheet, part, moment(p), strength) })
			alone := window(func(p *ui.Painter) {
				if err := program.ready(p, moment(p)); err != nil {
					t.Error(err)
				}
				clipPaint(p, part, panelRadius(p, part, now.sheet), func() { program.paint(p, now.sheet, part, strength) })
			})
			random := rand.New(rand.NewPCG(1, 2))
			for round := range 8 {
				now = sceneMoment{sheet: ui.Rect{W: 960, H: float32(400 + 200*(round%2))}, seconds: random.Float64() * 3000,
					choice: sceneChoice{speed: 1, amount: []float64{1, 1, minTune, maxTune}[round%4], seed: random.IntN(1 << 30)}}
				if round == 0 {
					now.seconds = 0
				}
				part, strength = now.sheet, 1
				if round%3 == 2 {
					part, strength = ui.Rect{X: 40.5, Y: 60, W: 500, H: 300}, 0.4
				}
				var pictures [2][]byte
				for i, tt := range []*ui.Tester{builtIn, alone} {
					before := painted
					if tt.Advance(time.Second); painted == before {
						t.Fatal("it was not painted again")
					}
					pictures[i] = append(pictures[i], tt.Image().Pix...)
				}
				differ, plain := 0, true
				for i, v := range pictures[0] {
					if v != pictures[1][i] {
						differ++
					}
					plain = plain && v == pictures[0][i%4]
				}
				if differ > allowed || plain {
					t.Errorf("at %.1f of seed %d: %d of %d values differ, plain %v", now.seconds, now.choice.seed, differ, len(pictures[0]), plain)
				}
				if dir := os.Getenv("MYGO_SHOTS"); dir != "" && round == 1 && look.gpu {
					saveScreenshot(t, dir, "alone-"+strings.ReplaceAll(t.Name(), "/", "-")+"-"+strings.ReplaceAll(look.name, " ", "-"), alone)
				}
			}
			t.Logf("a picture takes up to %d steps", program.steps)
		})
	}
}

// It passes the check in a process of its own, and is added like any other effect.
func TestMedievalAloneIsAccepted(t *testing.T) {
	checksEffectsApart(t)
	source := medievalSource(t)
	began := time.Now()
	program, err := buildEffect(context.Background(), source, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("checked in %v", time.Since(began))
	if program.flash != flashSteady {
		t.Errorf("it is %s", program.flash)
	}
	setting, err := saveCustomEffect("", "Mine", source, program)
	if err != nil {
		t.Fatal(err)
	}
	if scene := sceneFor(setting); scene == nil || scene.rate != medieval.Rate {
		t.Errorf("the scene is %+v", scene)
	}
	customEffects.Lock()
	customEffects.read, customEffects.list = false, nil
	list := readCustomEffects()
	customEffects.Unlock()
	if len(list) != 1 || list[0].source != source || list[0].flash != flashSteady {
		t.Errorf("read again: %d effects", len(list))
	}
	began = time.Now()
	if _, err := buildEffect(context.Background(), source, flashSteady); err != nil {
		t.Fatal(err)
	}
	t.Logf("checked again in %v", time.Since(began))
}

// The example in the prompt works, and can be seen.
func TestDrawnExample(t *testing.T) {
	waitsForScripts(t)
	checksEffectsApart(t)
	program, err := buildEffect(context.Background(), effectDrawing, "")
	if err != nil || program.flash != flashSteady {
		t.Fatalf("%+v, %v", program, err)
	}
	if !strings.Contains(effectDrawPrompt(), effectDrawing) || !strings.Contains(effectDrawPrompt(), scriptDraw) {
		t.Error("the prompt does not show it")
	}
	for _, dark := range []bool{true, false} {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Draw(func(p *ui.Painter, r ui.Rect) {
				program.paintScript(p, r, r, 0, scriptNow(p, p.Theme(), r, 33, 1), 1)
			})
		}, 960, 600)
		tt.SetDark(dark)
		tt.Frame()
		if program.fault != "" {
			t.Fatal(program.fault)
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, map[bool]string{true: "mill-night", false: "mill-day"}[dark], tt)
		}
	}
}

// The preview fills the screen, plays on there, and Escape goes back to the dialog.
func TestEffectPreviewFullScreen(t *testing.T) {
	waitsForScripts(t)
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	a.openEffectEditor("")
	h.refresh()
	a.enterEffectFull()
	h.refresh()
	if view := a.effectEditor.preview; !view.full || h.tester.HasText("+10 s") && a.effectPlays() {
		t.Error("there is an effect to see without any code")
	}
	a.leaveEffectFull()
	a.effectEditor.source = medievalExample
	h.refresh()
	h.tester.Advance(effectTyping + time.Millisecond)
	h.refresh()
	if !a.effectEditor.checking || !h.tester.HasText(tr("Checking the code…")) {
		t.Error("nothing says that the code is being checked")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "effect-checking", h.tester)
	}
	h.waitFor(t, "effect", a.effectReady)
	h.refresh()
	view := &a.effectEditor.preview
	h.clickButton(t, "View full screen")
	h.refresh()
	for range 10 {
		h.tester.Advance(time.Second / 10)
	}
	if script := a.effectEditor.program.script; !view.full || script.frame == nil || script.shown.w < 1000 {
		t.Fatalf("full %v, drawn for a width of %v", view.full, script.shown.w)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "effect-full", h.tester)
	}
	h.tester.MoveTo(ui.Point{}) // Escape would first close the button's tooltip
	for _, want := range []bool{true, false} {
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if view.full || a.effectEditor.open != want {
			t.Fatalf("full %v, open %v, want the dialog open: %v", view.full, a.effectEditor.open, want)
		}
		if want {
			for range 10 {
				h.tester.Advance(time.Second / 10)
			}
			if w := a.effectEditor.program.script.shown.w; w > 600 {
				t.Errorf("the small preview does not play again: %v wide", w)
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, "effect-small", h.tester)
			}
		}
	}
}

// The country is one of the app's own effects, to choose without any code.
func TestMedievalIsBuiltIn(t *testing.T) {
	if !slices.Contains(backdropEffects[:], [2]string{"country", "Medieval country"}) || sceneFor("country") == nil {
		t.Error("it is not in the list")
	}
}

// drawnEffect is a small effect with code of its own in its function.
func drawnEffect(top, code string) string {
	return "package main\n\nimport \"draw\"\n\n" + top + "\n\nfunc Effect(c *draw.Canvas) {\n" + code + "\n}\n"
}

// What is wrong with a drawn effect is found in the other process, with its line, and
// soon. None of them can keep it from ending.
func TestDrawnEffectsAreHeldBack(t *testing.T) {
	checksEffectsApart(t)
	const shade = "c.Shade(`package main\nvar Strength float\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\tv := 0.0\n\tfor i := 0; i < 500; i++ { v += sin(pos.x+float(i)) }\n\treturn vec4(v)*Strength\n}`, draw.Rect{W: c.W, H: c.H}, nil)"
	for _, c := range []struct{ name, top, code, want string }{
		{"works", "", "c.Box(draw.Rect{X: 10, Y: 10, W: 50, H: 50}, 4, draw.Hex(\"#ff0000\"))", ""},
		{"no end", "", "\tfor {\n\t}", "Line 8: It works for too long"},
		{"no end later", "", "if c.Time > 500 { for {} }", "It works for too long"},
		{"no end at the start", "var x = f()\nfunc f() int { for {}; return 1 }", "", "It works for too long"},
		{"memory", "var kept [][]float64", "kept = append(kept, make([]float64, 200_000))", "too much memory"},
		{"recursion", "func f(n int) int { return f(n+1) }", "f(0)", "call each other too often"},
		{"past the end", "", "x := []int{1}\n_ = x[c.Seed%7+3]", "There is no element"},
		{"files", "import \"os\"", "os.Exit(1)", "no package os"},
		{"many shapes", "", "for range 50_000 { c.Circle(5, 5, 5, draw.Hex(\"#ffffff\")) }", "draws too much"},
		{"large shapes", "", "for range 200 { c.Box(draw.Rect{W: c.W, H: c.H}, 0, draw.Hex(\"#ffffff\")) }", "draws too much"},
		{"far shapes", "", "z := 0.0\nc.Circle(1/z, 5, 5, draw.Hex(\"#ffffff\"))\nc.Fill([]draw.Point{{z/z, 0}, {1e300, 1}, {5, 5}}, draw.Color{})", ""},
		{"many pictures", "var p = [9]*draw.Picture{f(), f(), f(), f(), f(), f(), f(), f(), f()}\nfunc f() *draw.Picture { return draw.NewPicture(9, 9, func(c *draw.Canvas) {}) }", "", "too many or too large pictures"},
		{"a large picture", "var p = draw.NewPicture(4096, 4096, func(c *draw.Canvas) {})", "", "too many or too large pictures"},
		{"a late picture", "", "draw.NewPicture(9, 9, func(c *draw.Canvas) {})", "NewPicture is for a variable"},
		{"a picture of itself", "var p *draw.Picture = make1()\nvar q *draw.Picture\nfunc make1() *draw.Picture { return draw.NewPicture(9, 9, func(c *draw.Canvas) { c.Draw(q, draw.Rect{W: 9, H: 9}, draw.Rect{W: 9, H: 9}, 1, false) }) }", "", "not there yet"},
		{"an old canvas", "var old *draw.Canvas", "if old != nil { old.Circle(5, 5, 5, draw.Color{}) }\nold = c", "This canvas is done with"},
		{"no color", "", "c.Circle(5, 5, 5, draw.Hex(\"red\"))", "red is no color"},
		{"a costly shader", "", shade, "at most 400 steps"},
		{"a shader too costly to compile", "", strings.Replace(shade, "500", "50_000", 1), "In this shader"},
		{"a faint shader", "", strings.NewReplacer("var Strength float", "", ")*Strength", ")", "500", "5").Replace(shade), "needs a var Strength"},
		{"a shader that is no code", "", "c.Shade(`package main\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn nope\n}`, draw.Rect{W: 5, H: 5}, nil)", "In this shader: Line 3"},
		{"no function", "", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			source, began := drawnEffect(c.top, c.code), time.Now()
			if c.name == "no function" {
				source, c.want = "package main\nimport \"draw\"\nvar c draw.Color\n", "func Effect(c *draw.Canvas)"
			}
			_, err := buildEffect(context.Background(), source, "")
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("%v, want %q", err, c.want)
			}
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("it took %v", took)
			}
		})
	}
}

// One that flashes is told from one that does not.
func TestDrawnEffectsThatFlash(t *testing.T) {
	checksEffectsApart(t)
	program, err := buildEffect(context.Background(), drawnEffect("import \"math\"", "if math.Mod(c.Time, 0.2) < 0.1 { c.Box(draw.Rect{W: c.W, H: c.H}, 0, draw.Hex(\"#ffffff\")) } else { c.Box(draw.Rect{W: c.W, H: c.H}, 0, draw.Hex(\"#000000\")) }"), "")
	if err != nil || program.flash != flashFound {
		t.Errorf("%+v, %v", program, err)
	}
}

// The window never waits for long, nor holds much, whatever the code does.
func TestDrawnEffectsLeaveTheWindowAlone(t *testing.T) {
	skipsUnderRace(t)
	program, err := readScript(context.Background(), drawnEffect("", "x := 0.0\nfor i := range 180_000 { x += float64(i) }\nc.Circle(x, 5, 5, draw.Hex(\"#ffffff\"))"))
	if err != nil {
		t.Fatal(err)
	}
	effect := &effectProgram{script: program}
	longest, seconds := time.Duration(0), 0.0
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrameRate(backdropRate)
			seconds += 0.05
			began := time.Now()
			effect.paintScript(p, r, r, 0, scriptNow(p, p.Theme(), r, seconds, 1), 1)
			longest = max(longest, time.Since(began))
		})
	}, 640, 400)
	for range 40 {
		tt.Advance(time.Second / 20)
	}
	if effect.fault != "" || longest > 100*time.Millisecond {
		t.Errorf("it waited %v, fault %q", longest, effect.fault)
	}
}

// Reset asks first, and then has the code of the saved effect again, or none for a new
// one. Without a change there is nothing to reset.
func TestEffectCodeIsReset(t *testing.T) {
	h := menuTestApp(t)
	checksEffectsApart(t)
	a := h.app
	program, err := buildEffect(context.Background(), effectExample, "")
	if err != nil {
		t.Fatal(err)
	}
	setting, err := saveCustomEffect("", "Lights", effectExample, program)
	if err != nil {
		t.Fatal(err)
	}
	const typed = "package main\n// half done"
	for _, from := range []struct{ setting, saved string }{{"", ""}, {setting, effectExample}} {
		a.closeEffectEditor()
		h.refresh()
		a.openEffectEditor(from.setting)
		h.refresh()
		if _, ok := h.tester.Find("Reset"); ok {
			t.Error("there is nothing to reset yet")
		}
		a.effectEditor.source = typed
		h.refresh()
		for _, button := range []string{"Cancel", "Reset"} {
			h.clickButton(t, "Reset")
			h.refresh()
			if a.confirm == nil || a.effectEditor.source != typed {
				t.Fatalf("it does not ask first: %q", a.effectEditor.source)
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, "effect-reset", h.tester)
			}
			if button == "Cancel" {
				a.cancelConfirm()
			} else {
				a.acceptConfirm()
			}
			h.refresh()
			want := typed
			if button == "Reset" {
				want = from.saved
			}
			if cleanEffectSource(a.effectEditor.source) != cleanEffectSource(want) || !a.effectEditor.open {
				t.Errorf("after %s the code is %q", button, a.effectEditor.source)
			}
		}
		h.tester.Advance(time.Millisecond)
		if got := a.jsonEditors[&a.effectEditor.source].state.Buffer.String(); cleanEffectSource(got) != cleanEffectSource(from.saved) {
			t.Errorf("the field still shows %q", got)
		}
	}
}
