package app

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Every button, field and choice made through the helpers here is a keyboard
// stop. Elements last, so a stop is recorded as it is made and dropped with the
// component that made it; rows and reading order are worked out from where the
// stops sit when a key is pressed (layoutKeys).

// keyStop is one recorded control.
type keyStop struct {
	el     ui.Element
	kind   buttonKind
	window *ui.Context

	// skip leaves the control out of the stops while it says so.
	skip func() bool
	// vertical is what Up and Down do on the control in place of moving to
	// the region above or below.
	vertical func(dir float32)
	// area is what the control stands for as a region, where that is more
	// than the control: a list's chosen item stands for the list.
	area ui.Element
	// back is the stop Left goes back to from the control.
	back ui.Element
}

var keyStops []*keyStop

// recordStop records el as a stop of the given kind. Recording an element again
// changes its kind.
func recordStop(el ui.Element, kind buttonKind) ui.Element {
	window := ui.Current()
	if stop := stopOf(el); stop != nil {
		stop.kind = kind
		return el
	}
	stop := &keyStop{el: el, kind: kind, window: window}
	keyStops = append(keyStops, stop)
	ui.OnCleanup(safeEvent0(func() {
		keyStops = slices.DeleteFunc(keyStops, func(s *keyStop) bool { return s == stop })
	}))
	el.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		return buttonSink != nil && buttonSink.stopKey(stop, event)
	}))
	for _, d := range regionArrows {
		id := "bar/" + strings.ToLower(d.name)
		el.DescribeShortcut(ui.ShortcutDescriptor{ID: id, AlreadyRecorded: true}, 0, d.key)
	}
	return el
}

func stopOf(el ui.Element) *keyStop {
	for _, stop := range keyStops {
		if stop.el == el {
			return stop
		}
	}
	return nil
}

// dropStop leaves a control of the window's chrome out of the page's stops.
func dropStop(el ui.Element) {
	keyStops = slices.DeleteFunc(keyStops, func(s *keyStop) bool { return s.el == el })
}

// skipStop, stopVertical, stopArea and stopBack adjust a recorded control; they
// do nothing to one that was not recorded.
func skipStop(el ui.Element, skip func() bool) {
	if stop := stopOf(el); stop != nil {
		stop.skip = skip
	}
}

func stopVertical(el ui.Element, run func(dir float32)) {
	if stop := stopOf(el); stop != nil {
		stop.vertical = run
	}
}

func stopArea(el, area ui.Element) {
	if stop := stopOf(el); stop != nil {
		stop.area = area
	}
}

func stopBack(el, to ui.Element) {
	if stop := stopOf(el); stop != nil {
		stop.back = to
	}
}

// keyGroup is a box whose controls are read together, as an island card.
type keyGroup struct {
	el     ui.Element
	window *ui.Context
}

var keyGroups []*keyGroup

func recordGroup(el ui.Element) ui.Element {
	group := &keyGroup{el, ui.Current()}
	keyGroups = append(keyGroups, group)
	ui.OnCleanup(safeEvent0(func() {
		keyGroups = slices.DeleteFunc(keyGroups, func(g *keyGroup) bool { return g == group })
	}))
	return el
}

// paneEntry is one keyboard pane the app's views have made.
type paneEntry struct {
	id   string
	el   *ui.Element
	list bool
	// framed says that something around the pane shows that it is the one in
	// use, so that it needs no outline of its own. Nil for never.
	framed func() bool
}

// layoutItem is a stop, a pane or a group where it sits now.
type layoutItem struct {
	rect     ui.Rect
	stop     *keyStop
	pane     *paneEntry
	holds    bool // a pane or a group, which can hold others
	children []*layoutItem
}

