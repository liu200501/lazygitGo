package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// modalFadeIn is how long a modal takes to come in.
const modalFadeIn = 300 * time.Millisecond

// modalMotionEnabled turns the fade off; tests that read a modal's pixels in the
// frame that builds it need it fully drawn at once.
var modalMotionEnabled = true

// modalsRebuilding is set while the window is built again for another
// language: the modals open then were already showing, so they do not fade in.
var modalsRebuilding bool

// modalEnter makes a modal's backdrop, and the panel on it, fade in instead of
// appearing at once: it is a style the backdrop enters with.
func modalEnter(backdrop ui.Element) ui.Element {
	return modalEnterFrom(backdrop, s.Opacity(0))
}

// modalEnterGrow is modalEnter for a modal that covers the whole window with its
// own opaque ground, as zen mode does: a fade alone shows as the page behind it
// dimming, so it also grows from a little smaller, which reads as opening.
func modalEnterGrow(backdrop ui.Element) ui.Element {
	return modalEnterFrom(backdrop, s.Of(s.Opacity(0), s.Scale(0.94)))
}

func modalEnterFrom(backdrop ui.Element, from s.Attr) ui.Element {
	if !modalMotionEnabled || modalsRebuilding {
		return backdrop
	}
	return backdrop.Style(s.Enter(from), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: modalFadeIn, Ease: ui.EaseOut}, Opacity: true, Pose: true,
	}))
}
