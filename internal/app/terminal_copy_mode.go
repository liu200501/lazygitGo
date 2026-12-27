package app

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/rivo/uniseg"
)

// Copy mode moves over a terminal's text by the keyboard, selects and copies it.
// The keys are vi's, as tmux and herdr have them.

// copyRows is the part of a terminal that copy mode reads.
type copyRows interface {
	Viewport() terminal.Viewport
	RowText(y int) string
	ScrollToRow(row int)
}

// copyCell is one character of a row, by the column it starts in.
type copyCell struct {
	col, width int
	text       string
}

type copyPoint struct{ row, col int }

func (p copyPoint) before(q copyPoint) bool { return p.row < q.row || p.row == q.row && p.col < q.col }

type copyMode struct {
	rows copyRows
	copyPoint
	// want is the column that moves up and down keep to.
	want int
	// from is where the selection began, and lines selects whole ones.
	selecting, lines bool
	from             copyPoint
	// asking shows the field for a search, back says it goes up, and lost that
	// nothing was found.
	asking, back, lost bool
	query              string
	read               map[int][]copyCell
}

func newCopyMode(rows copyRows, row int) *copyMode {
	view := rows.Viewport()
	if row < view.Top || row >= view.Top+view.Rows {
		row = view.Top + view.Rows - 1
	}
	m := &copyMode{rows: rows, copyPoint: copyPoint{row: max(min(row, lastRow(view)), 0)}}
	return m
}

func lastRow(view terminal.Viewport) int { return max(view.Total, view.Rows) - 1 }

func (m *copyMode) last() int { return lastRow(m.rows.Viewport()) }

func splitCells(text string) []copyCell {
	var cells []copyCell
	col, state := 0, -1
	for text != "" {
		var cluster string
		var width int
		cluster, text, width, state = uniseg.FirstGraphemeClusterInString(text, state)
		width = max(width, 1)
		cells = append(cells, copyCell{col, width, cluster})
		col += width
	}
	return cells
}

// line reads a row, and scrolls to it where it is not on show.
func (m *copyMode) line(row int) []copyCell {
	if cells, ok := m.read[row]; ok {
		return cells
	}
	if row < 0 || row > m.last() {
		return nil
	}
	view := m.rows.Viewport()
	if row < view.Top || row >= view.Top+view.Rows {
		m.rows.ScrollToRow(row)
		view = m.rows.Viewport()
	}
	if m.read == nil {
		m.read = map[int][]copyCell{}
	}
	for y := range view.Rows {
		m.read[view.Top+y] = splitCells(strings.TrimRight(m.rows.RowText(y), " "))
	}
	return m.read[row]
}

// at is the place in a row's characters of a column.
func at(cells []copyCell, col int) int {
	for i := len(cells) - 1; i > 0; i-- {
		if cells[i].col <= col {
			return i
		}
	}
	return 0
}

func (m *copyMode) toCell(i int) {
	cells := m.line(m.row)
	if m.col = 0; len(cells) > 0 {
		m.col = cells[min(max(i, 0), len(cells)-1)].col
	}
	m.want = m.col
}

func (m *copyMode) toRow(row int) {
	m.row = min(max(row, 0), m.last())
	m.col = 0
	if cells := m.line(m.row); len(cells) > 0 {
		m.col = cells[at(cells, m.want)].col
	}
}

func cellKind(cell copyCell) int {
	r := []rune(cell.text)[0]
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return 1
	}
	return 2
}

// step goes one character on or back, over the ends of rows, and says whether
// there was one. A new row counts as a blank.
func (m *copyMode) step(by int) (kind int, ok bool) {
	cells := m.line(m.row)
	if i := at(cells, m.col) + by; i >= 0 && i < len(cells) {
		m.col = cells[i].col
		return cellKind(cells[i]), true
	}
	if m.row+by < 0 || m.row+by > m.last() {
		return 0, false
	}
	m.row += by
	m.col = 0
	if next := m.line(m.row); by < 0 && len(next) > 0 {
		m.col = next[len(next)-1].col
	}
	return 0, true
}

func (m *copyMode) kind() int {
	if cells := m.line(m.row); len(cells) > 0 {
		return cellKind(cells[at(cells, m.col)])
	}
	return 0
}

