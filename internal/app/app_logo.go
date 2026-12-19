package app

import (
	_ "embed"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appLogoPNG is the full-color application icon, shown where the app names
// itself. The single-color appIcon stays for places that take the theme's color.
//
//go:embed assets/app-logo.png
var appLogoPNG []byte

var (
	appLogoOnce   sync.Once
	appLogoBitmap *ui.Bitmap
)

// appLogo draws the application icon at size DIPs, or the single-color mark if
// the image cannot be decoded.
func appLogo(size float32) {
	appLogoOnce.Do(func() {
		if bitmap, err := ui.DecodeBitmap(appLogoPNG); err == nil {
			appLogoBitmap = bitmap
		}
	})
	if appLogoBitmap == nil {
		ui.Icon(appIcon).Style(s.FontSize(size*0.55), s.TextColor(s.Palette.Accent))
		return
	}
	ui.Image(appLogoBitmap).Fit(ui.Contain).Label(appName).Style(s.Width(size), s.Height(size))
}
