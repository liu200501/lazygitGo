package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The window's shortcuts follow the app's state: which keys mean something
// depends on the page, the dialog and what has the focus. Each set of them is a
// table, a function that names the bindings that hold now. One place registers
// the keys the tables name, so that a key none of them wants goes where it
// would go otherwise, and runs the first binding for it, lowest rank first.

// keyBinder adds one binding of the table being read.
type keyBinder func(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func())

const (
	shellKeysRank = iota // the window's chrome comes first
	pageKeysRank
)

type windowKeyTable struct {
	rank   int
	window *ui.Context
	read   func(bind keyBinder)
	invoke func(def shortcutDefinition, run func())
}

var (
	windowKeyTables []*windowKeyTable
	// windowKeyRevision changes as tables come and go.
	windowKeyRevision *ui.Signal[int]
)

// addWindowKeys adds a table for as long as the component calling it lasts.
// invoke runs a binding of it.
func addWindowKeys(rank int, invoke func(shortcutDefinition, func()), read func(bind keyBinder)) {
	if windowKeyRevision == nil {
		windowKeyRevision = ui.NewSignal(0).OwnedWrite()
	}
	table := &windowKeyTable{rank: rank, window: ui.Current(), read: read, invoke: invoke}
	windowKeyTables = append(windowKeyTables, table)
	slices.SortStableFunc(windowKeyTables, func(a, b *windowKeyTable) int { return cmp.Compare(a.rank, b.rank) })
	windowKeyRevision.Set(windowKeyRevision.Peek() + 1)
	ui.OnCleanup(safeEvent0(func() {
		windowKeyTables = slices.DeleteFunc(windowKeyTables, func(t *windowKeyTable) bool { return t == table })
		windowKeyRevision.Set(windowKeyRevision.Peek() + 1)
	}))
}

// boundWindowKeys are the keys the window's tables name now, in a fixed order.
func boundWindowKeys(window *ui.Context) []boundKey {
	var keys []boundKey
	for _, table := range windowKeyTables {
		if table.window != window {
			continue
		}
		table.read(func(mods ui.Modifiers, key ui.Key, _ shortcutDefinition, _ func()) {
			if b := (boundKey{mods, key}); !slices.Contains(keys, b) {
				keys = append(keys, b)
			}
		})
	}
	slices.SortFunc(keys, func(a, b boundKey) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.mods, b.mods))
	})
	return keys
}

func runWindowKey(window *ui.Context, pressed boundKey) {
	for _, table := range windowKeyTables {
		if table.window != window {
			continue
		}
		var def shortcutDefinition
		var run func()
		table.read(func(mods ui.Modifiers, key ui.Key, d shortcutDefinition, r func()) {
			if run == nil && mods == pressed.mods && key == pressed.key {
				def, run = d, r
			}
		})
		if run != nil {
			table.invoke(def, run)
			redraw()
			return
		}
	}
}

// installWindowKeys registers the keys of the window's tables. The window's
// root view calls it once.
func installWindowKeys() {
	if windowKeyRevision == nil {
		windowKeyRevision = ui.NewSignal(0).OwnedWrite()
	}
	window := ui.Current()
	names := ui.NewSignal("").OwnedWrite()
	var keys []boundKey
	read := func() string {
		keys = boundWindowKeys(window)
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(strconv.Itoa(int(k.mods)) + "," + strconv.Itoa(int(k.key)) + ";")
		}
		return b.String()
	}
	revision := windowKeyRevision
	ui.Watch(func() string {
		trackUI()
		revision.Get()
		return read()
	}, func(v, _ string) { names.Set(v) })
	// The focus and the layout change what the tables name, and not every such
	// change is a change of state.
	ui.AfterFrame(safeEvent0(func() { names.Set(ui.Untrack(read)) }))
	ui.DynamicOn(names.Get, func(string) {
		for _, k := range ui.Untrack(func() []boundKey { return keys }) {
			ui.DescribeShortcut(ui.ShortcutDescriptor{ID: "window", AlreadyRecorded: true}, k.mods, k.key)
			ui.Shortcut(k.mods, k.key, safeEvent0(func() { runWindowKey(window, k) }))
		}
	})
}
