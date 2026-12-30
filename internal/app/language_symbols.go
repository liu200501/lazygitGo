package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	languageSymbolFilterAll = iota
	languageSymbolFilterTypes
	languageSymbolFilterFunctions
	languageSymbolFilterVariables
	languageSymbolFilterConstants
)

const (
	languageSymbolSortKind = iota
	languageSymbolSortName
	languageSymbolSortPosition

	languageSymbolRowHeight float32 = 38
	languageSymbolMaxRows           = 10
)

// languageSymbolsViewState is view state only. The document owns the parsed
// LSP symbols; opening the modal resets every search and presentation choice.
type languageSymbolsViewState struct {
	query       string
	filter      int
	sort        int
	collapsed   map[int]bool
	selected    int
	reveal      bool
	searchFocus ui.Element
	list        listState
}

type languageSymbolRow struct {
	source      int
	depth       int
	matches     bool
	hasChildren bool
}

type languageSymbolNode struct {
	source   int
	children []int
}

// languageSymbolTree recovers the parent/child relation from the depth-first
// LSP flattening. Clamping malformed depths also prevents an orphan from
// creating arbitrary indentation or losing its siblings when a parent folds.
func languageSymbolTree(symbols []languageServerDocumentSymbol) ([]languageSymbolNode, []int) {
	nodes := make([]languageSymbolNode, len(symbols))
	roots := make([]int, 0, len(symbols))
	stack := make([]int, 0, len(symbols))
	for index, symbol := range symbols {
		nodes[index].source = index
		depth := max(symbol.Depth, 0)
		if len(stack) == 0 {
			depth = 0
		} else {
			depth = min(depth, len(stack))
		}
		stack = stack[:depth]
		if depth == 0 {
			roots = append(roots, index)
		} else {
			parent := stack[depth-1]
			nodes[parent].children = append(nodes[parent].children, index)
		}
		stack = append(stack, index)
	}
	return nodes, roots
}

func languageSymbolFilterMatches(symbol languageServerDocumentSymbol, filter int) bool {
	switch filter {
	case languageSymbolFilterTypes:
		switch symbol.Kind {
		case 2, 3, 4, 5, 10, 11, 23, 26:
			return true
		}
	case languageSymbolFilterFunctions:
		switch symbol.Kind {
		case 6, 9, 12:
			return true
		}
	case languageSymbolFilterVariables:
		switch symbol.Kind {
		case 7, 8, 13:
			return true
		}
	case languageSymbolFilterConstants:
		switch symbol.Kind {
		case 14, 15, 16, 17, 22:
			return true
		}
	case languageSymbolFilterAll:
		return true
	}
	return false
}

func languageSymbolMatches(symbol languageServerDocumentSymbol, query string, filter int) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	return languageSymbolFilterMatches(symbol, filter) &&
		(query == "" || strings.Contains(strings.ToLower(symbol.Name+" "+symbol.Detail), query))
}

func languageSymbolGroupRank(symbol languageServerDocumentSymbol) int {
	switch {
	case languageSymbolFilterMatches(symbol, languageSymbolFilterFunctions):
		return 0
	case languageSymbolFilterMatches(symbol, languageSymbolFilterTypes):
		return 1
	case languageSymbolFilterMatches(symbol, languageSymbolFilterVariables):
		return 2
	case languageSymbolFilterMatches(symbol, languageSymbolFilterConstants):
		return 3
	default:
		return 4
	}
}

func sortLanguageSymbolIndices(indices []int, symbols []languageServerDocumentSymbol, order int) {
	if order == languageSymbolSortPosition {
		return
	}
	sort.SliceStable(indices, func(i, j int) bool {
		left, right := symbols[indices[i]], symbols[indices[j]]
		if order == languageSymbolSortKind {
			leftKind, rightKind := languageSymbolGroupRank(left), languageSymbolGroupRank(right)
			if leftKind != rightKind {
				return leftKind < rightKind
			}
			return false
		}
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	})
}

