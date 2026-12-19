package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keyboard regions. A region is a pane (keyboardPane: a list, a diff, an
// editor, an Overview card) or a row of buttons (a toolbar, a panel's header,
// a diff's options row). Inside a region the arrows do what the region is
// for: a list moves its selection, a row walks its buttons, an editor its
// caret. At a region's edge the arrow goes on to the region next that way,
// which one rule finds on every page (regionTarget), and lands where the
// focus last was in that region (regionEnter). Tab and Shift+Tab go from
// region to region in reading order (cycleKeyboardStops).

// frameRegions are panes that only frame rows of buttons of their own, with
// nothing to focus themselves: their rows are the regions.
var frameRegions = map[string]bool{"toolbar": true, "status": true}

// regionRects are the regions the arrows move between, keyed as the panes and
// rows are: the panes and the rows of buttons (layoutKeys).
func (a *app) regionRects() map[string]ui.Rect {
	all := make(map[string]ui.Rect, len(a.keyboardRects)+len(a.buttonRows))
	keep := func(id string) bool {
		switch {
		case frameRegions[id]:
			return false
		case a.diffFullscreen:
			return strings.HasPrefix(id, "fullscreen-")
		case a.branchFullscreen:
			return strings.HasPrefix(id, "branch-")
		}
		return true
	}
	for id, r := range a.keyboardRects {
		if keep(id) && r.W > 0 && r.H > 0 {
			all[id] = r
		}
	}
	for i, r := range a.buttonRows {
		if r.rect.W > 0 && r.rect.H > 0 {
			all[rowKey(i)] = r.rect
		}
	}
	return all
}

// regionTarget is the region an arrow leads to from region from, going dx or
// dy: the nearest one straight that way, whose span across overlaps from's;
// with none straight on, the nearest one that way, by how far on and across
// together, of those that lie more that way than across. A panel with nothing in it is a region too
// (emptyRegion), so straight on never crosses an empty panel.
// A region around from, or inside it, lies no way from it, except that Down
// goes into a region that holds others, onto the first of them.
func (a *app) regionTarget(from string, dx, dy float32) string {
	rects := a.regionRects()
	if target := regionTargetIn(rects, from, dx, dy); target != "" || dy >= 0 {
		return target
	}
	return a.toolbarAbove(rects, from)
}

// toolbarAbove is where Up goes with nothing above straight on: the window's
// toolbar along the page's top, wherever along it, as the repository's
// buttons at the window's far end above a sidebar. Its row nearest across
// wins. From the toolbar itself, nothing: Up goes on to the tab strip.
func (a *app) toolbarAbove(rects map[string]ui.Rect, from string) string {
	bar := a.keyboardRects["toolbar"]
	cur, ok := rects[from]
	if bar.W <= 0 || !ok || contains(bar, cur) {
		return ""
	}
	best, bestAcross := "", float32(math.MaxFloat32)
	for id, r := range rects {
		if !strings.HasPrefix(id, "row:") || !contains(bar, r) || regionGap(cur, r, 0, -1) < -1 {
			continue
		}
		across := float32(math.Abs(float64(r.X + r.W/2 - (cur.X + cur.W/2))))
		if across < bestAcross || across == bestAcross && id < best {
			best, bestAcross = id, across
		}
	}
	return best
}

func regionTargetIn(rects map[string]ui.Rect, from string, dx, dy float32) string {
	cur, ok := rects[from]
	if !ok {
		return ""
	}
	if dy > 0 {
		// Down goes into a region that holds others, as an Overview card
		// holds its filters: onto the first of them, in reading order.
		// Down from the last goes on past the region.
		inner := ""
		for id, r := range rects {
			if id != from && contains(cur, r) && (inner == "" || readsBefore(r, rects[inner])) {
				inner = id
			}
		}
		if inner != "" {
			return inner
		}
	}
	type candidate struct {
		id          string
		gap, across float32
	}
	better := func(c, than candidate) bool {
		switch {
		case than.id == "":
			return true
		case c.gap < than.gap-4:
			return true
		case c.gap > than.gap+4:
			return false
		case c.across != than.across:
			return c.across < than.across
		}
		return c.id < than.id
	}
	var straight, nearest candidate
	for id, r := range rects {
		if id == from {
			continue
		}
		gap := regionGap(cur, r, dx, dy)
		if gap < -1 {
			continue
		}
		var overlap bool
		var across float32
		if dy != 0 {
			overlap = r.X < cur.X+cur.W && cur.X < r.X+r.W
			across = (r.X + r.W/2) - (cur.X + cur.W/2)
		} else {
			overlap = r.Y < cur.Y+cur.H && cur.Y < r.Y+r.H
			across = (r.Y + r.H/2) - (cur.Y + cur.H/2)
		}
		c := candidate{id, max(gap, 0), float32(math.Abs(float64(across)))}
		if overlap && better(c, straight) {
			straight = c
		}
		// Off to the side, a region counts only while it lies more that way
		// than across: Up from a column's top does not jump across the page
		// to the far side's header. How far across counts as much as how
		// far on.
		if !overlap && c.gap < c.across/2 {
			continue
		}
		if nearest.id == "" || c.gap+c.across < nearest.gap+nearest.across ||
			c.gap+c.across == nearest.gap+nearest.across && c.id < nearest.id {
			nearest = c
		}
	}
	if straight.id == "" {
		return nearest.id
	}
	return straight.id
}

// contains reports whether inner lies wholly within outer.
func contains(outer, inner ui.Rect) bool {
	return inner.X >= outer.X-1 && inner.Y >= outer.Y-1 &&
		inner.X+inner.W <= outer.X+outer.W+1 && inner.Y+inner.H <= outer.Y+outer.H+1
}

// readsBefore reports whether a comes before b in reading order: the higher
// line first, then the one further left.
func readsBefore(a, b ui.Rect) bool {
	if a.Y+a.H/2 < b.Y || b.Y+b.H/2 < a.Y {
		return a.Y < b.Y
	}
	return a.X < b.X
}

// regionGap is the room between from's edge and to's facing edge, going dx or
// dy; below zero when they overlap that way.
func regionGap(from, to ui.Rect, dx, dy float32) float32 {
	switch {
	case dx > 0:
		return to.X - (from.X + from.W)
	case dx < 0:
		return from.X - (to.X + to.W)
	case dy > 0:
		return to.Y - (from.Y + from.H)
	}
	return from.Y - (to.Y + to.H)
}

// canRegionMove reports whether an arrow leads anywhere out of region from:
// to another region, or up past the page's top to the window's tab strip.
func (a *app) canRegionMove(from string, dx, dy float32) bool {
	return a.regionTarget(from, dx, dy) != "" || dy < 0 && a.focusChromeAbove != nil
}

// regionMove moves the focus out of region from, going dx or dy. button is the
// button the focus leaves, or -1 from a pane. It reports whether it moved.
func (a *app) regionMove(from string, dx, dy float32, button int) bool {
	rects := a.regionRects()
	at := rects[from]
	if r := a.rowButtonRect(button); r.W > 0 {
		at = r
	} else {
		// From a pane, the row's button over the pane's start, where the
		// pane's own controls are.
		at = ui.Rect{X: at.X, Y: at.Y, H: at.H}
	}
	// A row whose buttons cannot take the focus is passed over.
	for range len(rects) {
		target := a.regionTarget(from, dx, dy)
		if target == "" {
			break
		}
		if a.regionEnter(target, at, dx, dy) {
			return true
		}
		from = target
	}
	if dy < 0 && a.focusChromeAbove != nil {
		// Above the page's top is the window's own tab strip.
		a.chromeReturnPane = ""
		if button < 0 {
			a.chromeReturnPane = from
		}
		a.focusChromeAbove(button)
		return true
	}
	return false
}

// regionEnter puts the focus in a region: a pane takes it itself; in a row it
// goes back to the button it last left there, or else to the button nearest
// to where it comes from (at), the first going right and the last going left.
func (a *app) regionEnter(target string, at ui.Rect, dx, dy float32) bool {
	n, ok := parseRowKey(target)
	if !ok {
		a.keyboardGo("", target)
		return true
	}
	if n >= len(a.buttonRows) {
		return false
	}
	span := a.buttonRows[n]
	pick := -1
	if x, ok := a.regionMemory[a.rowMemoryKey(n)]; ok {
		pick = a.rowButtonNearest(n, x)
	} else {
		switch {
		case dy != 0:
			pick = a.rowButtonNearest(n, at.X+at.W/2)
		case dx > 0:
			pick = span.first
		default:
			pick = span.last
		}
	}
	return a.focusButton(pick, 0) || a.focusRow(n)
}

// rowButtonNearest is the button of row n whose middle lies nearest to x.
func (a *app) rowButtonNearest(n int, x float32) int {
	span := a.buttonRows[n]
	best, bestDist := span.first, float32(math.MaxFloat32)
	for j := span.first; j <= span.last; j++ {
		r := a.rowButtonRect(j)
		if d := float32(math.Abs(float64(r.X + r.W/2 - x))); d < bestDist {
			best, bestDist = j, d
		}
	}
	return best
}

// rowMemoryKey names row n for the region memory by where it sits, which
// holds from frame to frame where its index may not.
func (a *app) rowMemoryKey(n int) string {
	r := a.buttonRows[n].rect
	return fmt.Sprintf("%d,%d", int(r.Y/4), int(r.X/4))
}

// rememberRegionButton notes the button the focus is on, so the arrows and Tab
// coming back to its row land there again.
func (a *app) rememberRegionButton(i int) {
	row := a.rowIndexOf(i)
	if row < 0 {
		return
	}
	if a.regionMemory == nil {
		a.regionMemory = map[string]float32{}
	}
	r := a.rowButtonRect(i)
	a.regionMemory[a.rowMemoryKey(row)] = r.X + r.W/2
}

// rowEntryButton is the button Tab lands on in row n: the one last left there,
// or else the first going forward and the last going back.
func (a *app) rowEntryButton(n, delta int) int {
	if x, ok := a.regionMemory[a.rowMemoryKey(n)]; ok {
		return a.rowButtonNearest(n, x)
	}
	if delta < 0 {
		return a.buttonRows[n].last
	}
	return a.buttonRows[n].first
}

// drawRegionOverlay draws, while the keyboard-regions overlay is on, every
// region's outline and name, and from the region that has the focus an arrow
// to the region each arrow key leads to.
func (a *app) drawRegionOverlay(p *ui.Painter, _ ui.Rect) {
	rects := a.regionRects()
	pane := style.RGBA(242, 140, 51, 0.9)
	row := style.RGBA(77, 191, 242, 0.9)
	focus := style.RGBA(242, 77, 89, 1)
	text := func(x, y float32, label string, size float32, c style.Color) {
		p.Text(ui.ShapeText(label, style.FontSize(size), 0), x, y, c)
	}
	for id, r := range rects {
		c := pane
		if strings.HasPrefix(id, "row:") {
			c = row
		}
		width := float32(1)
		if id == a.regionFocused {
			c, width = focus, 2.5
		}
		p.Border(r, c, width, 3)
		text(r.X+3, r.Y+1, id, 9, c)
	}
	from, ok := rects[a.regionFocused]
	if !ok {
		return
	}
	cx, cy := from.X+from.W/2, from.Y+from.H/2
	for _, d := range regionArrows {
		to, ok := rects[a.regionTarget(a.regionFocused, d.dx, d.dy)]
		if !ok {
			continue
		}
		tx, ty := to.X+to.W/2, to.Y+to.H/2
		p.Line(cx, cy, tx, ty, 1.5, focus)
		p.Fill(ui.Rect{X: tx - 7, Y: ty - 7, W: 14, H: 14}, focus, 7)
		text(tx-4, ty-6, map[ui.Key]string{ui.KeyUp: "↑", ui.KeyDown: "↓", ui.KeyLeft: "←", ui.KeyRight: "→"}[d.key], 10, style.RGBA(255, 255, 255, 1))
	}
}

type regionArrow struct {
	key    ui.Key
	name   string
	dx, dy float32
}

// regionArrows are the four arrow keys and the way each goes.
var regionArrows = []regionArrow{{ui.KeyUp, "Up", 0, -1}, {ui.KeyDown, "Down", 0, 1}, {ui.KeyLeft, "Left", -1, 0}, {ui.KeyRight, "Right", 1, 0}}

// emptyRegion makes a panel that has nothing in it yet, as a details panel
// before anything is chosen, a region of its own: the arrows stop in it as
// in the panel it is, and go on from it to the regions around it, rather
// than passing over it to whatever lies beyond.
// label names it, as the text it shows.
func (a *app) emptyRegion(id, label string, e ui.Element) ui.Element {
	out := a.keyboardPane(id, e.Focusable().Label(label))
	for _, d := range regionArrows {
		a.onKeyShortcut(out, 0, d.key, shortcut("region/"+strings.ToLower(d.name), d.name, tr("Move between buttons and panels")),
			func() bool { a.layoutKeys(); return a.canRegionMove(id, d.dx, d.dy) },
			func() { a.regionMove(id, d.dx, d.dy, -1) })
	}
	return out
}

// focusedRegion is the region that has the focus: the row of the button that
// has it, the innermost, or else the pane. A row comes first: a card holds the
// focus within it while one of its own buttons has it.
func (a *app) focusedRegion() string {
	for i := len(a.buttons) - 1; i >= 0; i-- {
		if a.buttons[i].handle.FocusWithin() {
			if row := a.rowIndexOf(i); row >= 0 {
				return rowKey(row)
			}
		}
	}
	return a.focusedKeyboardPane()
}
