package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalsStripWidth is the Terminals page's list folded to its colors.
const terminalsStripWidth float32 = 56

// terminalsStrip is the page's list folded: a color for each workspace and
// repository, with the mark of its agents.
func (a *app) terminalsStrip(st *terminalsState) {
	ui.Column().Style(s.Width(terminalsStripWidth), s.NoShrink(true), s.MinHeight(0)).Role(ui.RoleGroup).
		Label(tr("Terminals by repository")).Children(func() {
		islandCard(ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Padding(10, 0), s.Gap(6))).Children(func() {
			flatIconButton("Expand the list", "Expand the list", paneCollapsedIcon, 15, 4, nil, func() { st.railCollapsed = false })
			flatIconButton("New workspace", "New workspace in the folder on show", plusIcon, 14, 4, nil, st.shell.newTerminalSpace)
			ui.ScrollView().Label(tr("Workspaces")).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.For(live(st.entryKeys), func(key string) string { return key }, func(key string) { a.terminalsTile(st, key) })
				})
			})
		})
	})
}

func (a *app) terminalsTile(st *terminalsState, key string) {
	tile := navButtonBase().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), cornerRadius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
			trackUI()
			if st.shownKey() == key {
				return s.Background(s.Palette.SurfaceHover)
			}
			return s.Attr{}
		}))
	a.terminalsRowActions(st, key, tile)
	tile.Tooltip(live(func() string {
		entry := st.entry(key)
		if folder := entry.folder(); folder != "" {
			return entry.name + " · " + folder
		}
		return entry.name
	}))
	tile.Children(func() {
		a.terminalsColorTile(st, key, 24)
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Right(2), s.Bottom(2)).Children(func() {
			agentDot(func() agentMark {
				return st.markOf(func(entry agentEntry) bool { return entry.terminals == key })
			})
		})
	})
}