// languageSymbolVisibleRows includes the ancestors of search/filter matches,
// not only the matching leaves. Searching still expands the outline so a match
// inside a folded declaration cannot disappear without explanation.
func languageSymbolVisibleRows(symbols []languageServerDocumentSymbol, query string, filter, order int, collapsed map[int]bool) []languageSymbolRow {
	if len(symbols) == 0 {
		return nil
	}
	nodes, roots := languageSymbolTree(symbols)
	matches := make([]bool, len(symbols))
	memo := make(map[int]bool, len(symbols))
	var subtreeMatches func(int) bool
	subtreeMatches = func(index int) bool {
		if cached, ok := memo[index]; ok {
			return cached
		}
		matched := languageSymbolMatches(symbols[index], query, filter)
		matches[index] = matched
		for _, child := range nodes[index].children {
			matched = subtreeMatches(child) || matched
		}
		memo[index] = matched
		return matched
	}
	for _, root := range roots {
		subtreeMatches(root)
	}
	rows := make([]languageSymbolRow, 0, len(symbols))
	filtered := strings.TrimSpace(query) != "" || filter != languageSymbolFilterAll
	var appendRows func([]int, int)
	appendRows = func(indices []int, depth int) {
		sortLanguageSymbolIndices(indices, symbols, order)
		for _, index := range indices {
			if !subtreeMatches(index) {
				continue
			}
			rows = append(rows, languageSymbolRow{source: index, depth: depth, matches: matches[index], hasChildren: len(nodes[index].children) > 0})
			if len(nodes[index].children) > 0 && (filtered || !collapsed[index]) {
				appendRows(nodes[index].children, depth+1)
			}
		}
	}
	appendRows(roots, 0)
	return rows
}

func languageSymbolFilterCounts(symbols []languageServerDocumentSymbol) [5]int {
	var counts [5]int
	for _, symbol := range symbols {
		for filter := languageSymbolFilterTypes; filter <= languageSymbolFilterConstants; filter++ {
			if languageSymbolFilterMatches(symbol, filter) {
				counts[filter]++
			}
		}
	}
	return counts
}

func languageSymbolActiveSource(document *codeDocument) int {
	offset, ok := codeLanguageOffset(document)
	if !ok {
		return -1
	}
	position := languageServerPositionAt(document.state.Buffer.String(), offset)
	selected, depth := -1, -1
	for index, symbol := range document.symbols {
		if symbol.Depth >= depth && languageServerPositionWithin(position, symbol.Range) {
			selected, depth = index, symbol.Depth
		}
	}
	return selected
}

func languageSymbolKindName(symbol languageServerDocumentSymbol) string {
	switch symbol.Kind {
	case 2:
		return "module"
	case 3:
		return "namespace"
	case 4:
		return "package"
	case 5:
		return "class"
	case 6, 9, 12:
		return "func"
	case 7:
		return "property"
	case 8:
		return "field"
	case 10:
		return "enum"
	case 11:
		return "interface"
	case 14:
		return "const"
	case 15:
		return "string"
	case 16:
		return "number"
	case 17:
		return "bool"
	case 18:
		return "array"
	case 20:
		return "key"
	case 22:
		return "const"
	case 23:
		return "struct"
	case 26:
		return "type"
	default:
		return "var"
	}
}

func languageSymbolBadge(symbol languageServerDocumentSymbol) string {
	detail := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(symbol.Detail), ":"))
	if len(detail) <= 22 && !strings.ContainsAny(detail, "(){};,=\n\r\t") &&
		!strings.ContainsFunc(detail, unicode.IsSpace) && detail != "" {
		return detail
	}
	return languageSymbolKindName(symbol)
}

func languageSymbolGlyph(symbol languageServerDocumentSymbol) string {
	switch symbol.Kind {
	case 5:
		return "C"
	case 6, 9, 12:
		return "ƒ"
	case 7, 8:
		return "F"
	case 10, 22:
		return "E"
	case 11:
		return "I"
	case 14, 15, 16, 17:
		return "C"
	case 23:
		return "S"
	case 26:
		return "T"
	default:
		return "V"
	}
}

func languageSymbolColor(symbol languageServerDocumentSymbol) s.Color {
	switch {
	case languageSymbolFilterMatches(symbol, languageSymbolFilterFunctions):
		return s.Hex("#b18ae8")
	case languageSymbolFilterMatches(symbol, languageSymbolFilterTypes):
		return s.Hex("#bb91e8")
	case languageSymbolFilterMatches(symbol, languageSymbolFilterConstants):
		return s.Hex("#32b995")
	default:
		return s.Hex("#8baee8")
	}
}

