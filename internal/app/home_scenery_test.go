package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Quiet text is nearly as clear as any other where Home has something behind it, in the
// dark and by day, and the theme it was made from stays as it is.
func TestQuietTextIsClearOverScenery(t *testing.T) {
	for _, theme := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		before := *theme
		clear := sceneryTheme(theme)
		off := func(from *ui.Theme) float64 {
			d := colorBrightness(from.TextMuted) - colorBrightness(theme.Text)
			return max(d, -d)
		}
		if off(clear) > 0.6*off(theme) {
			t.Errorf("dark %v: quiet text is %.2f from the text, and was %.2f", theme.Dark, off(clear), off(theme))
		}
		if theme.TextMuted != before.TextMuted || clear.Text != theme.Text || clear.Accent != theme.Accent {
			t.Errorf("dark %v: more than the quiet text of the copy changed", theme.Dark)
		}
		if sceneryTheme(theme) != clear {
			t.Errorf("dark %v: the theme is made anew each time, which paints the page again", theme.Dark)
		}
	}
}
