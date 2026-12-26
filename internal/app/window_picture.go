package app

import (
	"math"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// windowPicture is the Home image as an open repository shows it, behind its
// panels and faintly on them.
type windowPicture struct {
	path    string
	image   *ui.Bitmap
	opacity float32
}

// currentPicture is the one that shows, or nil: that of the page in front.
var currentPicture atomic.Pointer[windowPicture]

// pictureOutsideHome says whether the page has the Home image: any page if the
// user wants that, and Terminals as soon as its terminals can be seen through.
func (a *app) pictureOutsideHome() bool {
	return a.settings.HomeBackgroundInTabs || a.terminals != nil && a.settings.TerminalTransparency > 0
}

// syncWindowPicture has the panels show what the settings say, and reports
// whether that is something else than before.
func (a *app) syncWindowPicture() bool {
	old := currentPicture.Load()
	var next *windowPicture
	if a.pictureOutsideHome() && !a.settings.HomeBackgroundDisabled && a.settings.HomeBackgroundPath != "" {
		opacity := float32(normalizeHomeBackgroundOpacity(a.settings.HomeBackgroundOpacity))
		switch {
		case a.homePictureShows():
			next = &windowPicture{a.settings.HomeBackgroundPath, a.homePicture(), opacity}
		case old != nil && old.path == a.settings.HomeBackgroundPath && a.settingsUI.homeBackgroundFailed == "":
			// A tab that has yet to read it goes on with the picture of the others.
			next = &windowPicture{old.path, old.image, opacity}
		}
	}
	if old == nil && next == nil || old != nil && next != nil && *old == *next {
		return false
	}
	currentPicture.Store(next)
	backdropChoices.Add(1)
	return true
}

// mostPictureOnPanel is how strong the picture is on a panel at its full
// strength: text on it has to stay readable.
const mostPictureOnPanel = 0.35

// onPanel is the picture's strength on a panel. It grows with the user's choice
// all the way, and is there to see at a faint one too.
func (w *windowPicture) onPanel() float32 {
	return mostPictureOnPanel * float32(math.Sqrt(float64(w.opacity)))
}

// coverRect is where an image of w by h lies to fill sheet, with what is too much
// of it cut off evenly.
func coverRect(w, h int, sheet ui.Rect) ui.Rect {
	scale := max(sheet.W/float32(w), sheet.H/float32(h))
	width, height := float32(w)*scale, float32(h)*scale
	return ui.Rect{X: sheet.X + (sheet.W-width)/2, Y: sheet.Y + (sheet.H-height)/2, W: width, H: height}
}

// drawPicture paints the part of the window's picture that lies in r.
func drawPicture(p *ui.Painter, r, sheet ui.Rect, picture *windowPicture, strength float32) {
	w, h := picture.image.Size()
	if w <= 0 || h <= 0 || sheet.W <= 0 || sheet.H <= 0 {
		return
	}
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if skyGrades(p, picture.image, coverRect(w, h, sheet), strength) {
			return
		}
		p.ImageRegion(picture.image, ui.Rect{}, coverRect(w, h, sheet), ui.ImageOptions{Tint: s.RGBA(255, 255, 255, strength)})
	})
}

// drawWorkspaceBackdrop paints what is behind the panels of an open repository:
// the Home image, if it is to show there, with the effect over it.
func (a *app) drawWorkspaceBackdrop(p *ui.Painter, r ui.Rect) {
	if picture := currentPicture.Load(); picture != nil {
		drawPicture(p, r, r, picture, picture.opacity)
	}
	a.drawSpaceBackdrop(p, r)
}