func (a *app) languageSymbolDialogView() {
	document := a.code.languageDocument
	state := &a.code.languageSymbols
	dismiss := handler(a.closeCodeLanguageDialog)
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, dismiss)
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Outline")).Style(s.Width(576), s.MaxWidth(s.Percent(92)),
			s.MaxHeight(s.Percent(88)), s.Padding(18), s.Gap(12), s.Background(s.Palette.Background), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 5)) }))
		panel.OnPressOutside(safeEvent0(dismiss))
		panel.Children(func() { a.languageSymbolPanel(document, state) })
	})
}

func (a *app) languageSymbolPanel(document *codeDocument, state *languageSymbolsViewState) {
	muted := s.TextColor(s.Palette.TextMuted)
	symbols := func() []languageServerDocumentSymbol {
		if document == nil {
			return nil
		}
		return document.symbols
	}
	visible := func() []languageSymbolRow {
		return languageSymbolVisibleRows(symbols(), state.query, state.filter, state.sort, state.collapsed)
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Width(32), s.Height(32), cornerRadius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface)).Children(func() {
			ui.Icon(fileBracesIcon).Style(s.FontSize(17), muted)
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(tr("Outline")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			if document != nil {
				ui.Text(trf("Symbols in %s", document.path)).Style(muted, smallText(1), s.SingleLine(true), s.Ellipsis("…")).Tooltip(document.path)
			}
		})
		iconButton("Close outline", "Escape", closeIcon, nil, a.closeCodeLanguageDialog)
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		input := searchField(bind(&state.query))
		input.Placeholder(tr("Search document symbols"))
		input.OnTextKey(safeEventBool(func(key ui.TextKey) bool {
			if document == nil || (key.Key != ui.KeyDown && (key.Key != ui.KeyEnter || key.Mods != 0)) {
				return false
			}
			rows := visible()
			if len(rows) == 0 {
				return false
			}
			selected := state.selected
			if selected < 0 || selected >= len(rows) || key.Key == ui.KeyDown {
				selected = 0
			}
			if key.Key == ui.KeyEnter {
				a.openLanguageSymbol(document, document.symbols[rows[selected].source])
			} else {
				state.selected = selected
				state.list.Choose(selected)
				state.list.Focus()
			}
			redraw()
			return true
		}))
		state.searchFocus = recordedField(input.Element).Label(tr("Search document symbols")).AutoFocus().Style(s.Grow(1), s.MinWidth(0))
	})
	a.languageSymbolsFilterButtons()
	a.languageSymbolsToolbar()
	type shape struct {
		empty, loading, narrowed bool
		failed                   string
		rows                     int
	}
	ui.DynamicOn(live(func() shape {
		rows := len(visible())
		out := shape{empty: rows == 0, rows: min(rows, languageSymbolMaxRows)}
		if out.empty {
			out.failed = a.code.languageError
			out.loading = document != nil && document.symbolsLoading
			out.narrowed = strings.TrimSpace(state.query) != "" || state.filter != languageSymbolFilterAll
		}
		return out
	}), func(current shape) {
		if current.empty {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
				switch {
				case current.failed != "":
					ui.Icon(conflictIcon).Style(s.FontSize(20), s.TextColor(s.Palette.Danger))
					ui.Text(current.failed).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
				case current.loading:
					ui.Spinner().Label(tr("Loading document symbols"))
					ui.Text(tr("Loading document symbols…")).Style(muted)
				default:
					title, detail := tr("No document symbols found"), tr("This document has no navigable symbols")
					if current.narrowed {
						title, detail = tr("No matching symbols"), tr("Try another search or symbol type")
					}
					ui.Icon(searchIcon).Style(s.FontSize(20), muted)
					ui.Text(title).Style(s.FontWeight(s.Bold))
					ui.Text(detail).Style(muted, s.TextAlign(s.Center))
				}
			})
			return
		}
		a.languageSymbolList(document, state, visible, current.rows)
	})
	ui.Box().Style(s.Height(1), s.Background(s.Palette.Border))
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		ui.Icon(fileBracesIcon).Style(s.FontSize(12), muted)
		ui.Text(live(func() string { return trf("%d symbols", len(symbols())) })).Style(muted, smallText(1), s.Grow(1))
		ui.Text(tr("Enter to open")).Style(muted, smallText(1))
	})
}

