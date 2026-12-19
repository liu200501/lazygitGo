package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabFadeWidth is how far in from a strip's end the tabs fade when there are
// more that way.
const tabFadeWidth = 36

// tabScroller is the sideways scroll of a strip of tabs, which keeps its place
// in state while the strip is made again. A mouse wheel, which turns only up and
// down, scrolls it too. An end with tabs past it fades them into the strip, to
// say the strip scrolls that way.
func tabScroller(state **ui.ScrollState) ui.Element {
	scroll := lazyScroll(state)
	// A thin bar, which does not cover the tabs it lies over.
	view := ui.ScrollView().TrackScroll(scroll).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 5, ThumbWidth: 3, Flush: true})
	view.OnScroll(safeEventBool(func(event ui.ScrollEvent) bool {
		if event.DX != 0 {
			return false
		}
		from := scroll.X()
		to := min(max(from+event.DY, 0), scroll.MaxX())
		if to == from {
			return false
		}
		scroll.ScrollTo(to, 0)
		return true
	}))
	view.DrawOver(func(p *ui.Painter, r ui.Rect) {
		fadeTabEnds(p, r, scroll.X(), scroll.MaxX())
	})
	return view
}

// fadeTabEnds paints the fades of a strip scrolled to x of at most maxX. It
// stops short of the foot, where the scroll bar lies.
func fadeTabEnds(p *ui.Painter, r ui.Rect, x, maxX float32) {
	background := tabStripColor(p.Theme())
	clear := background.Alpha(0)
	width, height := min(tabFadeWidth, r.W/4), r.H-5
	if x > 0.5 {
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: width, H: height},
			ui.LinearGradient{From: background, To: clear, Angle: 90}, 0)
	}
	if x < maxX-0.5 {
		p.FillGradient(ui.Rect{X: r.X + r.W - width, Y: r.Y, W: width, H: height},
			ui.LinearGradient{From: clear, To: background, Angle: 90}, 0)
	}
}

// revealChosenTab keeps the chosen tab of a strip in sight.
func revealChosenTab(selected *ui.Signal[int], tabs []ui.Element) {
	reveal := func(index int) {
		if index >= 0 && index < len(tabs) {
			tabs[index].ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	}
	ui.Watch(selected.Get, func(index, _ int) { reveal(index) })
	reveal(ui.Untrack(selected.Get))
}

// tabRadius rounds the top corners of a tab of a strip.
const tabRadius = 6

// tabStripColor is what a strip of tabs lies on: darker than the pane, so
// that the chosen tab, in the pane's color, reads as part of what it shows.
func tabStripColor(t *ui.Theme) s.Color {
	shade := float32(0.06)
	if t.Dark {
		shade = 0.22
	}
	return t.Resolve(s.Palette.Background).Mix(s.RGB(0, 0, 0), shade)
}

// paintTabStrip fills a strip of tabs and rules it off from what is under it.
// The chosen tab is painted over the rule, which opens it downwards.
func paintTabStrip(strip ui.Element) {
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, tabStripColor(p.Theme()), 0)
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.Theme().Resolve(s.Palette.Border), 0)
	})
}

// stripTabFace is what a tab of a strip has besides the shape drawShapedTab
// paints for the chosen one: a shade under the pointer for the others.
func stripTabFace(chosen bool) s.Attr {
	if chosen {
		return s.Of()
	}
	return s.Hover(s.Background(s.Palette.Background.Alpha(0.45)))
}

// tabFoot is how far the curve at each side of a tab's foot reaches. It is
// painted over the tabs beside it and takes no room of its own.
const tabFoot = tabRadius

// tabPadding is a tab's padding and the rounding of its hover shade. The first
// tab of a strip is square on the left, where it meets the strip's end.
func tabPadding(first bool, top, right, bottom, left float32) s.Attr {
	if first {
		return s.Of(s.Padding(top, right, bottom, left), s.Radius(0, tabRadius, 0, 0))
	}
	return s.Of(s.Padding(top, right, bottom, left), s.Radius(tabRadius, tabRadius, 0, 0))
}

// drawShapedTab paints the chosen tab of a strip in the pane's color, its
// outline curving out at the foot into the rule under the strip, as one piece
// with what it shows. The first of a strip stands against its left end. With
// atCorner, the strip starts at its pane's edge, which is that tab's left side,
// and the tab rounds as the pane does while atCorner says it is in the corner.
// Without, the tab draws a straight left side of its own.
func drawShapedTab(tab ui.Element, first bool, chosen, atCorner func() bool) {
	ui.Watch(chosen, func(_, _ bool) { tab.Repaint() })
	tab.Draw(func(p *ui.Painter, r ui.Rect) {
		if !ui.Untrack(chosen) {
			return
		}
		theme := p.Theme()
		corner := float32(tabRadius)
		left, right := r.X+0.5, r.X+r.W-0.5
		// At a pane's edge the top runs just above the strip, on the pane's
		// border; elsewhere nothing is there, and it is drawn inside.
		top, foot := r.Y+0.5, r.Y+r.H-0.5
		if atCorner != nil {
			top = r.Y - 0.5
		}
		outline := func(path *ui.Path) {
			if first {
				switch {
				case atCorner == nil:
					path.MoveTo(left, r.Y+r.H).LineTo(left, top+corner).
						QuadTo(left, top, left+corner, top)
				case ui.Untrack(atCorner):
					corner = theme.Radius + 3
					path.MoveTo(r.X+corner, top)
				default:
					path.MoveTo(r.X+corner, top)
				}
			} else {
				path.MoveTo(left-tabFoot, foot).QuadTo(left, foot, left, foot-tabFoot).
					LineTo(left, top+corner).QuadTo(left, top, left+corner, top)
			}
			path.LineTo(right-tabRadius, top).QuadTo(right, top, right, top+tabRadius).
				LineTo(right, foot-tabFoot).QuadTo(right, foot, right+tabFoot, foot)
		}
		var face, edge ui.Path
		outline(&face)
		start := r.X
		if !first {
			start = left - tabFoot
		}
		face.LineTo(right+tabFoot, r.Y+r.H).LineTo(start, r.Y+r.H)
		if first && atCorner != nil {
			face.LineTo(r.X, top+corner).QuadTo(r.X, top, r.X+corner, top)
		}
		face.Close()
		p.FillPath(&face, theme.Resolve(s.Palette.Background))
		outline(&edge)
		p.StrokePath(&edge, 1, theme.Resolve(s.Palette.Border))
	})
}

// tabCloseFace gives a tab's close button a face under the pointer, a shade of
// the text's color so that it shows on every theme and on any tab.
func tabCloseFace() s.Attr {
	return s.Of(s.Radius(4), s.Hover(s.Background(s.Palette.Text.Alpha(0.14))))
}
