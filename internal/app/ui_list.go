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

	// Filled in by the view that makes the list.
	visible func() (first, last int)
	scroll  func(row int, align style.Alignment)
	focus   func()
	// made counts the lists made, so a list that goes knows whether the
	// three above are still its own.
	made uint64

	// A scroll asked for before the list was made.
	pending      bool
	pendingRow   int
	pendingAlign style.Alignment
}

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
		l.pending, l.pendingRow, l.pendingAlign = true, row, align
		return
	}
	l.scroll(row, align)
}

// ScrollIntoView scrolls as little as shows the row.
func (l *listState) ScrollIntoView(row int) { l.ScrollTo(row, 0) }

// keepPlace has the list made next for this state open at the row now on top.
// A view that is about to be rebuilt, as when the panes around it change,
// would otherwise start again from the first row.
func (l *listState) keepPlace() {
	if first, _ := l.Visible(); first > 0 {
		l.scroll = nil
		l.pending, l.pendingRow, l.pendingAlign = true, first, style.Start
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
	list := ui.List(live(items), key, row)
	// Every list shows which row the pointer is over.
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
	if state.Selected != nil {
		list.Select(bindFunc(func() K {
			var none K
			if all, i := items(), *state.Selected; i >= 0 && i < len(all) {
				return key(all[i])
			}
			return none
		}, func(k K) {
			if i := indexOf(rows(), k); i >= 0 {
				*state.Selected = i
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
		list.NearEnd(state.NearEnd).EndReached(func(last int) {
			reached(last)
			redraw()
		})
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
			state.visible, state.scroll, state.focus = nil, nil, nil
		}
	}))
	if state.pending {
		state.pending = false
		list.ScrollTo(state.pendingRow, state.pendingAlign)
	}
	return list
}
