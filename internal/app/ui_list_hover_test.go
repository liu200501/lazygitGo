package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func listPixel(tt *ui.Tester, p ui.Point) style.Color {
	c := tt.Image().RGBAAt(int(p.X), int(p.Y))
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// A row under the pointer gets a background so it can be told apart, but the
// chosen row keeps the color it has.
func TestListHoverShadesOtherRowsAndNeverTheChosenOne(t *testing.T) {
	selected := 0
	state := &listState{Selected: &selected}
	items := []string{"alpha row", "bravo row", "charlie row"}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(300)).Children(func() {
			appList(state, func() []string { return items }, func(s string) string { return s }, func(item string, r ui.ListRow) {
				ui.Text(item).Style(style.Padding(8))
			})
		})
	}, 300, 600)
	center := func(label string) ui.Point {
		b, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no row %q", label)
		}
		return ui.Point{X: b.X + b.W - 6, Y: b.Y + b.H/2}
	}
	away := ui.Point{X: 290, Y: 590}
	if err := tt.Click("alpha row"); err != nil {
		t.Fatal(err)
	}
	chosen := center("alpha row")
	tt.MoveTo(away)
	resting := listPixel(tt, chosen)
	tt.MoveTo(chosen)
	if hovered := listPixel(tt, chosen); hovered != resting {
		t.Fatalf("the chosen row changed from %v to %v under the pointer", resting, hovered)
	}
	other := center("bravo row")
	tt.MoveTo(away)
	plain := listPixel(tt, other)
	tt.MoveTo(other)
	if shaded := listPixel(tt, other); shaded == plain {
		t.Fatalf("a row under the pointer keeps its background %v", plain)
	}
}
