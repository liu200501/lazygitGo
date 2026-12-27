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
func tabScroller(state **ui.ScrollState) ui.Element { return tabScrollerOn(state, tabStripColor) }

// tabScrollerOn is tabScroller on a strip of another color.
func tabScrollerOn(state **ui.ScrollState, color func(*ui.Theme) s.Color) ui.Element {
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
	view.DrawOver(safeDraw(func(p *ui.Painter, r ui.Rect) {
		fadeTabEnds(p, r, scroll.X(), scroll.MaxX(), color(p.Theme()))
	}))
	// The ends are told apart by where the strip got to, known after it is drawn.
	ui.Watch(func() [2]bool { return [2]bool{scroll.X() > 0.5, scroll.X() < scroll.MaxX()-0.5} }, func(_, _ [2]bool) { view.Repaint() })
	return view
}

// fadeTabEnds paints the fades of a strip scrolled to x of at most maxX. It
// stops short of the foot, where the scroll bar lies.
func fadeTabEnds(p *ui.Painter, r ui.Rect, x, maxX float32, background s.Color) {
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

// tabInSight is where a strip width wide, scrolled to x of at most maxX, goes to
// show a tab clear of the fades at its ends, and x when it does already. from is
// the tab's place in the whole strip.
func tabInSight(x, maxX, width, from, long float32) float32 {
	fade := min(tabFadeWidth, width/4)
	to := max(x, from+long+fade-width)
	return min(max(min(to, from-fade), 0), maxX)
}

// followChosenTab scrolls a strip to its chosen tab when another is chosen or
// moved, or the strip changes width. It also stays with one that grows out of
// sight, as with its name, but not once the user has scrolled away from it.
func followChosenTab[K comparable](view ui.Element, scroll *ui.ScrollState, chosen func() (key K, index int, tab ui.Element)) {
	type place struct {
		key   K
		index int
		width float32
	}
	var last place
	var at float32
	inSight := false
	ui.AfterFrame(safeEvent0(func() {
		key, index, tab := chosen()
		if !tab.Valid() {
			return
		}
		strip, box := view.Bounds(), tab.Bounds()
		if strip.W <= 0 || box.W <= 0 {
			return
		}
		x := scroll.X()
		to := tabInSight(x, scroll.MaxX(), strip.W, box.X-strip.X+x, box.W)
		now := place{key, index, strip.W}
		if to != x && (now != last || inSight && x == at) {
			scroll.ScrollTo(to, 0)
			last, at, inSight = now, to, true
			return
		}
		last, at, inSight = now, x, to == x
	}))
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
	paintTabStripRounded(strip, func(*ui.Theme) float32 { return 0 })
}

// paintTabStripRounded is paintTabStrip for a strip inside a card, whose top
// corners round as radius says so no square of the strip's color shows there.
func paintTabStripRounded(strip ui.Element, radius func(*ui.Theme) float32) {
	strip.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		corner := radius(p.Theme())
		p.FillRadii(r, [4]float32{corner, corner, 0, 0}, tabStripColor(p.Theme()))
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.Theme().Resolve(s.Palette.Border), 0)
	}))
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
		return s.Of(s.Padding(top, right, bottom, left), s.Radius(0, chromeRadius(tabRadius), 0, 0))
	}
	return s.Of(s.Padding(top, right, bottom, left), s.Radius(chromeRadius(tabRadius), chromeRadius(tabRadius), 0, 0))
}

// drawShapedTab paints the chosen tab of a strip in the pane's color, its
// outline curving out at the foot into the rule under the strip, as one piece
// with what it shows. The first of a strip stands against its left end. With
// atCorner, the strip starts at its pane's edge, which is that tab's left side,
// and the tab rounds as the pane does while atCorner says it is in the corner.
// Without, the tab draws a straight left side of its own.
func drawShapedTab(tab ui.Element, first bool, chosen, atCorner func() bool) {
	ui.Watch(chosen, func(_, _ bool) { tab.Repaint() })
	tab.Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		if !ui.Untrack(chosen) {
			return
		}
		theme := p.Theme()
		// A square theme gets square tabs: no rounded top and no curve at the foot.
		tabRadius, tabFoot := chromeRadius(tabRadius), chromeRadius(tabFoot)
		corner := tabRadius
		left, right := r.X+0.5, r.X+r.W-0.5
		// The top is drawn inside the tab: above the strip there is nothing to
		// carry it, and the editor's strip clips it away.
		top, foot := r.Y+0.5, r.Y+r.H-0.5
		outline := func(path *ui.Path) {
			if first {
				// The left side is drawn whether or not the strip starts at the
				// pane's edge: the pane's own border is not always there to show it.
				if atCorner != nil && ui.Untrack(atCorner) {
					corner = chromeRadius(theme.Radius + 3)
				}
				path.MoveTo(left, r.Y+r.H).LineTo(left, top+corner).
					QuadTo(left, top, left+corner, top)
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
		face.Close()
		p.FillPath(&face, theme.Resolve(s.Palette.Background))
		outline(&edge)
		p.StrokePath(&edge, 1, theme.Resolve(s.Palette.Border))
	}))
}

// tabCloseFace gives a tab's close button a face under the pointer, a shade of
// the text's color so that it shows on every theme and on any tab.
func tabCloseFace() s.Attr {
	return s.Of(s.Radius(chromeRadius(4)), s.Hover(s.Background(s.Palette.Text.Alpha(0.14))))
}

// tabCloseButton is a tab's close button: the icon button's size with no face
// or frame of its own, which tabCloseFace gives only under the pointer.
func tabCloseButton() ui.Element {
	button := navButtonBase()
	barMember(button)
	return button.Style(compactIconStyle)
}
