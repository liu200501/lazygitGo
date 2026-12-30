package app

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func glyphInkCenter(tester *ui.Tester, bounds ui.Rect, want s.Color) (float32, float32, bool) {
	want = want.SRGB()
	minX, minY, maxX, maxY := bounds.X+bounds.W, bounds.Y+bounds.H, float32(-1), float32(-1)
	image := tester.Image()
	count := 0
	for y := max(int(bounds.Y), 0); y < min(int(bounds.Y+bounds.H), image.Bounds().Dy()); y++ {
		for x := max(int(bounds.X), 0); x < min(int(bounds.X+bounds.W), image.Bounds().Dx()); x++ {
			r, g, b, _ := image.At(x, y).RGBA()
			if colorChannelDelta(uint8(r>>8), want.R) <= 16 &&
				colorChannelDelta(uint8(g>>8), want.G) <= 16 &&
				colorChannelDelta(uint8(b>>8), want.B) <= 16 {
				count++
				px, py := float32(x)+0.5, float32(y)+0.5
				if px < minX {
					minX = px
				}
				if px > maxX {
					maxX = px
				}
				if py < minY {
					minY = py
				}
				if py > maxY {
					maxY = py
				}
			}
		}
	}
	if count == 0 {
		return 0, 0, false
	}
	// Dots occupy a full glyph box. Comparing the ink's bounding rectangle is
	// valid for both the horizontal and rotated ellipsis.
	return (minX + maxX) / 2, (minY + maxY) / 2, true
}

func TestPaneSplitCentersEllipsisWithinGrip(t *testing.T) {
	for _, test := range []struct {
		name     string
		vertical bool
	}{
		{name: "top/bottom", vertical: true},
		{name: "left/right", vertical: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.settings.Theme = "Nord"
			theme := themeForSettings(a.settings, false)
			height := float32(72)
			tester := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme)
				paneSplitWithGrip(&height, test.vertical, false,
					func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Label("Commit message") },
					func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Label("Changed files") },
				).Style(s.Width(s.Fill), s.Height(s.Fill))
			}, 360, 240)
			t.Cleanup(tester.Close)
			tester.Frame()

			var grip ui.Rect
			for _, node := range tester.AccessAll() {
				if node.Name == "Drag to resize" {
					grip = node.Bounds
					break
				}
			}
			if grip.W == 0 || grip.H == 0 {
				t.Fatal("pane grip is missing")
			}
			// The grip runs the whole divider; its button sits at the middle,
			// wider than the strip the pointer takes hold of.
			button := ui.Rect{X: grip.X + grip.W/2 - paneResizeGripWidth/2, Y: grip.Y + grip.H/2 - paneResizeGripLength/2,
				W: paneResizeGripWidth, H: paneResizeGripLength}
			if test.vertical {
				button = ui.Rect{X: grip.X + grip.W/2 - paneResizeGripLength/2, Y: grip.Y + grip.H/2 - paneResizeGripWidth/2,
					W: paneResizeGripLength, H: paneResizeGripWidth}
			}
			// The dots show only while the pointer is on the divider.
			if _, _, shown := glyphInkCenter(tester, button, theme.TextMuted); shown {
				t.Fatal("the grip's dots show without the pointer on the divider")
			}
			// Anywhere along the line, not only at its middle.
			near := ui.Point{X: grip.X + 6, Y: grip.Y + grip.H/2}
			if !test.vertical {
				near = ui.Point{X: grip.X + grip.W/2, Y: grip.Y + 6}
			}
			tester.MoveTo(near)
			tester.Frame()
			x, y, found := glyphInkCenter(tester, button, theme.TextMuted)
			if !found {
				t.Fatalf("no ellipsis pixels inside grip: %+v", grip)
			}
			dx := math.Abs(float64(x - (grip.X + grip.W/2)))
			dy := math.Abs(float64(y - (grip.Y + grip.H/2)))
			if dx > 0.75 || dy > 0.75 {
				t.Fatalf("ellipsis ink is not centered: center=(%.2f,%.2f) grip=%+v dx=%.2f dy=%.2f", x, y, grip, dx, dy)
			}
		})
	}
}
