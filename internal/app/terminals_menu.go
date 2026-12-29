package app

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"
)

// The menu of a row in the Terminals page's list: names, worktrees, colors, and
// the way to be rid of it. A repository's own are those of its tab.

// repositoryRoot is the repository the entry is in, "" for none.
func (e terminalsEntry) repositoryRoot() string {
	if !e.free {
		if e.tab != nil && e.tab.app.editorOnlyWorkspace() {
			return ""
		}
		return e.path
	}
	if e.dir == "" {
		return ""
	}
	root := folderOfFile(filepath.Join(e.dir, "any"))
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return ""
	}
	return root
}

func (a *app) terminalsRowMenu(st *terminalsState, key string, m *ui.Menu) {
	entry := st.entry(key)
	made := entry.free && key != freeTerminalsRoot
	if !entry.free && entry.path != "" {
		label := "Open repository"
		if entry.open {
			label = "Go to repository"
		}
		m.Item(tr(label)).OnClick(handler(func() { a.openTerminalsRepository(st, key) }))
		m.Separator()
	}
	switch {
	case entry.free:
		m.Item(tr("Rename")).OnClick(handler(func() { st.renameSpace(key) }))
	case entry.path != "":
		m.Item(tr("Rename")).OnClick(handler(func() { a.openTabRename(entry.path) }))
	}
	if root := entry.repositoryRoot(); root != "" {
		m.Item(tr("New worktree")).OnClick(handler(func() { st.shell.request(func() { st.shell.newWorktreeIn(root) }) }))
		m.Item(tr("Open worktree")).OnClick(handler(func() { a.openHomeWorktrees(root) }))
	}
	if entry.free || entry.path != "" {
		m.Item(tr("Change color")).OnClick(handler(func() { st.coloring = key }))
	}
	if above, below := st.neighbors(key); above != "" || below != "" {
		m.Item(tr("Move up")).Disabled(above == "").OnClick(handler(func() { st.moveEntry(key, above) }))
		m.Item(tr("Move down")).Disabled(below == "").OnClick(handler(func() { st.moveEntry(key, below) }))
	}
	switch {
	case made:
		m.Separator()
		m.Item(tr("Close workspace")).Danger().OnClick(handler(func() { st.shell.requestCloseSpace(key) }))
	case entry.open:
		m.Separator()
		m.Item(tr("Close tab")).OnClick(handler(func() { st.shell.request(func() { st.shell.closeTab(entry.tab) }) }))
	}
	if !made && entry.count > 0 {
		if !entry.open {
			m.Separator()
		}
		m.Item(tr("Close all terminals")).Danger().OnClick(handler(func() {
			// The question is on the panel of the terminals it is about.
			st.selected = key
			st.card.showTerminals()
			st.shell.syncTerminals()
			if st.target != nil && st.target.terminalsKey() == key {
				st.target.app.requestCloseAllTerminals()
			}
		}))
	}
}

// newWorktreeIn shows the form for a new worktree in the repository's own tab,
// opening the tab first when there is none.
func (s *shell) newWorktreeIn(path string) {
	t := s.tabForPath(path, nil)
	if t == nil {
		s.openTab(path)
		if t = s.tabForPath(path, nil); t == nil {
			return
		}
	} else {
		s.activateTab(t)
	}
	if t.app.state != stateReady {
		t.app.newWorktreeOnce = true
	} else if t.app.canMutateGitWorkspace() {
		t.app.beginNewWorktree()
	}
}

// colorOf is the color of an entry as "#rrggbb", "" for none.
func (a *app) colorOf(st *terminalsState, key string) string {
	if space := st.space(key); space != nil {
		return space.Color
	}
	hex, _ := a.recentTabColorHex(key)
	return hex
}

func (a *app) setColorOf(st *terminalsState, key, hex string) {
	if space := st.space(key); space != nil {
		space.Color = hex
		st.saveSpaces()
	} else {
		a.changeTabColor(key, hex)
	}
}

// terminalsRowColors hangs the palette from the row, which the menu opens.
func (a *app) terminalsRowColors(st *terminalsState, key string, row ui.Element) {
	open := bindFunc(func() bool { return st.coloring == key }, func(on bool) {
		if !on && st.coloring == key {
			st.coloring = ""
		}
	})
	ui.Popover(row, open, func(panel ui.Element) {
		panel.Children(func() {
			colorPalette("Change color", "Use automatic color", a.colorOf(st, key), func(hex string) { a.setColorOf(st, key, hex) },
				func() { a.setColorOf(st, key, "") }, func() { st.coloring = "" })
		})
	}, ui.Placement{Align: s.Start})
}

// shownColorOf is the chosen color, or else the one that follows from the name,
// or the next that no other entry has.
func (a *app) shownColorOf(st *terminalsState, key string) s.Color {
	used := map[s.Color]bool{}
	var automatic []string
	// Not in the user's order, or a move would change colors.
	for _, entry := range st.foundEntries() {
		color, chosen := parseCustomAccent(a.colorOf(st, entry.key))
		if chosen && entry.key == key {
			return color
		}
		if chosen {
			used[color] = true
		} else {
			automatic = append(automatic, entry.key)
		}
	}
	for _, other := range automatic {
		color := overviewRepoColor(other)
		if used[color] {
			for _, name := range accentNames {
				if !used[accentChoices[name]] {
					color = accentChoices[name]
					break
				}
			}
		}
		used[color] = true
		if other == key {
			return color
		}
	}
	return overviewRepoColor(key)
}

// freshColor is the accent the fewest workspaces have.
func (st *terminalsState) freshColor() string {
	used := map[string]int{}
	for _, space := range st.allSpaces() {
		used[space.Color]++
	}
	best := ""
	for _, name := range [...]string{"Teal", "Amber", "Blue", "Rose", "Green", "Violet", "Orange", "Cyan", "Pink", "Lime", "Indigo", "Red"} {
		if hex := formatCustomAccent(accentChoices[name]); best == "" || used[hex] < used[best] {
			best = hex
		}
	}
	return best
}
