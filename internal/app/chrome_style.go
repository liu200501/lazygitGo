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

// resolveChrome keeps the local 1.1.2 look for every page: rounded islands
// separated by a four-pixel gap, soft shadows, no raised edges, square corners
// or framed buttons. The newer official switches stay stored but no longer
// change how the window is drawn.
func resolveChrome(s appSettings) chromeStyle {
	return chromeStyle{shadows: true, gap: islandGap}
}

// previewTheme builds a theme only to read its colors, as a swatch or a list
// of themes does. It leaves the surface style alone: building a theme sets
// it, and a preview made from bare settings would reset the one in use.
func previewTheme(s appSettings, systemDark bool) *ui.Theme {
	was := currentChrome()
	defer setChrome(was)
	return themeForSettingsCached(s, systemDark)
}
