package app

import "github.com/egoist/mygo/ui"

// middleButton is the button of a PointerEvent for the wheel's press.
const middleButton = 2

// onMiddleClick runs close once a middle click completes on one of a tab's
// elements. A press goes to the innermost element that takes presses, so give
// it the tab and each control inside it. A release outside the element, or a
// canceled press, does nothing. A nil enabled means always.
func onMiddleClick(enabled func() bool, close func(), elements ...ui.Element) {
	for _, element := range elements {
		el := element
		pressed := false
		el.OnPointer(safeEvent(func(ev ui.PointerEvent) {
			if ev.Button != middleButton {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				pressed = enabled == nil || enabled()
			case ui.PointerRelease:
				if !pressed {
					return
				}
				pressed = false
				bounds := el.Bounds()
				if ev.X >= 0 && ev.Y >= 0 && ev.X < bounds.W && ev.Y < bounds.H &&
					(enabled == nil || enabled()) {
					handler(close)()
				}
			case ui.PointerCancel:
				pressed = false
			}
		}))
	}
}