func (m *copyMode) nextWord() {
	start, row := m.kind(), m.row
	for {
		_, ok := m.step(1)
		if !ok {
			break
		}
		kind := m.kind()
		if kind != 0 && (kind != start || m.row != row) {
			break
		}
		if kind == 0 {
			start = 0
		}
	}
	m.want = m.col
}

func (m *copyMode) wordEnd() {
	for {
		if _, ok := m.step(1); !ok || m.kind() != 0 {
			break
		}
	}
	m.toEdge(1)
}

func (m *copyMode) wordStart() {
	for {
		if _, ok := m.step(-1); !ok || m.kind() != 0 {
			break
		}
	}
	m.toEdge(-1)
}

// toEdge goes to the end of the word the cursor is in.
func (m *copyMode) toEdge(by int) {
	cells := m.line(m.row)
	i := at(cells, m.col)
	for len(cells) > 0 && i+by >= 0 && i+by < len(cells) && cellKind(cells[i+by]) == cellKind(cells[i]) {
		i += by
	}
	m.toCell(i)
}

func (m *copyMode) paragraph(by int) {
	row := m.row + by
	for row > 0 && row < m.last() && len(m.line(row)) == 0 {
		row += by
	}
	for row > 0 && row < m.last() && len(m.line(row)) > 0 {
		row += by
	}
	m.want = 0
	m.toRow(row)
}

// find goes to the next place with the query, and round once from the other
// end. Capitals count only where the query has some.
func (m *copyMode) find(back bool) {
	if m.query == "" {
		return
	}
	fold := strings.ToLower
	if m.query != strings.ToLower(m.query) {
		fold = func(text string) string { return text }
	}
	query, rows, view := fold(m.query), m.last()+1, m.rows.Viewport()
	by := 1
	if back {
		by = -1
	}
	for n := range rows + 1 {
		row := ((m.row+by*n)%rows + rows) % rows
		cells := m.line(row)
		var text strings.Builder
		starts := map[int]int{}
		for _, cell := range cells {
			starts[text.Len()] = cell.col
			text.WriteString(fold(cell.text))
		}
		found := -1
		for from := 0; ; {
			i := strings.Index(text.String()[from:], query)
			if i < 0 {
				break
			}
			col, whole := starts[from+i]
			from += i + 1
			beyond := n > 0 && n < rows || n == 0 && (!back && col > m.col || back && col < m.col) || n == rows
			if !whole || !beyond {
				continue
			}
			if found = col; !back {
				break
			}
		}
		if found >= 0 {
			m.row, m.col, m.want, m.lost = row, found, found, false
			return
		}
	}
	m.lost = true
	m.rows.ScrollToRow(view.Top)
}

// span is the selection, first point first.
func (m *copyMode) span() (copyPoint, copyPoint) {
	if m.copyPoint.before(m.from) {
		return m.copyPoint, m.from
	}
	return m.from, m.copyPoint
}

// part is the columns of a row that are selected.
func (m *copyMode) part(row int) (from, to int, ok bool) {
	first, last := m.span()
	if !m.selecting || row < first.row || row > last.row {
		return 0, 0, false
	}
	cells := m.line(row)
	end := 0
	if len(cells) > 0 {
		end = cells[len(cells)-1].col + cells[len(cells)-1].width
	}
	if m.lines {
		return 0, max(end, 1), true
	}
	if row == first.row {
		from = first.col
	}
	if row == last.row && len(cells) > 0 {
		cell := cells[at(cells, last.col)]
		end = min(end, cell.col+cell.width)
	}
	return from, max(end, from+1), true
}

// text is what is selected, or the row without a selection. Rows that go on in
// the next one are joined, but for a full-screen program's.
func (m *copyMode) text() string {
	first, last := m.span()
	if !m.selecting {
		first, last = m.copyPoint, m.copyPoint
	}
	view := m.rows.Viewport()
	var out strings.Builder
	for row := first.row; row <= last.row; row++ {
		from, to, ok := m.part(row)
		cells, end := m.line(row), 0
		for _, cell := range cells {
			if !ok || cell.col >= from && cell.col < to {
				out.WriteString(cell.text)
			}
			end = cell.col + cell.width
		}
		if row < last.row && (view.Alt || end < view.Cols) {
			out.WriteByte('\n')
		}
	}
	if m.lines && m.selecting {
		out.WriteByte('\n')
	}
	return out.String()
}

type copyOutcome int

