package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// listState is the app's side of one virtualized list: the chosen row and the
// row identities the logic works with, and the way to reach the list element
// once a view has made it. It stands in for the ListState of before 1.0.
type listState struct {
	// Selected is the app's chosen row, -1 for none.
	Selected *int
	// Key returns the identity of the item a row shows: comparable and unique.
	Key func(row int) any
	// KeepOffset keeps the list where it is scrolled as its rows move.
	KeepOffset bool
	// KeepPlace makes a list made again (its pane was laid out anew) open where
	// the last one was scrolled, not at its top.
	KeepPlace bool
	// RowHighlighted overrides which rows show as chosen.
	RowHighlighted func(row int) bool
	// Label is a row's text, for type-ahead and assistive technology.
	Label func(row int) string
	// Chosen runs after the user chooses another row, by click or key.
	Chosen func(row int)

	// EndReached loads more rows as the user nears the end, NearEnd rows
	// before the last.
	EndReached func(last int)
	NearEnd    int
	// LoadMore loads more rows once the list is scrolled down and less than
	// another view of them is left below the ones showing. With no scrolling, it
	// does so only where those loaded do not fill a tall window. It runs only
	// while MayLoad says more can be loaded, which it must not say of a load
	// under way.
	LoadMore func()
	MayLoad  func() bool

	// Filled in by the view that makes the list.
	visible func() (first, last int)
	scroll  func(row int, align style.Alignment)
	focus   func()
	// made counts the lists made, so a list that goes knows whether the
	// three above are still its own.
	made uint64
	// place is the first row the last list showed, for KeepPlace.
	place int
	// topKey is the item at the top of the last list that was scrolled down.
	// A list made again (its pane was laid out anew, or its rows went for a
	// moment) opens there if it still has the item.
	topKey any

	// moves counts the times the user scrolled. What was read in the
	// background may scroll the list only while it is what it was as the read
	// began: see settle.
	moves uint64
	// opened is what moves was as the repository was opened.
	opened uint64
	frame  listFrame
	// asked says the app has scrolled the list since its last frame.
	asked bool

	// A scroll asked for before the list was made. It is dropped if the user
	// scrolls first.
	pending      bool
	pendingRow   int
	pendingAlign style.Alignment
	pendingMoves uint64
}

// queue has the list made next open at the row, or the one there scroll to it
// if it is not made again.
func (l *listState) queue(row int, align style.Alignment) {
	l.pending, l.pendingRow, l.pendingAlign, l.pendingMoves = true, row, align, l.moves
}

// settle scrolls to the row for a read that began when moves was since. A list
// the user has scrolled since stays where they put it.
func (l *listState) settle(since uint64, row int, align style.Alignment) {
	if l.moves == since {
		l.ScrollTo(row, align)
	}
}

// loadAtEnd loads more rows as the user nears the end. Where another read is
// under way then, which load would give way to, it loads them after that one.
func (l *listState) loadAtEnd(loading func() bool, load func()) {
	waiting := false
	l.EndReached = func(int) {
		if waiting = loading(); !waiting {
			load()
		}
	}
	l.MayLoad = func() bool { return waiting && !loading() }
	l.LoadMore = func() {
		waiting = false
		load()
	}
}

// forgetPlace has the list made next start at its top.
func (l *listState) forgetPlace() { l.topKey, l.place, l.opened = nil, 0, l.moves }

// touched reports whether the user has scrolled the list since the repository
// was opened.
func (l *listState) touched() bool { return l.moves != l.opened }

// Choose chooses a row, as a click on it does. The list follows after changed.
func (l *listState) Choose(row int) {
	if l.Selected != nil {
		*l.Selected = row
	}
}

// chooseRow is Choose for a key of the app's own, which the user makes.
func (l *listState) chooseRow(row int) {
	l.Choose(row)
	if l.Chosen != nil {
		l.Chosen(row)
	}
}

// ScrollTo scrolls the row to where align says.
func (l *listState) ScrollTo(row int, align style.Alignment) {
	if l.scroll == nil {
		l.queue(row, align)
		return
	}
	// The list may be made again before it is laid out there.
	l.queue(row, align)
	l.asked = true
	l.scroll(row, align)
}

// ScrollIntoView scrolls as little as shows the row.
func (l *listState) ScrollIntoView(row int) { l.ScrollTo(row, 0) }

// keepPlace has the list made next for this state open at the row now on top.
// A view that is about to be rebuilt, as when the panes around it change,
// would otherwise start again from the first row.
func (l *listState) keepPlace() {
	if first, _ := l.Visible(); first > 0 {
		l.queue(first, style.Start)
	}
}

// listFrame is how a list was scrolled as it was last laid out.
type listFrame struct {
	made                  uint64
	offset, view, content float32
	first, rows           int
}

// followScroll notes, after each frame, whether the user scrolled the list and
// what it shows at its top.
func (l *listState) followScroll(made uint64, extent func() (offset, view, content float32), at func(first int) any, rows int) {
	if l.made != made || l.visible == nil {
		return
	}
	now := listFrame{made: made, rows: rows}
	now.offset, now.view, now.content = extent()
	if now.view <= 0 || rows == 0 {
		return
	}
	now.first, _ = l.visible()
	was := l.frame
	l.frame = now
	l.topKey = at(now.first)
	// Rows coming or going, another size and a scroll of the app's move it too.
	switch asked := l.asked; {
	case asked:
		l.asked = false
		l.pending = false
	case was.made == made && was.rows == rows && was.view == now.view &&
		(was.first != now.first || was.content == now.content && was.offset != now.offset):
		l.moves++
	}
	if l.pending {
		// The list was not made again after all.
		l.pending = false
		if l.pendingMoves == l.moves {
			l.asked = true
			l.scroll(l.pendingRow, l.pendingAlign)
			redraw()
		}
	}
}

