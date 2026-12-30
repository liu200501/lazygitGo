package app

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Rows of buttons are keyboard stops of their own. Every icon button a page
// draws through the shared button helpers is recorded as it is built; buttons
// that sit side by side form a row, and the row is one stop between the panes:
// Tab and Shift+Tab reach it in reading order, Up and Down step between rows and
// panes by where they sit, and Left and Right walk the row and, past its end, go
// on to the row beside it. No page has to say which of its buttons belong
// together.

// buttonRec is one recorded button.
type buttonRec struct {
	handle *ui.Element
	rect   ui.Rect // where the button sat on the last frame
	seq    int     // its place in the frame's build order, shared with the panes
	// kind separates what shares a row: tabs keep Left and Right for choosing a
	// tab, and an input keeps its own keys, so each is a row of its own and
	// buttons beside it are another.
	kind   buttonKind
	parent int // the pane or group holding it, which a row does not cross
	stop   *keyStop
}

type buttonKind int

const (
	kindButton buttonKind = iota
	kindTab
	kindInput // a check box, switch or choice: keeps its own arrows
	kindField // a one-line text field: keeps Left and Right, gives up Up and Down
	// kindChoice is a row of choices, as a segmented control: Left and Right
	// pick among them, and Up and Down leave it as a field's do.
	kindChoice
)

// buttonRow is a run of recorded buttons side by side: buttons[first..last].
type buttonRow struct {
	first, last int
	rect        ui.Rect
	seq         int
}

// buttonSink is the app whose page is on screen, which the stops' keys act on;
// the UI runs on one goroutine, so a package value is enough.
var buttonSink *app

// keyboardBar draws a row of buttons. Rows are found from the buttons
// themselves; the bar is a group of its own among them.
func (a *app) keyboardBar(id string, row ui.Element, body func()) {
	// Read together, so what sits at the two ends of the bar stays one row.
	recordGroup(row).Children(body)
}

// insideListPane reports whether a button sits in the body of a list, where the
// per-row action buttons are reached through the row, not as stops of their own.
func (a *app) insideListPane(r ui.Rect) bool {
	for id, isList := range a.listPaneIDs {
		if p, ok := a.keyboardRects[id]; isList && ok && p != r && centerIn(p, r) {
			return true
		}
	}
	return false
}

// rowIndexOf is the row, among those the last frame found, that holds button i.
func (a *app) rowIndexOf(i int) int {
	return slices.IndexFunc(a.buttonRows, func(r buttonRow) bool { return i >= r.first && i <= r.last })
}

func rowKey(row int) string { return "row:" + strconv.Itoa(row) }