const (
	copyStays copyOutcome = iota
	copyLeaves
	copyTakes
	// copyPasses is a key that is not copy mode's.
	copyPasses
)

func (m *copyMode) key(mods ui.Modifiers, key ui.Key) copyOutcome {
	view := m.rows.Viewport()
	if mods == ui.Ctrl {
		switch key {
		case ui.KeyU:
			m.toRow(m.row - view.Rows/2)
		case ui.KeyD:
			m.toRow(m.row + view.Rows/2)
		case ui.KeyB:
			m.toRow(m.row - view.Rows)
		case ui.KeyF:
			m.toRow(m.row + view.Rows)
		case ui.KeyC:
			return copyLeaves
		default:
			return copyPasses
		}
		return copyStays
	}
	if mods&^ui.Shift != 0 {
		return copyPasses
	}
	cells := m.line(m.row)
	i := at(cells, m.col)
	if mods == ui.Shift {
		switch key {
		case ui.KeyG:
			m.toRow(m.last())
		case ui.KeyH:
			m.toRow(view.Top)
		case ui.KeyM:
			m.toRow(view.Top + view.Rows/2)
		case ui.KeyL:
			m.toRow(view.Top + view.Rows - 1)
		case ui.KeyN:
			m.find(!m.back)
		case ui.KeyV:
			m.selectFrom(true)
		case ui.KeyBracketLeft:
			m.paragraph(-1)
		case ui.KeyBracketRight:
			m.paragraph(1)
		case ui.KeySlash:
			m.asking, m.back = true, true
		case ui.Key4:
			m.toCell(len(cells) - 1)
		case ui.Key6:
			m.toText(cells)
		}
		return copyStays
	}
	switch key {
	case ui.KeyH, ui.KeyLeft, ui.KeyBackspace:
		m.toCell(i - 1)
	case ui.KeyL, ui.KeyRight:
		m.toCell(i + 1)
	case ui.KeyK, ui.KeyUp:
		m.toRow(m.row - 1)
	case ui.KeyJ, ui.KeyDown:
		m.toRow(m.row + 1)
	case ui.KeyPageUp:
		m.toRow(m.row - view.Rows)
	case ui.KeyPageDown:
		m.toRow(m.row + view.Rows)
	case ui.Key0, ui.KeyHome:
		m.toCell(0)
	case ui.KeyEnd:
		m.toCell(len(cells) - 1)
	case ui.KeyG:
		m.toRow(0)
	case ui.KeyW:
		m.nextWord()
	case ui.KeyB:
		m.wordStart()
	case ui.KeyE:
		m.wordEnd()
	case ui.KeyV, ui.KeySpace:
		m.selectFrom(false)
	case ui.KeySlash:
		m.asking, m.back = true, false
	case ui.KeyN:
		m.find(m.back)
	case ui.KeyY, ui.KeyEnter:
		return copyTakes
	case ui.KeyQ:
		return copyLeaves
	case ui.KeyEscape:
		if !m.selecting {
			return copyLeaves
		}
		m.selecting = false
	}
	return copyStays
}

func (m *copyMode) toText(cells []copyCell) {
	m.toCell(max(slices.IndexFunc(cells, func(cell copyCell) bool { return cellKind(cell) != 0 }), 0))
}

// selectFrom begins a selection, turns one into the other kind, or drops it.
func (m *copyMode) selectFrom(lines bool) {
	if !m.selecting {
		m.selecting, m.from = true, m.copyPoint
	} else if m.lines == lines {
		m.selecting = false
	}
	m.lines = lines
}

// show scrolls so that the cursor is in view.
func (m *copyMode) show() {
	view := m.rows.Viewport()
	switch {
	case m.row < view.Top:
		m.rows.ScrollToRow(m.row)
	case m.row >= view.Top+view.Rows:
		m.rows.ScrollToRow(m.row - view.Rows + 1)
	}
}