func (a *app) languageSymbolList(document *codeDocument, state *languageSymbolsViewState, visible func() []languageSymbolRow, count int) {
	symbols := document.symbols
	active := languageSymbolActiveSource(document)
	reveal := func() {
		if !state.reveal {
			return
		}
		state.selected = 0
		for index, row := range visible() {
			if row.source == active {
				state.selected = index
				break
			}
		}
		state.list.ScrollIntoView(state.selected)
		state.reveal = false
	}
	reveal()
	ui.Watch(uiRevision().Get, func(_, _ int) { reveal() })
	row := func(index int) (languageSymbolRow, bool) {
		rows := ui.Untrack(visible)
		if index < 0 || index >= len(rows) {
			return languageSymbolRow{}, false
		}
		return rows[index], true
	}
	state.list.Selected = &state.selected
	state.list.Label = func(index int) string {
		if shown, ok := row(index); ok {
			return languageSymbolAccessibleLabel(document, symbols[shown.source])
		}
		return ""
	}
	state.list.RowHighlighted = func(index int) bool {
		shown, ok := row(index)
		return ok && shown.source == active
	}
	type entry struct {
		row               languageSymbolRow
		collapsed, narrow bool
	}
	list := appList(&state.list, func() []entry {
		rows := visible()
		out := make([]entry, len(rows))
		narrow := strings.TrimSpace(state.query) != "" || state.filter != languageSymbolFilterAll
		for index, shown := range rows {
			out[index] = entry{shown, state.collapsed[shown.source] && !narrow, narrow}
		}
		return out
	}, func(e entry) entry { return e }, func(e entry, r ui.ListRow) {
		a.languageSymbolRow(r, document, symbols, e.row, e.collapsed, e.narrow)
	})
	list.OnActivate(safeEvent(func(e entry) {
		handler(func() { a.openLanguageSymbol(document, symbols[e.row.source]) })()
	}))
	height := float32(count) * languageSymbolRowHeight
	if available := ui.Untrack(ui.Current().Size().Get).Height; available > 0 {
		height = min(height, max(languageSymbolRowHeight*2, available-310))
	}
	list.Element.Style(s.Width(s.Fill), s.Height(height)).Label(tr("Document symbols"))
}

func (a *app) languageSymbolsFilterButtons() {
	state := &a.code.languageSymbols
	count := func(filter int) int {
		if document := a.code.languageDocument; document != nil {
			return languageSymbolFilterCounts(document.symbols)[filter]
		}
		return 0
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		for filter, label := range []string{"", "Types", "Functions", "Variables", "Constants"} {
			if filter == languageSymbolFilterAll {
				continue
			}
			active := live(func() bool { return state.filter == filter })
			button := navButtonBase().Style(s.Height(30), s.Gap(5), s.Align(s.Center), s.Padding(3, 9), cornerRadius(5), s.BorderWidth(1)).
				Label(live(func() string { return trf("%s symbols (%d)", tr(label), count(filter)) })).Checked(active)
			button.Style(s.Dynamic(func() s.Attr {
				if active() {
					return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.09)))
				}
				return s.Of(s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
			}))
			button.Children(func() {
				ui.Text(tr(label)).Style(smallText(1), s.Dynamic(func() s.Attr {
					if active() {
						return s.TextColor(s.Palette.Accent)
					}
					return s.TextColor(s.Palette.Text)
				}))
				ui.Text(live(func() string { return fmt.Sprint(count(filter)) })).Style(smallText(2),
					s.TextColor(s.Palette.TextMuted), s.Padding(1, 4), cornerRadius(3), s.Background(s.Palette.TextMuted.Alpha(0.10)))
			})
			button.OnClick(handler(func() {
				if state.filter == filter {
					state.filter = languageSymbolFilterAll
				} else {
					state.filter = filter
				}
				state.onFilterChanged()
			}))
		}
	})
}

func (a *app) languageSymbolsToolbar() {
	state := &a.code.languageSymbols
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		orders := []string{tr("By kind"), tr("By name"), tr("By position")}
		chosen := bindFunc(func() string { return orders[min(max(state.sort, 0), len(orders)-1)] }, func(name string) {
			state.sort = max(0, slices.Index(orders, name))
		})
		recordedInput(selectField(chosen, orders)).Label(tr("Sort document symbols")).Tooltip(tr("Sort document symbols"))
		ui.Spacer()
		flatIconButton("Expand all symbols", "Expand all symbols", expandIcon, 13, 4, nil, func() { state.collapsed = nil })
		flatIconButton("Collapse all symbols", "Collapse all symbols", shrinkIcon, 13, 4, nil, func() {
			var symbols []languageServerDocumentSymbol
			if document := a.code.languageDocument; document != nil {
				symbols = document.symbols
			}
			state.collapseAll(symbols)
		})
	})
}

