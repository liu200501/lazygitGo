package app

import (
	"bytes"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A list keeps a directory row built while the selection moves on, so the row's
// arrow and folder have to follow the selection rather than keep the color they
// were built with.
func TestDirectoryRowIconsFollowSelection(t *testing.T) {
	render := func(initially bool) []byte {
		a := &app{}
		selected := ui.NewSignal(initially)
		tester := ui.NewTesterWith(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
				a.tintedDirectoryRow("test", fileTreeRow{source: -1, path: "dir", name: "dir"},
					selected.Get, nil, func() {})
			})
		}, 200, 60, ui.TesterOptions{Dark: true})
		tester.Frame()
		selected.Set(false)
		tester.Frame()
		return tester.Image().Pix
	}
	if !bytes.Equal(render(true), render(false)) {
		t.Fatal("a deselected directory row kept the selection's colors")
	}
}