func parseRowKey(key string) (int, bool) {
	rest, ok := strings.CutPrefix(key, "row:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}

// rowRects are the rows' places, keyed for keyboardNeighbour, with the panes'.
func (a *app) rowRects(panes map[string]ui.Rect) map[string]ui.Rect {
	all := make(map[string]ui.Rect, len(panes)+len(a.buttonRows))
	for id, r := range panes {
		all[id] = r
	}
	for i, r := range a.buttonRows {
		all[rowKey(i)] = r.rect
	}
	return all
}

// focusButton sends the focus to button i; dir is the way it was going, so a
// button that cannot take the focus is stepped over along its row. It reports
// whether a button took it.
func (a *app) focusButton(i, dir int) bool {
	row := a.rowIndexOf(i)
	if row < 0 {
		return false
	}
	span := a.buttonRows[row]
	for j := i; j >= span.first && j <= span.last; j += dir {
		if a.tryButton(j) {
			return true
		}
		if dir == 0 {
			break
		}
	}
	return false
}

func (a *app) tryButton(j int, options ...ui.FocusOptions) bool {
	// The rows are of the last layout, which may have had more buttons.
	if j < 0 || j >= len(a.buttons) {
		return false
	}
	handle := a.buttons[j].handle
	if handle == nil {
		return false
	}
	a.restoreQuietRing()
	// The keyboard moved the focus here (a click's settlement passes Silent),
	// so the ring shows, whatever input the window saw last: a key a shortcut
	// handles does not count as keyboard input for it.
	if len(options) == 0 {
		options = []ui.FocusOptions{{FocusVisible: true}}
	} else if !options[0].Silent {
		options[0].FocusVisible = true
	}
	handle.Focus(options...)
	if !handle.FocusWithin() {
		return false
	}
	a.keyboardFocusVisible = len(options) == 0 || !options[0].Silent
	a.keyboardFocus = ""
	a.rememberRegionButton(j)
	return true
}

// restoreQuietRing gives the control a click's settlement focused without a
// ring (focusNearestToClick) its ring back.
func (a *app) restoreQuietRing() {
	a.quietStop.FocusRing(true)
	a.quietStop = ui.Element{}
}

// buttonMove walks a row, and past its end goes on to the row beside it.
func (a *app) buttonMove(i, dir int) {
	if i < 0 || i >= len(a.buttons) {
		return
	}
	if stop := a.buttons[i].stop; dir < 0 && stop != nil && stop.back.Valid() {
		if j := a.stopIndex(stop.back); j >= 0 && a.focusButton(j, 0) {
			return
		}
	}
	row := a.rowIndexOf(i)
	if row < 0 {
		return
	}
	span := a.buttonRows[row]
	if next := i + dir; next >= span.first && next <= span.last && a.focusButton(next, dir) {
		return
	}
	a.regionMove(rowKey(row), float32(dir), 0, i)
}

// buttonVertical moves from a button to the region above or below its row.
func (a *app) buttonVertical(i int, dir float32) {
	if row := a.rowIndexOf(i); row >= 0 {
		a.regionMove(rowKey(row), 0, dir, i)
	}
}

// cycleKeyboardStops is Tab: the panes and the rows of buttons in reading order.
// With skipRows it leaves the rows out, as F6 does.
func (a *app) cycleKeyboardStops(current string, delta int, skipRows bool) {
	type stop struct {
		id  string
		seq int
	}
	var stops []stop
	for _, p := range a.visibleKeyboardPanes() {
		if !frameRegions[p.id] {
			stops = append(stops, stop{p.id, p.seq})
		}
	}
	curSeq := -1
	if n, ok := parseRowKey(current); ok && n < len(a.buttonRows) {
		curSeq = a.buttonRows[n].seq
	}
	if !skipRows {
		for i, r := range a.buttonRows {
			// Every row is a stop, a lone button included: nothing is left to
			// the arrows alone.
			stops = append(stops, stop{rowKey(i), r.seq})
		}
	}
	if len(stops) == 0 {
		return
	}
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].seq < stops[j].seq })
	at := -1
	if curSeq >= 0 {
		// A row F6 started from sits between two panes: the stop before it, going
		// back, or after it, going on.
		for i, s := range stops {
			if s.seq <= curSeq {
				at = i
			}
		}
		if delta < 0 && (at < 0 || stops[at].seq != curSeq) {
			// The row is not a stop itself: going back lands on the stop before it.
			at++
		}
	} else {
		at = slices.IndexFunc(stops, func(s stop) bool { return s.id == current })
		if at < 0 {
			at = 0
			if delta > 0 {
				at = -1
			}
		}
	}
	for range stops {
		at = (at + delta + len(stops)) % len(stops)
		target := stops[at].id
		if n, ok := parseRowKey(target); ok {
			// A row of buttons that cannot take the focus (all disabled) is
			// passed over.
			if a.focusButton(a.rowEntryButton(n, delta), delta) || a.focusRow(n) {
				return
			}
			continue
		}
		a.keyboardFocusVisible = true
		a.focusPane(target)
		return
	}
}

// focusRow focuses the first button of row n that takes the focus.
func (a *app) focusRow(n int) bool {
	return a.focusButton(a.buttonRows[n].first, 1)
}

// computeButtonRows groups the frame's buttons into rows: buttons that were
// built one after another with nothing between them, and sit on one line.
func (a *app) computeButtonRows() {
	a.buttonRows = a.buttonRows[:0]
	// The rows index the buttons of this frame. The next frame rebuilds the
	// buttons while key presses still go by these rows, so the rows keep the
	// places of their own buttons (rowButtonRect).
	a.rowButtonRects = a.rowButtonRects[:0]
	for _, b := range a.buttons {
		a.rowButtonRects = append(a.rowButtonRects, b.rect)
	}
	cur := -1
	for i, b := range a.buttons {
		if b.rect.W <= 0 || b.rect.H <= 0 {
			cur = -1
			continue
		}
		if cur >= 0 {
			row := &a.buttonRows[cur]
			prev := a.buttons[i-1]
			sameLine := min(b.rect.Y+b.rect.H, row.rect.Y+row.rect.H)-max(b.rect.Y, row.rect.Y) > min(b.rect.H, row.rect.H)/2
			if prev.rect.W > 0 && b.seq == prev.seq+1 && b.parent == prev.parent && sameLine && b.kind == prev.kind && b.kind != kindInput && b.kind != kindField && b.kind != kindChoice {
				row.last = i
				row.rect = unionRect(row.rect, b.rect)
				continue
			}
		}
		a.buttonRows = append(a.buttonRows, buttonRow{first: i, last: i, rect: b.rect, seq: b.seq})
		cur = len(a.buttonRows) - 1
	}
	// A lone stop that stands for an area, as a list's chosen item for the
	// whole list, is a region that size.
	for n, r := range a.buttonRows {
		if stop := a.buttons[r.first].stop; stop != nil && r.first == r.last {
			if area := stop.area.Bounds(); area.W > 0 {
				a.buttonRows[n].rect = area
			}
		}
	}
}

