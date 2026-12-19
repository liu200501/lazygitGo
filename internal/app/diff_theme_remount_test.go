package app

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func numberedLines(n, changeAt int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i == changeAt {
			b.WriteString("changed\n")
		} else {
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	return b.String()
}

// The bars that collapse unmodified lines are built once, in the colors of the
// theme the viewer mounted under: a new theme must mount it again, not leave
// them dark on a light page.
func TestDiffSeparatorsFollowTheThemeWhenItChanges(t *testing.T) {
	a := newApp(nil)
	var window *ui.Context
	state := &editor.DiffState{Old: editor.NewBuffer(numberedLines(60, 0)), New: editor.NewBuffer(numberedLines(60, 30)), Layout: editor.DiffUnified}
	tt := ui.NewTester(func() {
		window = ui.Current()
		window.SetTheme(ui.DarkTheme())
		a.hostDiffView(state, nil, func() { editor.DiffView(state).Style(s.Grow(1)) })
	}, 900, 600)
	t.Cleanup(tt.Close)
	for range 3 {
		tt.Frame()
	}
	bar := func() color.RGBA {
		for _, access := range tt.AccessAll() {
			if access.Role == ui.RoleGroup && strings.Contains(access.Name, "unmodified lines") {
				r := access.Bounds
				img := tt.Image()
				return color.RGBAModel.Convert(img.At(int(r.X)+int(r.W)-30, int(r.Y)+int(r.H)/2)).(color.RGBA)
			}
		}
		t.Fatal("no separator bar")
		return color.RGBA{}
	}
	dark := bar()
	window.SetTheme(ui.LightTheme())
	for range 6 {
		tt.Frame()
	}
	got := bar()
	if int(got.R)+int(got.G)+int(got.B) <= 3*128 || got == dark {
		t.Fatalf("separator bar kept its dark-theme color after the switch: dark=%v light=%v", dark, got)
	}
}
