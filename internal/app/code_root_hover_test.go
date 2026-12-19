package app

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCodeRepositoryRootRowsAreConsecutive(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"assets/note.txt": "note\n"})
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	root, found := h.tester.Find("Collapse directory Repository root")
	if !found {
		t.Fatalf("repository root row is missing: %v", h.tester.Texts())
	}
	child, found := h.tester.Find("Collapse directory assets")
	if !found {
		t.Fatalf("the first directory row is missing: %v", h.tester.Texts())
	}
	if gap := child.Y - (root.Y + root.H); gap != 0 {
		t.Fatalf("the root and its first child are separated by %.1fpx, want consecutive rows", gap)
	}
}

// The root row is outside the List, so neither selection nor hover is painted
// for it. Verify pixels, not merely that the row exists: hovering must paint
// the same rounded face the List rows get, including clear corner pixels.
func TestCodeRepositoryRootRowHoverHasRoundedHighlight(t *testing.T) {
	a := newApp(fakeOpener{})
	a.snapshot.Root = "/work/project"
	var theme *ui.Theme
	tester := ui.NewTester(func() {
		c := ui.Current()
		theme = c.Theme()
		a.codeRepositoryRootRow()
	}, 300, 60)
	t.Cleanup(tester.Close)
	tester.Frame()
	row, ok := tester.Find("Collapse directory Repository root")
	if !ok {
		t.Fatalf("repository root row is missing: %v", tester.Texts())
	}
	if theme == nil {
		t.Fatal("the fixture did not resolve its theme")
	}
	pixel := func(x, y float32) color.RGBA {
		return color.RGBAModel.Convert(tester.Image().At(int(x), int(y))).(color.RGBA)
	}
	paint := func(c s.Color) color.RGBA {
		return color.RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	}
	x, y := row.X+2, row.Y+row.H/2
	before := pixel(x, y)
	tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: y})
	tester.Frame()
	if got, want := pixel(x, y), paint(theme.SurfaceHover); got != want {
		t.Fatalf("hover painted %v, want the SurfaceHover face %v (before %v)", got, want, before)
	}
	// A Radius accompanies that face; without it this corner would also be
	// SurfaceHover, the hard rectangular highlight seen in the root row.
	if got, want := pixel(row.X, row.Y), paint(theme.Background); got != want {
		t.Fatalf("the hovered row has a square corner: got %v, want background %v", got, want)
	}
}
