package app

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// maxCodeColumns is how many columns the Editor splits into.
const maxCodeColumns = 4

// codeColumn is one column of the Editor: its tabs and the one on screen.
type codeColumn struct {
	id        int
	tabs      []string
	active    string
	activeTab int
	// preview is the one temporary tab replaced by the next ordinary open.
	// Editing or explicitly pinning that document clears this marker.
	preview string
	// tabScroll is how far the strip of tabs is scrolled.
	tabScroll *ui.ScrollState
}

// codeSide is the side of a column another one opens at.
type codeSide int

const (
	codeSideNone codeSide = iota
	codeSideLeft
	codeSideRight
	codeSideUp
	codeSideDown
)

func (side codeSide) vertical() bool { return side == codeSideUp || side == codeSideDown }
func (side codeSide) after() bool    { return side == codeSideRight || side == codeSideDown }

// codeSplit is how the columns divide the room: a column, or two parts side by
// side or one over the other.
type codeSplit struct {
	// column is a leaf's column id.
	column        int
	vertical      bool
	first, second *codeSplit
	// share is the first part's percent of the room, as its divider was dragged.
	share float32
}

func (n *codeSplit) leaf() bool { return n.first == nil }

// divide splits the leaf of column at, the new column of id taking side.
func (n *codeSplit) divide(at, id int, side codeSide) bool {
	if !n.leaf() {
		return n.first.divide(at, id, side) || n.second.divide(at, id, side)
	}
	if n.column != at {
		return false
	}
	old, added := &codeSplit{column: at}, &codeSplit{column: id}
	if !side.after() {
		old, added = added, old
	}
	*n = codeSplit{vertical: side.vertical(), first: old, second: added}
	return true
}