// rowButtonRect is where button i of the rows (buttonRows) sat; zero for an
// index the rows do not hold.
func (a *app) rowButtonRect(i int) ui.Rect {
	if i < 0 || i >= len(a.rowButtonRects) {
		return ui.Rect{}
	}
	return a.rowButtonRects[i]
}

func unionRect(a, b ui.Rect) ui.Rect {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.W, b.X+b.W), max(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// focusNearestToClick runs after a click that left no stop focused (a click on
// plain space): the stop nearest to the click takes the focus, so Tab and
// Shift+Tab go on from there rather than from the start of the page.
func (a *app) focusNearestToClick() {
	// This focus is only a keyboard starting point; a new click chooses it
	// afresh, and never scrolls: the nearest stop to a click on the status
	// bar may be a card scrolled under it. A press on text the user can select leaves the focus on it:
	// moved to a stop nearby, Copy would no longer be the selection's. A press
	// that opened a menu or a popover leaves the focus in it, as it took it:
	// moved to a stop nearby, the menu's keys would go to that stop, and so
	// would the keys typed after Escape closed it.
	a.blankFocus = ui.Element{}
	if c := a.keyWindow; c != nil && (c.FocusTakesText() || c.FocusSelectsText() || c.FocusInOverlay()) {
		return
	}
	if a.keyboardFocus != "" || a.modalOpen() || a.focusedKeyboardPane() != "" {
		return
	}
	for _, b := range a.buttons {
		if b.handle.FocusWithin() {
			return
		}
	}
	best, bestScore := "", float32(0)
	for id, r := range a.regionRects() {
		dx := max(r.X-a.clickX, 0, a.clickX-(r.X+r.W))
		dy := max(r.Y-a.clickY, 0, a.clickY-(r.Y+r.H))
		score := dx*dx + dy*dy
		if dx == 0 && dy == 0 {
			// Inside: the smallest stop around the point is the nearest.
			score = -1 / (r.W*r.H + 1)
		}
		if best == "" || score < bestScore {
			best, bestScore = id, score
		}
	}
	if best == "" {
		return
	}
	if n, ok := parseRowKey(best); ok {
		j := a.rowButtonNearest(n, a.clickX)
		a.buttons[j].handle.FocusRing(false)
		if a.tryButton(j, ui.FocusOptions{Silent: true, PreventScroll: true}) {
			a.quietStop = *a.buttons[j].handle
			if a.keyWindow != nil && a.keyWindow.FocusTakesText() {
				a.blankFocus = *a.buttons[j].handle
			}
		}
		return
	}
	a.focusPaneInPlace(best)
	if a.keyWindow != nil && a.keyWindow.FocusTakesText() {
		if handle := a.keyboardHandles[best]; handle != nil {
			a.blankFocus = *handle
		}
	}
}

// observeClicks makes a page's root box note where the pointer goes down, so Tab
// can start from the place the user clicked. It changes nothing else about the box.
func (a *app) observeClicks(root ui.Element) ui.Element {
	a.keyWindow = ui.Current()
	buttonSink = a
	root.DrawOver(safeDraw(func(p *ui.Painter, r ui.Rect) {
		if a.regionOverlay {
			a.drawRegionOverlay(p, r)
		}
	}))
	ui.Watch(func() bool { trackUI(); return a.regionOverlay }, func(_, _ bool) { root.Repaint() })
	return root.ObserveInput(safeEvent(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			r := root.Bounds()
			a.blankFocus = ui.Element{}
			a.clickPending, a.clickX, a.clickY = true, ev.X+r.X, ev.Y+r.Y
			// A click is not a keyboard move: the button it focuses shows
			// no ring until the keyboard moves the focus again.
			a.keyboardFocusVisible = false
			a.lastInputPointer = true
			if a.keyWindow != nil {
				a.keyWindow.Post(safeEvent0(a.settleClick))
			}
		case ui.InputKeyDown:
			a.lastInputPointer = false
			a.restoreQuietRing()
			if ev.Key != ui.KeyTab {
				a.clickPending = false
			}
		case ui.InputText, ui.InputCompose:
			// The user is typing into the control the blank click focused,
			// so its text owns ? from here on.
			a.blankFocus = ui.Element{}
		}
	}))
}

func (a *app) settleClick() {
	if !a.clickPending {
		return
	}
	a.clickPending = false
	a.layoutKeys()
	a.focusNearestToClick()
	// Tab goes on from where the user clicked, but the click is not a keyboard
	// move: no focus ring is drawn for it.
	a.keyboardFocusVisible = false
}
