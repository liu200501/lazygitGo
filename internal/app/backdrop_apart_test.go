package app

import (
	"context"
	"image"
	"runtime"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tests see the country in the first picture.
func init() { scriptPatience = time.Minute }

// peakMemory is how much more memory do takes at most, in MB, and how much it keeps.
func peakMemory(do func()) (peak, kept int) {
	heap := func() int {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int(m.HeapAlloc >> 20)
	}
	runtime.GC()
	before := heap()
	stop, most := make(chan struct{}), make(chan int)
	go func() {
		highest := before
		for {
			select {
			case <-stop:
				most <- highest
				return
			case <-time.After(2 * time.Millisecond):
				highest = max(highest, heap())
			}
		}
	}()
	do()
	close(stop)
	peak = <-most - before
	runtime.GC()
	return peak, heap() - before
}

// drawApart is a picture of w by h pixels, drawn on any goroutine. paint draws it with
// its corner at left and top, where part shows.
func drawApart(w, h int, paint func(p *ui.Painter, left, top float32, part ui.Rect)) (*image.RGBA, error) {
	whole := image.NewRGBA(image.Rect(0, 0, w, h))
	for _, part := range apartParts(w, h) {
		if err := drawPart(whole, part, paint); err != nil {
			return nil, err
		}
	}
	return whole, nil
}

// Drawn away from the window, a picture is what a canvas would hold: clear around the
// shapes, and as strong where they let through what is under them.
func TestPicturesDrawnApartAreClear(t *testing.T) {
	const w, h = 700, 560 // of four parts
	paint := func(p *ui.Painter, left, top float32, _ ui.Rect) {
		for i := range 20 {
			p.Fill(ui.Rect{X: left + float32(30*i), Y: top + float32(12*i%200), W: 26, H: 40}, s.RGBA(90, 60, 30, 0.7), 6)
		}
		var path ui.Path
		path.MoveTo(left+300, top+40).LineTo(left+680, top+500).LineTo(left+420, top+530)
		p.FillPath(path.Close(), s.RGBA(200, 40, 20, 0.35))
		p.FillRadialGradient(ui.Rect{X: left + 60, Y: top + 60, W: 460, H: 460}, ui.RadialGradient{Stops: []ui.GradientStop{{Color: s.RGBA(255, 200, 90, 0.5), At: 0}, {Color: s.RGBA(255, 200, 90, 0), At: 0.7}}}, 230)
	}
	apart, err := drawApart(w, h, paint)
	if err != nil {
		t.Fatal(err)
	}
	if at := apart.RGBAAt(w-1, 0); at.A != 0 {
		t.Errorf("the corner is %v, not clear", at)
	}
	bitmap, canvas := ui.NewBitmap(apart), ui.NewCanvas(w, h)
	shown := func(on bool) []byte {
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(40, 160, 90))).Draw(func(p *ui.Painter, r ui.Rect) {
				of := bitmap
				if on {
					canvas.Draw(p, func(cp *ui.Painter) { paint(cp, 0, 0, r) })
					of = canvas.Bitmap()
				}
				p.ImageRegion(of, ui.Rect{W: w, H: h}, ui.Rect{W: w, H: h}, ui.ImageOptions{})
			})
		}, w, h)
		tt.Frame()
		return tt.Image().Pix
	}
	most := 0
	want := shown(true)
	for i, v := range shown(false) {
		most = max(most, int(v)-int(want[i]), int(want[i])-int(v))
	}
	if t.Logf("they differ by %d of 255 at most", most); most > 4 {
		t.Errorf("they differ by %d of 255", most)
	}
}

// Shapes that do not fit in what the window keeps for them once took a layer as large
// as the picture for each run of them, some gigabytes in all.
func TestLargeShapesTakeLittleMemory(t *testing.T) {
	waitsForScripts(t)
	shapes := func(where string) string {
		draw := "\tfor i := range 55 {\n\t\tx := float64(i)\n\t\tc.Fill([]draw.Point{{0, x}, {c.W, 0}, {c.W / 2 + x, c.H}}, draw.RGBA(20, 120, 50, 0.05))\n\t\tc.Box(draw.Rect{x * 9, 0, 5, 5}, 0, draw.RGBA(255, 0, 0, 1))\n\t}\n"
		if where == "picture" {
			return "package main\n\nimport \"draw\"\n\nvar land = draw.NewPicture(3000, 2000, func(c *draw.Canvas) {\n" + draw + "})\n\nfunc Effect(c *draw.Canvas) {\n\tc.Draw(land, draw.Rect{0, 0, 3000, 2000}, draw.Rect{0, 0, c.W, c.H}, 1, false)\n}\n"
		}
		return "package main\n\nimport \"draw\"\n\nfunc Effect(c *draw.Canvas) {\n" + draw + "}\n"
	}
	// In the window, they are refused when the effect is checked.
	program, err := readScript(context.Background(), shapes("window"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newScriptTrial(program, false); err == nil || !strings.Contains(err.Error(), "large shapes") {
		t.Errorf("it is accepted: %v", err)
	}
	for _, where := range []string{"picture", "window"} {
		program, err := buildScript(context.Background(), shapes(where), flashSteady)
		if err != nil {
			t.Fatal(err)
		}
		var tt *ui.Tester
		peak, kept := peakMemory(func() {
			tt = ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					program.paintScript(p, r, r, 0, scriptNow(p, p.Theme(), r, 5, 1), 1)
				})
			}, 1920, 1200)
			tt.Frame()
		})
		if program.fault != "" {
			t.Errorf("%s: %s", where, program.fault)
		}
		if soft := program.script.soft != nil; soft != (where == "window") {
			t.Errorf("%s: soft is %v", where, soft)
		}
		t.Logf("%s: at most %d MB, %d MB kept", where, peak, kept)
		if peak > 300 || kept > 160 {
			t.Errorf("%s: it takes %d MB, and keeps %d MB", where, peak, kept)
		}
		runtime.KeepAlive(tt)
	}
}