// without collapses the split that held the column of id.
func (n *codeSplit) without(id int) *codeSplit {
	if n.leaf() {
		if n.column == id {
			return nil
		}
		return n
	}
	n.first, n.second = n.first.without(id), n.second.without(id)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

// span is how many parts a run of splits in one direction holds, so that they
// start out equal.
func (n *codeSplit) span(vertical bool) int {
	if n.leaf() || n.vertical != vertical {
		return 1
	}
	return n.first.span(vertical) + n.second.span(vertical)
}

func (n *codeSplit) key() string {
	if n.leaf() {
		return strconv.Itoa(n.column)
	}
	direction := "|"
	if n.vertical {
		direction = "-"
	}
	return "(" + n.first.key() + direction + n.second.key() + ")"
}

// codeColumns are the Editor's columns, left to right and top to bottom. The one with the focus
// is embedded in codeState, so the code that opens, saves and closes "the
// active file" reads it there; columns holds the others at their places, and at
// the focused one's only a stale copy. A single column needs no list.
type codeColumns struct {
	columns []codeColumn
	focus   int
	lastID  int
	// layout places the columns; nil with a single one.
	layout *codeSplit
	// editors are the columns' editor views, for giving the focused one the
	// keyboard.
	editors map[int]ui.Element
}

func (s *codeState) columnCount() int { return max(1, len(s.columns)) }

// columnAt is the i-th column, in reading order. The pointer holds only until the
// columns or the focus change.
func (s *codeState) columnAt(i int) *codeColumn {
	if len(s.columns) == 0 || i == s.focus {
		return &s.codeColumn
	}
	return &s.columns[i]
}

func (s *codeState) columnIndex(id int) int {
	for i := range s.columnCount() {
		if s.columnAt(i).id == id {
			return i
		}
	}
	return -1
}

// columnByID is the column of that id, or an empty one for a column that has
// just closed and whose view is still being taken down.
func (s *codeState) columnByID(id int) *codeColumn {
	if i := s.columnIndex(id); i >= 0 {
		return s.columnAt(i)
	}
	return &codeColumn{id: id}
}

// tabColumn is the index of the first column holding path's tab, or -1.
func (s *codeState) tabColumn(path string) int {
	for i := range s.columnCount() {
		if slices.Contains(s.columnAt(i).tabs, path) {
			return i
		}
	}
	return -1
}

func (s *codeState) allTabs() []string {
	var tabs []string
	for i := range s.columnCount() {
		for _, path := range s.columnAt(i).tabs {
			if !slices.Contains(tabs, path) {
				tabs = append(tabs, path)
			}
		}
	}
	return tabs
}

func (s *codeState) setFocus(i int) {
	if i < 0 || i >= len(s.columns) || i == s.focus {
		return
	}
	s.columns[s.focus] = s.codeColumn
	s.focus = i
	s.codeColumn = s.columns[i]
}

// splitColumn adds an empty column at a side of the column of id and gives it
// the focus.
func (s *codeState) splitColumn(id int, side codeSide) {
	i := s.columnIndex(id)
	if i < 0 {
		return
	}
	if len(s.columns) == 0 {
		s.columns, s.focus = []codeColumn{s.codeColumn}, 0
		s.layout = &codeSplit{column: s.codeColumn.id}
	}
	s.columns[s.focus] = s.codeColumn
	s.lastID++
	s.layout.divide(id, s.lastID, side)
	if side.after() {
		i++
	}
	s.columns = slices.Insert(s.columns, i, codeColumn{id: s.lastID})
	s.focus = i
	s.codeColumn = s.columns[i]
}

// removeColumn takes the i-th column away, unless it is the only one. The focus
// stays where it was, or goes to the neighbor of a focused column removed.
func (s *codeState) removeColumn(i int) {
	if len(s.columns) < 2 || i < 0 || i >= len(s.columns) {
		return
	}
	s.columns[s.focus] = s.codeColumn
	s.layout = s.layout.without(s.columns[i].id)
	delete(s.editors, s.columns[i].id)
	s.columns = slices.Delete(s.columns, i, i+1)
	if i < s.focus || s.focus >= len(s.columns) {
		s.focus--
	}
	s.codeColumn = s.columns[s.focus]
	if len(s.columns) == 1 {
		s.columns, s.focus, s.layout = nil, 0, nil
	}
}

// dropTab takes path's tab out of a column, and chooses the one that takes its
// place when it was on screen.
func (c *codeColumn) dropTab(path string) {
	index := slices.Index(c.tabs, path)
	if index < 0 {
		return
	}
	if c.preview == path {
		c.preview = ""
	}
	c.tabs = slices.Delete(c.tabs, index, index+1)
	if len(c.tabs) == 0 {
		c.active, c.activeTab = "", 0
		return
	}
	if c.active == path {
		c.active = c.tabs[min(index, len(c.tabs)-1)]
	}
	c.activeTab = max(0, slices.Index(c.tabs, c.active))
}

// putTab shows path in a column, its tab before the tab of before, or last.
func (c *codeColumn) putTab(path, before string) {
	at := slices.Index(c.tabs, before)
	if at < 0 {
		at = len(c.tabs)
	}
	c.tabs = slices.Insert(c.tabs, at, path)
	c.active, c.activeTab = path, at
}

// keepCodeTab makes path's tab stay, whichever column holds it.
func (a *app) keepCodeTab(path string) {
	for i := range a.code.columnCount() {
		if column := a.code.columnAt(i); column.preview == path {
			column.preview = ""
		}
	}
}

// codeInColumn reports whether a column shows document, so what a language
// server says of it still has somewhere to go.
func (a *app) codeInColumn(document *codeDocument) bool {
	if document == nil {
		return false
	}
	for i := range a.code.columnCount() {
		if active := a.code.columnAt(i).active; active != "" && a.code.documents[active] == document {
			return true
		}
	}
	return false
}

func (a *app) codeColumnDocument(id int) *codeDocument {
	if active := a.code.columnByID(id).active; active != "" {
		return a.code.documents[active]
	}
	return nil
}

// focusCodeColumn gives a column the focus: its file is the one that saving,
// the shortcuts and the next open act on.
func (a *app) focusCodeColumn(id int) {
	i := a.code.columnIndex(id)
	if i < 0 || len(a.code.columns) == 0 || i == a.code.focus {
		return
	}
	a.code.setFocus(i)
	a.adoptFocusedCodeView()
	a.rememberShownCodeFile()
	redraw()
}

func (a *app) rememberShownCodeFile() {
	document := a.activeCodeDocument()
	if document != nil && document.diskPath == "" && !document.readOnly {
		a.rememberCodeFile(document.path)
	}
}

// splitCode opens a column beside the focused one, showing the same file.
func (a *app) splitCode(side codeSide) { a.splitCodeTab(a.code.active, a.code.id, side) }

func (a *app) splitCodeRight() { a.splitCode(codeSideRight) }

// splitCodeTab opens path in a new column at a side of the column of id, which
// keeps it too.
func (a *app) splitCodeTab(path string, id int, side codeSide) {
	if path == "" || a.code.columnIndex(id) < 0 || a.code.columnCount() >= maxCodeColumns {
		return
	}
	a.code.splitColumn(id, side)
	a.code.putTab(path, "")
	a.duplicateCodeView(path, id, a.code.id)
	a.adoptFocusedCodeView()
	a.rememberShownCodeFile()
	redraw()
}

// moveCodeTab moves path's tab from one column into another, before the tab of
// before or last. A moved tab stays; a column it leaves empty closes.
func (a *app) moveCodeTab(path string, from, to int, before string) {
	source, target := a.code.columnIndex(from), a.code.columnIndex(to)
	if source < 0 || target < 0 || before == path || !slices.Contains(a.code.columnAt(source).tabs, path) {
		return
	}
	// A column that already holds the file takes no second tab.
	held := slices.Contains(a.code.columnAt(target).tabs, path)
	if from != to {
		if !held {
			a.moveCodeView(path, from, to)
		}
		a.code.columnAt(source).dropTab(path)
	}
	column := a.code.columnAt(target)
	if held && from != to {
		column.active, column.activeTab = path, slices.Index(column.tabs, path)
	} else {
		column.dropTab(path)
		column.putTab(path, before)
	}
	a.code.setFocus(target)
	if len(a.code.columnAt(source).tabs) == 0 {
		a.code.removeColumn(source)
	}
	a.trimCodeViews(path)
	a.adoptFocusedCodeView()
	a.rememberShownCodeFile()
	redraw()
}

// moveCodeTabBeside moves path's tab from a column into a new one at a side of
// the column of id.
func (a *app) moveCodeTabBeside(path string, from, id int, side codeSide) {
	source := a.code.columnIndex(from)
	if source < 0 || a.code.columnIndex(id) < 0 || !slices.Contains(a.code.columnAt(source).tabs, path) {
		return
	}
	alone := len(a.code.columnAt(source).tabs) == 1
	// Beside itself, a column's only tab is where it already is.
	if alone && from == id || !alone && a.code.columnCount() >= maxCodeColumns {
		return
	}
	a.code.columnAt(source).dropTab(path)
	a.code.splitColumn(id, side)
	a.code.putTab(path, "")
	a.moveCodeView(path, from, a.code.id)
	if i := a.code.columnIndex(from); len(a.code.columnAt(i).tabs) == 0 {
		a.code.removeColumn(i)
	}
	a.trimCodeViews(path)
	a.adoptFocusedCodeView()
	a.rememberShownCodeFile()
	redraw()
}

func (a *app) closeCodeColumn(id int) {
	i := a.code.columnIndex(id)
	if i < 0 || len(a.code.columnAt(i).tabs) > 0 {
		return
	}
	a.code.removeColumn(i)
	redraw()
}

// codeColumnsKey changes when a column opens or closes.
func (a *app) codeColumnsKey() string {
	if a.code.layout == nil {
		return strconv.Itoa(a.code.id)
	}
	return a.code.layout.key()
}

// codeColumnsView lays the columns out as they were split.
func (a *app) codeColumnsView() {
	if a.code.layout == nil {
		a.codeColumnView(a.code.id)
		return
	}
	dividers := 0
	a.codeSplitView(a.code.layout, &dividers)
}

func (a *app) codeSplitView(node *codeSplit, dividers *int) {
	if node.leaf() {
		a.codeColumnView(node.column)
		return
	}
	first, second := node.first.span(node.vertical), node.second.span(node.vertical)
	even := 100 * float32(first) / float32(first+second)
	node.share = even
	*dividers++
	splitWithGrip(trf("%s %d", tr("Resize editor columns"), *dividers), &node.share, node.vertical, even,
		func() { a.codeSplitView(node.first, dividers) }, func() { a.codeSplitView(node.second, dividers) })
}

// codeTabDrag carries a tab's file and column, not its place among the tabs:
// those may change while it is dragged.
type codeTabDrag struct {
	path   string
	column int
}

// codeDropZone is where a tab dropped on a column's body would go.
type codeDropZone struct {
	over bool
	// side is where a new column opens, or codeSideNone to join this one.
	side codeSide
}

// codeDropAt is the zone under at: a quarter at each edge of a column opens a
// column there, the nearer edge winning in a corner.
func codeDropAt(bounds ui.Rect, at ui.Point) codeDropZone {
	zone := codeDropZone{over: true}
	if bounds.W <= 0 || bounds.H <= 0 {
		return zone
	}
	x, y := (at.X-bounds.X)/bounds.W, (at.Y-bounds.Y)/bounds.H
	nearest := float32(0.25)
	for _, edge := range []struct {
		distance float32
		side     codeSide
	}{{x, codeSideLeft}, {1 - x, codeSideRight}, {y, codeSideUp}, {1 - y, codeSideDown}} {
		if edge.distance < nearest {
			nearest, zone.side = edge.distance, edge.side
		}
	}
	return zone
}

// codeColumnView is one column: its tabs over the file it shows.
func (a *app) codeColumnView(id int) {
	column := func() *codeColumn { return a.code.columnByID(id) }
	box := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).
		Label(tr("Editor column"))
	// A press or a key in a column makes it the one the app acts on, before
	// what was pressed runs.
	box.ObserveInput(safeEvent(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown || event.Kind == ui.InputKeyDown {
			a.focusCodeColumn(id)
		}
	}))
	zone := ui.NewSignal(codeDropZone{})
	box.OnDragMove(safeEvent2(func(_ codeTabDrag, at ui.Point) { zone.Set(codeDropAt(box.Bounds(), at)) }))
	box.OnDragOver(safeEvent2(func(_ codeTabDrag, over bool) {
		if !over {
			zone.Set(codeDropZone{})
		}
	}))
	box.OnDrop(safeEvent2(func(dragged codeTabDrag, at ui.Point) {
		zone.Set(codeDropZone{})
		if side := codeDropAt(box.Bounds(), at).side; side != codeSideNone {
			a.moveCodeTabBeside(dragged.path, dragged.column, id, side)
		} else {
			a.moveCodeTab(dragged.path, dragged.column, id, "")
		}
	}))
	box.Children(func() {
		ui.Show(live(func() bool { return len(column().tabs) > 0 }), func() {
			a.codeTabs(id)
			ui.DynamicOn(live(func() *codeDocument { return a.codeColumnDocument(id) }), func(document *codeDocument) {
				if document == nil {
					a.codeEmptyEditor(id)
					return
				}
				a.codeDocumentProblemStrip(document)
				a.codeDocumentHeader(document, id)
				ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
				a.codeDocumentViewIn(document, id)
			})
		}, func() {
			a.codeEmptyEditor(id)
			ui.Show(live(func() bool { return a.code.columnCount() > 1 }), func() {
				ui.Row().Style(s.Justify(s.Center), s.Padding(0, 0, 24)).Children(func() {
					compactTextButton(navButton(tr("Close column"))).Label(tr("Close column")).
						OnClick(handler(func() { a.closeCodeColumn(id) }))
				})
			})
		})
		// The half of the column a drop would open in, or all of it.
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			at := zone.Get()
			if !at.over {
				return s.Of(s.Left(0), s.Top(0), s.Width(0), s.Height(0), s.Opacity(0))
			}
			left, top, width, height := float32(0), float32(0), float32(100), float32(100)
			switch at.side {
			case codeSideLeft:
				width = 50
			case codeSideRight:
				left, width = 50, 50
			case codeSideUp:
				height = 50
			case codeSideDown:
				top, height = 50, 50
			}
			return s.Of(s.Left(s.Percent(left)), s.Top(s.Percent(top)), s.Width(s.Percent(width)), s.Height(s.Percent(height)),
				s.Background(s.Palette.Accent), s.Opacity(0.18))
		}))
	})
}