func languageSymbolAccessibleLabel(document *codeDocument, symbol languageServerDocumentSymbol) string {
	path := ""
	if document != nil {
		path = document.path
	}
	return trf("Go to %s, %s:%d", symbol.Name, path, symbol.SelectionRange.Start.Line+1)
}

func (a *app) languageSymbolRow(row ui.ListRow, document *codeDocument, symbols []languageServerDocumentSymbol, visible languageSymbolRow, collapsed, narrowed bool) {
	symbol := symbols[visible.source]
	ink := func(plain s.Color) s.Attr {
		return s.Dynamic(func() s.Attr {
			if row.Selected() {
				return s.TextColor(s.Palette.AccentText)
			}
			return s.TextColor(plain)
		})
	}
	theme := ui.Untrack(ui.Current().Theme)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(1), s.Padding(0, 5, 0, float32(5+visible.depth*15))).Children(func() {
		if visible.hasChildren {
			icon, action := chevronDownIcon, "Collapse %s"
			if collapsed {
				icon, action = chevronRightIcon, "Expand %s"
			}
			button := navButtonBase().Style(s.Width(18), s.Height(languageSymbolRowHeight-2)).
				Label(trf(action, symbol.Name)).Tooltip(trf(action, symbol.Name))
			button.Children(func() { ui.Icon(icon).Style(s.FontSize(12), ink(theme.TextMuted)) })
			button.OnClick(handler(func() {
				if a.code.languageSymbols.collapsed == nil {
					a.code.languageSymbols.collapsed = make(map[int]bool)
				}
				a.code.languageSymbols.collapsed[visible.source] = !a.code.languageSymbols.collapsed[visible.source]
			}))
		} else {
			ui.Box().Style(s.Width(18), s.Height(languageSymbolRowHeight-2))
		}
		button := navButtonBase().Style(s.Grow(1), s.MinWidth(0), s.Height(languageSymbolRowHeight-2), s.Gap(7), s.Align(s.Center), s.Padding(0, 5)).
			Label(languageSymbolAccessibleLabel(document, symbol)).Tooltip(fmt.Sprintf("%s:%d", document.path, symbol.SelectionRange.Start.Line+1))
		button.Children(func() {
			ui.Text(languageSymbolGlyph(symbol)).Style(s.Width(16), s.TextAlign(s.Center), smallText(1), s.FontWeight(s.Bold), s.TextColor(languageSymbolColor(symbol)))
			name := theme.Text
			if narrowed && !visible.matches {
				name = theme.TextMuted
			}
			ui.Text(symbol.Name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), ink(name)).Tooltip(symbol.Name)
			color := languageSymbolColor(symbol)
			ui.Text(languageSymbolBadge(symbol)).Style(s.MaxWidth(82), s.Padding(1, 4), cornerRadius(3), smallText(2),
				s.SingleLine(true), s.Ellipsis("…"), ink(color), s.Background(color.Alpha(0.11)))
			ui.Textf("%d", symbol.SelectionRange.Start.Line+1).Style(s.Width(32), s.TextAlign(s.End), smallText(1), ink(theme.TextMuted))
		})
		button.OnClick(handler(func() { a.openLanguageSymbol(document, symbol) }))
	})
}

func (s *languageSymbolsViewState) onFilterChanged() {
	s.selected = -1
	s.reveal = true
}

func (s *languageSymbolsViewState) collapseAll(symbols []languageServerDocumentSymbol) {
	nodes, roots := languageSymbolTree(symbols)
	s.collapsed = make(map[int]bool)
	var collapse func([]int)
	collapse = func(indices []int) {
		for _, index := range indices {
			if len(nodes[index].children) > 0 {
				s.collapsed[index] = true
				collapse(nodes[index].children)
			}
		}
	}
	collapse(roots)
	s.selected = -1
}

func (a *app) openLanguageSymbol(document *codeDocument, symbol languageServerDocumentSymbol) {
	if document == nil {
		return
	}
	a.recordEditorJump(a.currentCodeNavigationLocation())
	position := symbol.SelectionRange.Start
	a.closeCodeLanguageDialog()
	a.openCodeLanguageServerLocation(document.path, position)
}