// Visible are the rows the list showed last, 0, 0 before it is made.
func (l *listState) Visible() (first, last int) {
	if l.visible == nil {
		return 0, 0
	}
	return l.visible()
}

// Focus gives the list the keyboard.
func (l *listState) Focus() {
	if l.focus != nil {
		l.focus()
	}
}

// appList makes a virtualized list over rows the app owns. items and what the
// rows are chosen by are read again after every change; *state.Selected is the
// chosen row's index, which the user's clicks and arrow keys write. A row is
// made once for the item it shows: what changes of it without the item changing
// must be bound (live) inside row. Call it again for each list made: the state
// reaches the last one.
func appList[T any, K comparable](state *listState, items func() []T, key func(T) K,
	row func(item T, r ui.ListRow),
) *ui.ListElement[T, K] {
	// shown are the items the list has, which those of the state may be ahead of.
	var shown []T
	list := ui.List(live(func() []T {
		shown = items()
		return shown
	}), key, func(item T, r ui.ListRow) {
		// The rows' corners follow the theme: sharp where it has no radius.
		r.Element().Style(cornerRadius(6), restyled(func(t *ui.Theme) style.Attr {
			// A Grok theme marks the chosen row in gray; the others keep the
			// list's own accent.
			if !spaceTheme(t) || !r.Selected() {
				return style.Of()
			}
			fill := spaceSelection(t)
			return style.Of(style.Background(fill), style.TextColor(t.AccentText), style.Hover(style.Background(fill)))
		}))
		row(item, r)
	})
	// Every list shows which row the pointer is over.
	// The rows' corners follow the theme: sharp where it has no radius.
	list.RowStyle(style.Hover(style.Background(style.Palette.SurfaceHover)))
	rows := func() []T { return ui.Untrack(items) }
	indexOf := func(all []T, k K) int {
		for i := range all {
			if key(all[i]) == k {
				return i
			}
		}
		return -1
	}
	if state.Key == nil {
		state.Key = func(i int) any {
			if all := rows(); i >= 0 && i < len(all) {
				return key(all[i])
			}
			return nil
		}
	}
	if chosen := state.Selected; chosen != nil {
		// Held here, as the state may be cleared while the list is still on
		// screen.
		list.Select(bindFunc(func() K {
			var none K
			if all, i := items(), *chosen; i >= 0 && i < len(all) {
				return key(all[i])
			}
			return none
		}, func(k K) {
			if i := indexOf(rows(), k); i >= 0 {
				*chosen = i
				if state.Chosen != nil {
					state.Chosen(i)
				}
			}
		}))
	}
	if state.KeepOffset {
		list.KeepOffset(true)
	}
	if highlighted := state.RowHighlighted; highlighted != nil {
		list.RowHighlighted(func(item T) bool {
			trackUI()
			return highlighted(indexOf(rows(), key(item)))
		})
	}
	if label := state.Label; label != nil {
		list.RowLabel(func(item T) string {
			if i := indexOf(rows(), key(item)); i >= 0 {
				return label(i)
			}
			return ""
		})
	}
	if reached := state.EndReached; reached != nil {
		list.NearEnd(state.NearEnd).EndReached(safeEvent(func(last int) {
			reached(last)
			redraw()
		}))
	}
	if load := state.LoadMore; load != nil {
		// Whatever changes what is left makes a frame: rows coming, scrolling,
		// the window's size.
		ui.AfterFrame(safeEvent0(func() {
			if !state.MayLoad() || len(rows()) == 0 {
				return
			}
			offset, view, content := list.ScrollExtent()
			left := content - offset - view
			if view > 0 && (left <= 0 || offset > 0 && left < view) {
				load()
				redraw()
			}
		}))
	}
	state.visible = list.Visible
	state.scroll = func(i int, align style.Alignment) { list.ScrollTo(i, align) }
	state.focus = func() { list.Focus() }
	state.made++
	made := state.made
	// The state outlives the list. Held on to, these would keep the list that
	// is gone, and with it every row it showed.
	ui.OnCleanup(safeEvent0(func() {
		if state.made == made {
			if state.KeepPlace {
				first, _ := list.Visible()
				state.place = first
			}
			state.visible, state.scroll, state.focus = nil, nil, nil
		}
	}))
	top := -1
	if state.KeepOffset {
		if k, ok := state.topKey.(K); ok {
			top = indexOf(rows(), k)
		}
	}
	switch {
	case state.pending && state.pendingMoves == state.moves:
		state.place = 0
		list.ScrollTo(state.pendingRow, state.pendingAlign)
	case top > 0:
		list.ScrollTo(top, style.Start)
	case state.KeepPlace && state.place > 0:
		list.ScrollTo(state.place, style.Start)
	}
	state.pending, state.asked = false, true
	ui.AfterFrame(safeEvent0(func() {
		state.followScroll(made, list.ScrollExtent, func(first int) any {
			if first <= 0 || first >= len(shown) {
				return nil
			}
			return key(shown[first])
		}, len(shown))
	}))
	return list
}
