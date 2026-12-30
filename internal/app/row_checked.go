package app

import (
	"github.com/egoist/mygo/ui"
)

// batchRowGap is the space between the rows of a list while it takes checks,
// so that the tints and the highlight stand apart, all of them one size.
const batchRowGap float32 = 4

// tintChecked tints a row checked for a batch action. Every list with batch
// selection tells two things apart: the row being looked at keeps the list's
// solid highlight, and a checked one is tinted beside its checkbox; a row that
// is both shows the highlight and the check. It is drawn on the row's own
// element, which leaves the content's drawing to the view.
func tintChecked(row ui.ListRow, checked func() bool) {
	type look struct {
		theme  *ui.Theme
		tinted bool
	}
	element, window := row.Element(), ui.Current()
	var shown look
	ui.Watch(func() look {
		trackUI()
		return look{window.Theme(), checked() && !row.Selected()}
	}, func(current, _ look) {
		shown = current
		element.Repaint()
	})
	element.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		if !shown.tinted || shown.theme == nil {
			return
		}
		p.Fill(r, shown.theme.Accent.Alpha(0.16), shown.theme.Radius)
	}))
}
