package app

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// chromeStyle is how the app's surfaces are drawn, apart from the palette: any
// theme can have square corners, raised and sunken edges, outlines on its
// buttons, and shadows under its panes, switched on or off in the settings.
type chromeStyle struct {
	square, bevel, borders, shadows bool
	// raisedTabs is for the Windows 98 themes alone: the bevel is on in many a
	// modern theme too, whose tabs are flat.
	raisedTabs bool
	// sharp is a theme whose corner radius is 0: nothing in it is rounded, whatever
	// a surface adds to the radius for itself.
	sharp bool
	// gap is the space between two panels in pixels, 0 for the style's own.
	gap float32
}

var chrome atomic.Pointer[chromeStyle]

func setChrome(c chromeStyle) { chrome.Store(&c) }

// currentChrome is the style in force. Until a theme is built it is the
// look of a modern theme.
func currentChrome() chromeStyle {
	if c := chrome.Load(); c != nil {
		return *c
	}
	return chromeStyle{shadows: true}
}

// resolveChrome is what the settings ask for: each switch is on, off, or, left
// empty, as the chosen theme has it, which is the classic look for the
// Windows 98 themes and the modern one for the rest.
func resolveChrome(s appSettings) chromeStyle {
	classic := false
	if profile, ok := themeProfiles[s.Theme]; ok {
		classic = profile.classic
	}
	pick := func(setting string, themeDefault bool) bool {
		switch setting {
		case "on":
			return true
		case "off":
			return false
		}
		return themeDefault
	}
	return chromeStyle{
		sharp:      s.Radius <= 0,
		square:     pick(s.SquareCorners, classic),
		bevel:      pick(s.Bevel, classic),
		raisedTabs: classic && pick(s.Bevel, classic),
		borders:    pick(s.ButtonBorders, classic),
		shadows:    pick(s.Shadows, !classic),
		gap:        float32(s.IslandGap),
	}
}

// previewTheme builds a theme only to read its colors, as a swatch or a list
// of themes does. It leaves the surface style alone: building a theme sets
// it, and a preview made from bare settings would reset the one in use.
func previewTheme(s appSettings, systemDark bool) *ui.Theme {
	was := currentChrome()
	defer setChrome(was)
	return themeForSettingsCached(s, systemDark)
}