// layoutKeys reads where the panes and stops sit and numbers them in reading
// order: a.keyboardPanes, a.keyboardRects, a.buttons and a.buttonRows are what
// the keys move by. Call it before acting on a key.
func (a *app) layoutKeys() {
	var holders, items []*layoutItem
	add := func(item *layoutItem) {
		items = append(items, item)
		if item.holds {
			holders = append(holders, item)
		}
	}
	rects := map[string]ui.Rect{}
	lists := map[string]bool{}
	panes := map[string]*paneEntry{}
	for _, p := range a.paneEntries {
		if r := p.el.Bounds(); r.W > 0 && r.H > 0 {
			panes[p.id] = p
			rects[p.id] = r
			lists[p.id] = p.list
		}
	}
	for _, p := range a.paneEntries {
		if panes[p.id] == p {
			add(&layoutItem{rect: rects[p.id], pane: p, holds: true})
		}
	}
	for _, g := range keyGroups {
		if a.keyWindow != nil && g.window != a.keyWindow {
			continue
		}
		if r := g.el.Bounds(); r.W > 0 && r.H > 0 {
			add(&layoutItem{rect: r, holds: true})
		}
	}
	a.keyboardRects, a.listPaneIDs = rects, lists

	var stops []*layoutItem
	var tabs []ui.Rect
	for _, stop := range keyStops {
		if a.keyWindow != nil && stop.window != a.keyWindow || stop.skip != nil && stop.skip() {
			continue
		}
		r := stop.el.Bounds()
		if r.W <= 0 || r.H <= 0 || a.insideListPane(r) {
			continue
		}
		if stop.kind == kindTab {
			tabs = append(tabs, r)
		}
		stops = append(stops, &layoutItem{rect: r, stop: stop})
	}
	for _, item := range stops {
		// A button inside a tab, as its close button, goes with the tab.
		if item.stop.kind == kindButton && slices.ContainsFunc(tabs, func(t ui.Rect) bool { return centerIn(t, item.rect) }) {
			continue
		}
		add(item)
	}

	area := func(r ui.Rect) float32 { return r.W * r.H }
	var top []*layoutItem
	for i, item := range items {
		var parent *layoutItem
		for _, h := range holders {
			if h == item || !contains(h.rect, item.rect) {
				continue
			}
			// Boxes of one size nest in the order they were listed.
			if area(h.rect) < area(item.rect) || area(h.rect) == area(item.rect) && item.holds && slices.Index(items, h) > i {
				continue
			}
			if parent == nil || area(h.rect) < area(parent.rect) {
				parent = h
			}
		}
		if parent == nil {
			top = append(top, item)
		} else {
			parent.children = append(parent.children, item)
		}
	}

	a.keyboardPanes = a.keyboardPanes[:0]
	a.buttons = a.buttons[:0]
	seq, groups := 0, 0
	var walk func(items []*layoutItem, parent int)
	walk = func(items []*layoutItem, parent int) {
		for _, item := range readingOrder(items) {
			switch {
			case item.pane != nil:
				seq++
				a.keyboardPanes = append(a.keyboardPanes, keyboardPane{item.pane.id, item.pane.el, seq})
			case item.stop != nil:
				seq++
				rec := buttonRec{handle: &item.stop.el, rect: item.rect, seq: seq, kind: item.stop.kind, parent: parent, stop: item.stop}
				a.buttons = append(a.buttons, rec)
			}
			if len(item.children) > 0 {
				groups++
				walk(item.children, groups)
			}
		}
	}
	walk(top, 0)
	a.computeButtonRows()
}

// readingOrder sorts boxes beside one another into reading order, cutting them
// apart where a gap runs through all of them: into columns first where they
// hold others, as a page's list beside its details, and into lines first where
// they are bare controls.
func readingOrder(items []*layoutItem) []*layoutItem {
	if len(items) < 2 {
		return items
	}
	columns := slices.ContainsFunc(items, func(i *layoutItem) bool { return i.holds })
	for _, byColumn := range []bool{columns, !columns} {
		span := func(r ui.Rect) (float32, float32) {
			if byColumn {
				return r.X, r.X + r.W
			}
			return r.Y, r.Y + r.H
		}
		sorted := slices.Clone(items)
		slices.SortStableFunc(sorted, func(x, y *layoutItem) int {
			a0, _ := span(x.rect)
			b0, _ := span(y.rect)
			return cmp.Compare(a0, b0)
		})
		var parts [][]*layoutItem
		var end float32
		for _, item := range sorted {
			from, to := span(item.rect)
			if len(parts) == 0 || from >= end-1 {
				parts = append(parts, nil)
				end = to
			}
			parts[len(parts)-1] = append(parts[len(parts)-1], item)
			end = max(end, to)
		}
		if len(parts) > 1 {
			var out []*layoutItem
			for _, part := range parts {
				out = append(out, readingOrder(part)...)
			}
			return out
		}
	}
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(x, y *layoutItem) int {
		// Controls of one line, whose heights differ by a hair, read from
		// left to right.
		if abs32((x.rect.Y+x.rect.H/2)-(y.rect.Y+y.rect.H/2)) < min(x.rect.H, y.rect.H)/2 {
			return cmp.Compare(x.rect.X, y.rect.X)
		}
		return cmp.Or(cmp.Compare(x.rect.Y, y.rect.Y), cmp.Compare(x.rect.X, y.rect.X))
	})
	return out
}

func centerIn(outer, inner ui.Rect) bool {
	cx, cy := inner.X+inner.W/2, inner.Y+inner.H/2
	return cx >= outer.X && cx <= outer.X+outer.W && cy >= outer.Y && cy <= outer.Y+outer.H
}

// stopIndex is where el is among the laid out stops, -1 if it is none.
func (a *app) stopIndex(el ui.Element) int {
	return slices.IndexFunc(a.buttons, func(b buttonRec) bool { return *b.handle == el })
}

// moveFromStop is an arrow leaving a recorded control for the region that way.
func (a *app) moveFromStop(el ui.Element, dx, dy float32) bool {
	a.layoutKeys()
	i := a.stopIndex(el)
	row := a.rowIndexOf(i)
	return i >= 0 && row >= 0 && a.regionMove(rowKey(row), dx, dy, i)
}

// focusStop puts the focus on a recorded control.
func (a *app) focusStop(el ui.Element) bool {
	a.layoutKeys()
	i := a.stopIndex(el)
	return i >= 0 && a.focusButton(i, 0)
}

