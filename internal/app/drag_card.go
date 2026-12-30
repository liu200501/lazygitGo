package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dragCard makes the copy of a list row that follows the pointer a card: the row
// as it stands, on a ground of its own and with a shadow. A row has no ground,
// as the list paints the chosen one's, so its text would be lost without one.
func dragCard(row ui.Element, selected func() bool) ui.Element {
	ui.Watch(func() bool { trackUI(); return selected() }, func(on, _ bool) {
		ground := s.Palette.Surface
		if on {
			ground = s.Palette.Accent
		}
		row.DragLook(s.Opacity(0.96), s.Background(ground), s.Radius(chromeRadius(6)),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.38)}))
	})
	return row
}
