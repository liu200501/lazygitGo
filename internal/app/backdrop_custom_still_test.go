package app

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stillEffect has a ground of stripes, and a lamp that goes across it.
const stillEffect = `package main

var Time float
var Size vec2

func Still(pos vec2) vec4 {
	glow := 0.0
	for i := 0; i < 400; i++ {
		glow += 0.0001
	}
	return vec4(0, step(Size.x/2, pos.x)+glow*0, 0, 1)
}

func Effect(pos vec2) vec4 {
	return vec4(1, 0, 0, step(length(pos-vec2(20+Time, 20)), 10))
}
`

func TestReadEffectWithStill(t *testing.T) {
	code, err := readEffectCode(stillEffect)
	if err != nil || code.still == "" || code.stillCost < 400 || code.cost > 100 {
		t.Fatalf("%d and %d steps, %v", code.cost, code.stillCost, err)
	}
	if code, err := readEffectCode(effectExample); err != nil || code.still != "" || len(code.shaders()) != 1 {
		t.Fatalf("one without it: %q, %v", code.still, err)
	}
	_, err = readEffectCode("package main\nvar Time float\nfunc sway() float { return sin(Time) }\nfunc Still(pos vec2) vec4 { return vec4(sway()) }\nfunc Effect(pos vec2) vec4 { return vec4(sway()) }\n")
	var known *effectError
	if !errors.As(err, &known) || known.line != 3 || !strings.Contains(known.text, "Time") {
		t.Errorf("a ground that moves: %v", err)
	}
}

// The ground is there at once, then sharp, and is not drawn again after that. What
// moves lies over it.
func TestStillIsDrawnOnce(t *testing.T) {
	checksEffectsApart(t)
	program, err := buildEffect(context.Background(), stillEffect, "")
	if err != nil || program.still == nil || program.flash != flashSteady {
		t.Fatalf("%+v, %v", program, err)
	}
	seconds := 0.0
	tester := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.RGB(0, 0, 0), 0)
			program.paint(p, r, seconds, 1, 1)
			p.AnimationFrameRate(backdropRate)
		})
	}, 200, 100)
	defer tester.Close()
	// The work of a picture is enough for a part of it.
	first := tester.Image()
	if program.still.sharp != nil {
		t.Fatal("all of it is drawn in one picture")
	}
	greener := func(picture image.Image, x, y int) bool {
		c := color.RGBAModel.Convert(picture.At(x*picture.Bounds().Dx()/200, y*picture.Bounds().Dy()/100)).(color.RGBA)
		return c.G > 200 && c.R < 50
	}
	if !greener(first, 180, 80) || greener(first, 20, 80) {
		t.Error("no ground in the first picture")
	}
	pictures := 0
	for ; program.still.sharp == nil && pictures < 3*stillSittings; pictures++ {
		tester.Advance(time.Second / backdropRate)
		tester.Frame()
	}
	if program.still.sharp == nil {
		t.Fatal("it is never done")
	}
	if w, h := program.still.sharp.Size(); w < 200 || h < 100 {
		t.Errorf("the finished one is %d×%d", w, h)
	}
	if program.still.pieces != nil {
		t.Error("the pieces stay")
	}
	sharp := program.still.sharp
	seconds = 100
	tester.Advance(time.Second / backdropRate)
	last := tester.Image()
	if program.still.sharp != sharp {
		t.Error("it is drawn again")
	}
	for _, x := range []int{102, 150, 197} {
		if !greener(last, x, 80) {
			t.Errorf("no ground at %d", x)
		}
	}
	if greener(last, 97, 80) {
		t.Error("the edge is not sharp")
	}
	if greener(last, 140, 20) || !greener(last, 170, 20) {
		t.Error("what moves is not over the ground")
	}
}

// The look for flashes takes no time of the compiler's.
func TestSlowEffectsCanBeTriedAgain(t *testing.T) {
	checksEffectsApart(t)
	kept := effectCheckTime
	t.Cleanup(func() { effectCheckTime = kept })
	effectCheckTime = time.Millisecond
	_, err := buildEffect(context.Background(), effectExample, "")
	var known *effectError
	if !errors.As(err, &known) || !known.slow {
		t.Fatalf("out of time: %v", err)
	}
}

func TestEffectPreviewPlays(t *testing.T) {
	view := effectPreview{speed: 2, amount: 1}
	at := time.Unix(1000, 0)
	step := func(still, calm bool) float64 {
		at = at.Add(100 * time.Millisecond)
		return view.play(at, still, calm)
	}
	near := func(got, want float64) bool { return got > want-0.001 && got < want+0.001 }
	if first, second := step(false, false), step(false, false); first != 0 || !near(second, 0.2) {
		t.Errorf("%v then %v", first, second)
	}
	if got := step(false, true); !near(got, 0.3) {
		t.Errorf("one that must stay calm is at %v", got)
	}
	view.skip(60)
	if got := step(true, false); !near(got, 60.3) {
		t.Errorf("with motion off it is at %v", got)
	}
}

func TestEffectSharpness(t *testing.T) {
	screen := effectScreen{w: 1920, h: 1080, scale: 1, gpu: true}
	for _, c := range []struct {
		name        string
		cost, still int
		soft        bool
		want        []string
	}{
		{"light", 100, 0, false, []string{"Effect is sharp"}},
		{"heavy", 57_000, 0, true, []string{"Effect is drawn at", "function Still"}},
		{"heavy ground", 600, 50_000, false, []string{"Effect is sharp", "Still is sharp"}},
		{"both", 20_000, 50_000, true, []string{"Effect is drawn at", "Still is sharp"}},
	} {
		program := &effectProgram{cost: c.cost}
		if c.still > 0 {
			program.still = &effectStill{cost: c.still}
		}
		got := program.sharpness(screen)
		if got.soft != c.soft {
			t.Errorf("%s: %+v", c.name, got)
		}
		for _, want := range c.want {
			if !strings.Contains(got.lines, want) {
				t.Errorf("%s: %q lacks %q", c.name, got.lines, want)
			}
		}
	}
}
