package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/ui"
)

// The entries of the Terminals page can be dragged to another place. Their order
// is in a file beside that of the workspaces, as it has repositories in it too.

// orderLimit bounds the keys that are remembered, most of them of repositories
// without terminals now.
const orderLimit = 300

func terminalOrderFile(store termhost.Store) string {
	return filepath.Join(store.Dir, "workspace-order.json")
}

func (st *terminalsState) readOrder(store termhost.Store) {
	st.order = nil
	if data, err := os.ReadFile(terminalOrderFile(store)); err == nil {
		if err := json.Unmarshal(data, &st.order); err != nil {
			st.order = nil
			log.Printf("read the order of the workspaces: %v", err)
		}
	}
}

// arranged puts the entries in the user's order, with new ones at the end.
func (st *terminalsState) arranged(entries []terminalsEntry) []terminalsEntry {
	if len(st.order) == 0 {
		return entries
	}
	place := make(map[string]int, len(st.order))
	for i, key := range st.order {
		place[key] = i
	}
	at := func(entry terminalsEntry) int {
		if i, ok := place[entry.key]; ok {
			return i
		}
		return len(st.order)
	}
	slices.SortStableFunc(entries, func(a, b terminalsEntry) int { return at(a) - at(b) })
	return entries
}

// neighbors are the entries above and below one, "" for none, among those of the
// same machine, which the list has together.
func (st *terminalsState) neighbors(key string) (above, below string) {
	for _, group := range st.machineGroups() {
		if i := slices.Index(group.rows, key); i >= 0 {
			if i > 0 {
				above = group.rows[i-1]
			}
			if i+1 < len(group.rows) {
				below = group.rows[i+1]
			}
		}
	}
	return above, below
}

func (st *terminalsState) sameMachine(a, b string) bool {
	return slices.ContainsFunc(st.machineGroups(), func(group terminalsGroup) bool {
		return slices.Contains(group.rows, a) && slices.Contains(group.rows, b)
	})
}

// moveEntry puts an entry in the place of another, which makes way.
func (st *terminalsState) moveEntry(key, target string) {
	keys := st.entryKeys()
	from, to := slices.Index(keys, key), slices.Index(keys, target)
	if from < 0 || to < 0 || from == to || !st.sameMachine(key, target) {
		return
	}
	order := slices.Insert(slices.Delete(keys, from, from+1), to, key)
	// Those that are away stay behind the one they followed.
	for i, away := range st.order {
		if !slices.Contains(order, away) {
			at := 0
			if i > 0 {
				at = slices.Index(order, st.order[i-1]) + 1
			}
			order = slices.Insert(order, at, away)
		}
	}
	st.order = order
	st.saveOrder()
	redraw()
}

func (st *terminalsState) saveOrder() {
	a := st.shell.activeApp()
	if a == nil || a.terminalStore().Dir == "" {
		return
	}
	// A page that has no repository yet has its key for this run alone.
	keep := slices.DeleteFunc(slices.Clone(st.order), func(key string) bool { return strings.HasPrefix(key, "page:") })
	data, err := json.Marshal(keep[:min(len(keep), orderLimit)])
	if err == nil {
		err = replaceKeptFile(terminalOrderFile(a.terminalStore()), data)
	}
	if err != nil {
		log.Printf("save the order of the workspaces: %v", err)
	}
}

// terminalsEntryDrag is an entry on its way to another place.
type terminalsEntryDrag struct{ key string }

// draggedToPlace lets a row or tile be dragged onto another, to take its place.
func (st *terminalsState) draggedToPlace(key string, row ui.Element) {
	over := ui.NewSignal(false)
	row.Drag(terminalsEntryDrag{key}).Style(dropFace(over)).
		OnDragOver(safeEvent2(func(dragged terminalsEntryDrag, in bool) {
			over.Set(in && dragged.key != key && st.sameMachine(dragged.key, key))
		})).
		OnDrop(safeEvent2(func(dragged terminalsEntryDrag, _ ui.Point) {
			over.Set(false)
			st.moveEntry(dragged.key, key)
		}))
}