// stopKey is what the arrows and Tab do on a recorded control. A control keeps
// the keys that lead nowhere.
func (a *app) stopKey(stop *keyStop, event ui.KeyEvent) bool {
	tab := event.Key == ui.KeyTab && (event.Mods == 0 || event.Mods == ui.Shift)
	var dir *regionArrow
	for i := range regionArrows {
		if event.Mods == 0 && event.Key == regionArrows[i].key {
			dir = &regionArrows[i]
		}
	}
	// A dialog owns the keyboard; its buttons keep the toolkit's own order.
	if !tab && dir == nil || a.modalOpenExceptDiffFullscreen() {
		return false
	}
	a.layoutKeys()
	i := a.stopIndex(stop.el)
	row := a.rowIndexOf(i)
	if i < 0 || row < 0 {
		return false
	}
	a.restoreQuietRing()
	key := rowKey(row)
	if tab {
		if a.settings.DisableShortcuts {
			return false
		}
		// A row is one stop of Tab; the arrows walk its buttons.
		delta := 1
		if event.Mods == ui.Shift {
			delta = -1
		}
		handler(func() { a.cycleKeyboardStops(key, delta, false) })()
		return true
	}
	vertical := dir.dy != 0
	var run func()
	label, id := tr("Move between buttons and panels"), "bar/"+strings.ToLower(dir.name)
	switch stop.kind {
	case kindInput:
		return false
	case kindField, kindChoice:
		if !vertical {
			return false
		}
		id = "field/" + strings.ToLower(dir.name)
		label = tr("Move up out of the field")
		if dir.dy > 0 {
			label = tr("Move down out of the field")
		}
		if a.canRegionMove(key, 0, dir.dy) {
			run = func() { a.buttonVertical(i, dir.dy) }
		}
	default:
		switch {
		case vertical && stop.vertical != nil:
			run = func() { stop.vertical(dir.dy) }
		case vertical:
			if a.canRegionMove(key, 0, dir.dy) {
				run = func() { a.buttonVertical(i, dir.dy) }
			}
		default:
			span := a.buttonRows[row]
			within := dir.dx < 0 && (i > span.first || stop.back.Valid()) || dir.dx > 0 && i < span.last
			if within || a.canRegionMove(key, dir.dx, 0) {
				run = func() { a.buttonMove(i, int(dir.dx)) }
			}
		}
	}
	if run == nil {
		return false
	}
	handler(func() { a.invokeShortcut(shortcut(id, dir.name, label), shortcutCallback(run)) })()
	return true
}

// keepStopArrows gives a menu button that is a stop its Up and Down back: the
// button opens its menu with them, ahead of the stop's own keys. Where they
// lead nowhere it still does.
func keepStopArrows(el ui.Element) {
	stop := stopOf(el)
	if stop == nil {
		return
	}
	el.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if event.Key != ui.KeyUp && event.Key != ui.KeyDown {
			return false
		}
		return buttonSink != nil && buttonSink.stopKey(stop, event)
	}))
}

// barMember records a button of the page being made.
func barMember(button ui.Element) { recordStop(button, kindButton) }

// barTab records a tab of a tab strip.
func barTab(tab ui.Element) { recordStop(tab, kindTab) }

// navButton, navPrimaryButton and navButtonBase are the page's button
// constructors: every button made through them is a keyboard stop.
func navButton(label string) ui.Element { return recordedButton(ui.Button(label)) }

func navPrimaryButton(label string) ui.Element {
	return recordedButton(ui.PrimaryButton(label)).Style(themed(func(t *ui.Theme) s.Attr {
		if !spaceTheme(t) {
			return s.Of()
		}
		return spaceButton(t)
	}))
}

func navButtonBase() ui.Element { return recordedButton(ui.ButtonBase()) }

func recordedButton(button ui.Element) ui.Element { return recordStop(button, kindButton) }

// recordedInput makes a field, a check box, a switch or a choice a keyboard
// stop that keeps its own keys.
func recordedInput(e ui.Element) ui.Element { return recordStop(e, kindInput) }

// recordedField is recordedInput for a one-line text field. Call the input's own
// methods before it, as it returns a plain element.
func recordedField(e ui.Element) ui.Element { return recordStop(e, kindField) }

// recordedChoice is recordedInput for a side-by-side choice of n, as a
// segmented control whose chosen index is *selected: Left and Right pick the
// one before or after.
func recordedChoice(e ui.Element, selected *int, n int) ui.Element {
	recordStop(e, kindChoice)
	if selected != nil && n > 1 {
		e.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
			delta := 0
			switch {
			case event.Mods != 0:
			case event.Key == ui.KeyLeft:
				delta = -1
			case event.Key == ui.KeyRight:
				delta = 1
			}
			if delta == 0 {
				return false
			}
			*selected = (*selected + delta + n) % n
			redraw()
			return true
		}))
	}
	return e
}

func abs32(v float32) float32 { return max(v, -v) }