// paint draws the selection and the cursor over the terminal.
func (m *copyMode) paint(p *ui.Painter, c terminal.CursorPaint) {
	if c.Layer != terminal.CursorOver {
		return
	}
	view := m.rows.Viewport()
	box := func(row, from, to int) ui.Rect {
		return ui.Rect{X: c.Grid.X + float32(from)*c.CellSize.Width, Y: c.Grid.Y + float32(row-view.Top)*c.CellSize.Height,
			W: float32(to-from) * c.CellSize.Width, H: c.CellSize.Height}
	}
	for row := view.Top; row < view.Top+view.Rows; row++ {
		if from, to, ok := m.part(row); ok {
			p.Fill(box(row, from, min(to, view.Cols)), s.RGBA(80, 150, 255, 0.38), 0)
		}
	}
	if m.row < view.Top || m.row >= view.Top+view.Rows {
		return
	}
	width := 1
	if cells := m.line(m.row); len(cells) > 0 {
		width = cells[at(cells, m.col)].width
	}
	cursor := box(m.row, m.col, m.col+width)
	p.Fill(cursor, s.RGBA(255, 190, 60, 0.95), 0)
	c.DrawText(p, cursor, s.RGBA(20, 20, 20, 1))
}

func (a *app) startCopyMode(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil || session.pane == nil || session.copying != nil {
		return
	}
	pane := session.pane
	row, _ := pane.CursorRow()
	session.copying = newCopyMode(pane, row)
	pane.SetCursorPainter(session.copying.paint)
	redraw()
}

func (a *app) endCopyMode(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil || session.copying == nil {
		return
	}
	session.copying = nil
	if session.pane != nil {
		session.pane.SetCursorPainter(nil)
		session.pane.ScrollToBottom()
	}
	redraw()
}

// copyModeKey is a key pressed in a terminal in copy mode.
func (a *app) copyModeKey(session *terminalSessionState, mods ui.Modifiers, key ui.Key) bool {
	m := session.copying
	if pane, ok := m.rows.(*terminal.Terminal); ok && pane != session.pane {
		session.copying = nil // another shell took its place
		return false
	}
	m.read = nil // the terminal may have written since
	m.lost = false
	switch m.key(mods, key) {
	case copyPasses:
		return false
	case copyLeaves:
		a.endCopyMode(session.id)
		return true
	case copyTakes:
		text := m.text()
		a.endCopyMode(session.id)
		if text != "" && a.keyWindow != nil {
			a.keyWindow.WriteClipboard(text)
			a.notifyTerminalCopy(text)
		}
		return true
	}
	a.redrawCopyMode(session)
	return true
}

func (a *app) redrawCopyMode(session *terminalSessionState) {
	session.copying.show()
	if session.pane != nil {
		session.pane.SetCursorPainter(session.copying.paint)
	}
	redraw()
}

// copyModeBar is what copy mode says at the foot of the terminal, over it, so
// that the terminal keeps its size.
func (a *app) copyModeBar(id uint64) {
	mode := func() *copyMode {
		if _, session := a.terminalSessionByID(id); session != nil {
			return session.copying
		}
		return nil
	}
	ui.Show(liveBool(func() bool { return mode() != nil }), func() {
		terminalModeBadge().Children(func() {
			ui.DynamicOn(live(func() bool { m := mode(); return m != nil && m.asking }), func(asking bool) {
				if !asking {
					ui.Text(live(func() string {
						m := mode()
						switch {
						case m == nil:
							return ""
						case m.lost:
							return trf("Not found: %s", m.query)
						case m.selecting:
							return tr("Copy mode · y copies · Esc drops the selection")
						}
						return tr("Copy mode · v selects · y copies · / searches · q leaves")
					})).Style(smallText(1), s.SingleLine(true))
					return
				}
				done := func(find bool) {
					_, session := a.terminalSessionByID(id)
					if session == nil || session.copying == nil {
						return
					}
					m := session.copying
					if m.asking = false; find {
						m.read = nil
						m.find(m.back)
					}
					a.redrawCopyMode(session)
					a.focusPane(fmt.Sprintf("terminal-%d", id))
				}
				input := searchField(bindFunc(func() string {
					if m := mode(); m != nil {
						return m.query
					}
					return ""
				}, func(text string) {
					if m := mode(); m != nil {
						m.query = text
					}
				}))
				recordedField(input.Element).Label(tr("Search in copy mode")).Style(s.Width(240))
				input.AutoFocus().OnShortcut(0, ui.KeyEscape, handler(func() { done(false) }))
				input.OnSubmit(handler(func() { done(true) }))
			})
		})
	})
}

func terminalModeBadge() ui.Element {
	return ui.Column().Style(s.Position(s.Absolute), s.Right(10), s.Bottom(8), s.Padding(4, 8), s.Gap(2), s.Background(s.Palette.Surface),
		s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Accent), cornerRadius(6))
}
