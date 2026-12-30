package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
)

type cockpitWorkPart struct {
	count int
	label string
	color s.Color
}

// The Working tree card is narrow below cockpitWorkNarrowWidth: the total then
// takes only the room its text needs, so the chart keeps the rest. The pie box
// never goes under its minimum width. Bars and pie share one minimum height, so
// switching between them leaves the card as high as it was.
const (
	cockpitWorkNarrowWidth = 460
	cockpitWorkPieMinWidth = 72
	cockpitWorkPieMinSize  = 96
	cockpitWorkRowHeight   = 26
	cockpitWorkRowGap      = 4
)

// cockpitWorkChart shows how many changed files stand in each state, as bars or
// as a pie with its legend. A state with nothing in it is drawn quiet.
func cockpitWorkChart(parts []cockpitWorkPart, total int, pie bool) {
	quiet := func(part cockpitWorkPart) (dot, text s.Color) {
		if part.count == 0 {
			return s.Palette.TextMuted.Alpha(0.35), s.Palette.TextMuted.Alpha(0.7)
		}
		return part.color, s.Palette.Text
	}
	if pie {
		ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.MinHeight(cockpitWorkPieMinSize), s.Align(s.Stretch), s.Gap(12)).Children(func() {
			ui.Box().Label(tr("Working tree")).Style(s.Width(0), s.Grow(1), s.MinWidth(cockpitWorkPieMinWidth), s.MinHeight(cockpitWorkPieMinSize)).
				Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
					cx, cy := float64(r.X+r.W/2), float64(r.Y+r.H/2)
					outer := float64(min(r.W, r.H))/2 - 4
					angle := 0.0
					for _, part := range parts {
						if part.count == 0 {
							continue
						}
						sweep := 2 * math.Pi * float64(part.count) / float64(total)
						gap := math.Min(0.02, sweep/4)
						p.FillPath(wedgePath(cx, cy, outer, outer*0.58, angle, angle+sweep-gap), part.color)
						angle += sweep
					}
				}))
			// A long legend gives way before the pie does: its names are cut short.
			ui.Column().Style(s.Gap(cockpitWorkRowGap), s.Justify(s.Center), s.MinWidth(0), s.Padding(0, 8, 0, 0)).Children(func() {
				for _, part := range parts {
					dot, text := quiet(part)
					ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), cornerRadius(4), s.Background(dot), s.NoShrink(true))
						ui.Text(part.label).Style(smallText(1), s.TextColor(text), s.SingleLine(true), s.MinWidth(0))
						ui.Text(fmt.Sprintf("%d", part.count)).
							Style(smallText(1), s.FontWeight(s.Bold), s.TextColor(text), s.SingleLine(true), s.NoShrink(true))
					})
				}
			})
		})
		return
	}
	// Horizontal bars: the label, then a bar as long as its share of the longest,
	// with the count right at its end. The rows share the card's height.
	most := 1
	for _, part := range parts {
		most = max(most, part.count)
	}
	// Four rows are shorter each, so they need no more room than the pie does.
	rows := float32(len(parts))
	rowHeight := min(cockpitWorkRowHeight, (cockpitWorkPieMinSize-(rows-1)*cockpitWorkRowGap)/rows)
	ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.MinHeight(cockpitWorkPieMinSize), s.Justify(s.SpaceEvenly), s.Gap(cockpitWorkRowGap), s.Padding(0, 10)).Children(func() {
		for _, part := range parts {
			_, text := quiet(part)
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Grow(1), s.MinHeight(rowHeight), s.MaxHeight(64), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(part.label).Style(smallText(1), s.TextColor(text), s.SingleLine(true), s.Width(84), s.NoShrink(true))
				ui.Box().Label(part.label).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
					theme := p.Theme()
					dot, ink := part.color, theme.Text
					if part.count == 0 {
						dot, ink = theme.TextMuted.Alpha(0.35), theme.TextMuted.Alpha(0.7)
					}
					number := p.ShapeText(fmt.Sprintf("%d", part.count), s.FontSize(theme.FontSize-1), 0)
					thickness := min(r.H*0.6, 26)
					length := float32(3)
					if part.count > 0 {
						length = max(4, (r.W-number.Width-8)*float32(part.count)/float32(most))
					}
					p.Fill(ui.Rect{X: r.X, Y: r.Y + (r.H-thickness)/2, W: length, H: thickness}, dot.Alpha(0.4), 3)
					p.Text(number, r.X+length+8, r.Y+(r.H-number.Height)/2, ink)
				}))
			})
		}
	})
}
