package app

import (
	"fmt"
	"slices"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Command Palette of the terminals: what can be done with the one in front,
// by group and with its keys, and then every terminal and agent to go to. It is
// the palette in a mode of its own, which no character typed leads out of.

// terminalPaletteMode is the mode, as catalog specs carry it.
const terminalPaletteMode byte = 'T'

// terminalCommandPrefix starts the IDs of its commands, which mean the terminal
// in front and so are not remembered as recent ones.
const terminalCommandPrefix = "terminal/do/"

// openTerminalPalette opens the palette on the terminals' commands, or turns
// the open one to them.
func (s *shell) openTerminalPalette() {
	s.readTerminals()
	if s.palette.open {
		s.palette.terminal = true
		s.palette.query = ""
		s.paletteQueryEdited()
		s.invalidate()
		return
	}
	if a := s.paletteTerminals(); a != nil && a.modalOpen() {
		return
	}
	s.palette.terminal = true
	s.openCommandPaletteWithQuery("")
	s.palette.terminal = s.palette.open
}

// paletteTerminals is the app whose terminals the page in front shows.
func (s *shell) paletteTerminals() *app {
	a := s.activeApp()
	if a == nil {
		return nil
	}
	if a.terminals != nil {
		return a.terminalsTarget()
	}
	return a
}

func (s *shell) terminalPaletteSpecs() []commandSpec {
	page, a := s.activeApp(), s.paletteTerminals()
	if page == nil {
		return nil
	}
	list := &s.terminals
	var specs []commandSpec
	section := ""
	add := func(id, label, key string, glyph *ui.SVG, run func()) {
		chord := ""
		if key != "" && len(page.keysOf(key)) > 0 {
			chord = page.keyText(key, "")
		}
		score := 1000 - len(specs)
		specs = append(specs, commandSpec{
			ID: commandID(terminalCommandPrefix + id), Label: label, Section: section, Keywords: []string{"terminal", section}, Chord: chord,
			Group: commandGroupApplication, Prefix: terminalPaletteMode, Glyph: glyph,
			Resolve: func(commandContext) commandState {
				return commandState{Visible: true, Enabled: true, ContextScore: score}
			},
			Run: func(ctx commandContext) {
				// The keyboard goes back first, for the command to take it on.
				ctx.Shell.closeCommandPalette(true)
				run()
				if a != nil && (a.modalOpen() || page.modalOpen()) {
					a.keyboardFocus = ""
				}
			},
		})
	}
	if a != nil && (page.terminals != nil || a.state == stateReady) {
		active := a.activeTerminal()
		shown := active != nil && a.terminalVisible()
		section = "Tabs"
		add("new", "New terminal tab", "global/terminal-new", plusIcon, func() {
			if shown {
				a.newTerminalTab()
			} else {
				a.openTerminal()
			}
		})
		if shown {
			id, group := active.id, active.groupID
			add("rename-tab", "Rename tab", "global/terminal-rename-tab", editIcon, func() { a.openTerminalGroupRename(group) })
			add("close-tab", "Close terminal tab", "global/terminal-close-tab", closeIcon, func() { a.requestCloseTerminalGroup(group) })
			if len(a.terminalGroups()) > 1 {
				add("next", "Go to the next terminal tab", "global/terminal-next", chevronRightIcon, func() { a.cycleTerminalTab(1) })
				add("previous", "Go to the previous terminal tab", "global/terminal-previous", chevronLeftIcon, func() { a.cycleTerminalTab(-1) })
			}
			section = "Panes"
			add("split-right", "Split terminal right", "global/terminal-split-right", splitIcon, func() { a.splitTerminalPane(id, false) })
			add("split-below", "Split terminal below", "global/terminal-split-below", splitBelowIcon, func() { a.splitTerminalPane(id, true) })
			if a.terminalIsSplit() {
				label, icon := "Maximize terminal", expandIcon
				if a.zoomedTerminal() == id {
					label, icon = "Restore terminal size", shrinkIcon
				}
				add("zoom", label, "global/terminal-zoom", icon, func() { a.toggleTerminalZoom(id) })
				ways := []struct {
					name, move, swap string
					to               splitDirection
				}{
					{"left", "Move to the terminal split on the left", "Swap with the split on the left", splitLeft},
					{"right", "Move to the terminal split on the right", "Swap with the split on the right", splitRight},
					{"up", "Move to the terminal split above", "Swap with the split above", splitUp},
					{"down", "Move to the terminal split below", "Swap with the split below", splitDown},
				}
				for _, way := range ways {
					if a.term.layout.beside(id, way.to) != 0 {
						add("focus-"+way.name, way.move, "global/terminal-focus-"+way.name, terminalIcon, func() { a.focusSplit(way.to) })
					}
				}
				for _, way := range ways {
					if other := a.term.layout.beside(id, way.to); other != 0 {
						add("swap-"+way.name, way.swap, "global/terminal-swap-"+way.name, terminalIcon, func() { a.swapSplitWith(other) })
					}
				}
				add("move", "Move to a new tab", "", terminalIcon, func() { a.moveTerminalToNewTab(id) })
			}
			add("rename", "Rename terminal", "", editIcon, func() { a.openTerminalRename(id) })
			add("close", "Close terminal", "global/terminal-close", closeIcon, a.closeTerminalByKey)
			section = "Terminal"
			if pane := active.pane; pane != nil && active.ended == "" {
				if text := pane.Selection().Text; text != "" {
					add("copy", "Copy", "", copyIcon, func() {
						page.keyWindow.WriteClipboard(text)
						a.notifyTerminalCopy(text)
					})
				}
				add("paste", "Paste", "", terminalIcon, func() { a.pasteClipboard(id, page.keyWindow) })
			}
			add("search", "Search the active terminal", "", searchIcon, func() { a.openTerminalSearchByID(id) })
			specs[len(specs)-1].Chord = terminalSearchChord()
		}
	}
	section = "Workspaces"
	if page.terminals != nil {
		add("workspace", "New workspace", "global/terminal-workspace-new", plusIcon, s.newTerminalSpace)
		keys, key := list.entryKeys(), list.shownKey()
		if entry := list.entry(key); entry.free {
			add("rename-workspace", "Rename workspace", "global/terminal-workspace-rename", editIcon, func() { list.renameSpace(key) })
			if key != freeTerminalsRoot {
				add("close-workspace", "Close workspace", "", closeIcon, func() { s.requestCloseSpace(key) })
			}
		}
		if len(keys) > 1 && slices.Contains(keys, key) {
			add("next-workspace", "Next workspace", "global/terminal-workspace-next", chevronRightIcon, func() { list.showNextEntry(1) })
			add("previous-workspace", "Previous workspace", "global/terminal-workspace-previous", chevronLeftIcon, func() { list.showNextEntry(-1) })
		}
		label := "Collapse the list"
		if list.railCollapsed {
			label = "Expand the list"
		}
		add("fold", label, "", paneExpandedIcon, func() { list.foldRail(!list.railCollapsed) })
		if len(list.agentEntries()) > 0 && !list.railCollapsed {
			label = "Group by state"
			if list.agentsByState {
				label = "Group by workspace"
			}
			add("group", label, "", layersIcon, func() { list.agentsByState = !list.agentsByState })
		}
	} else {
		add("page", "Open Terminals", "", terminalIcon, func() { s.request(s.showTerminals) })
	}
	section = "Agents"
	if a != nil && a.terminalVisible() {
		for _, kind := range a.agentsToStart() {
			add("start-agent/"+kind.command, "Start "+kind.Name, "", sparkIcon, func() { a.startAgentTab(kind.command) })
			spec := &specs[len(specs)-1]
			spec.Format, spec.FormatArgs = "Start %s", []string{kind.Name}
		}
	}
	if list.nextAgent(a, 1) != "" {
		add("next-agent", "Next agent", "global/terminal-agent-next", sparkIcon, func() { s.goToTerminal(list.nextAgent(a, 1)) })
		add("previous-agent", "Previous agent", "global/terminal-agent-previous", sparkIcon, func() { s.goToTerminal(list.nextAgent(a, -1)) })
	}
	section = "Application"
	add("settings", "Terminal settings", "", settingsIcon, func() { page.openSettingsSection(settingsPageTerminal) })
	add("shortcuts", "Keyboard shortcuts", "", keyboardIcon, page.openKeybindings)
	if page.terminals != nil {
		add("home", "Home", "", homeIcon, func() { s.request(s.showHome) })
	}
	add("zoom-in", "Larger text", "", fontIcon, func() { page.changeTextSize(1) })
	add("zoom-out", "Smaller text", "", fontIcon, func() { page.changeTextSize(-1) })
	add("zoom-reset", "Default text size", "", fontIcon, func() { page.changeTextSize(0) })
	add("updates", "Check for updates", "", updateIcon, s.checkForUpdates)
	if strings.TrimSpace(s.palette.query) != "" {
		// Too many to list before one is asked for.
		for _, name := range themeNames {
			add("theme/"+name, "Theme: "+name, "", sunIcon, func() {
				page.settings.Theme = name
				page.saveSettings()
			})
			spec := &specs[len(specs)-1]
			spec.Format, spec.FormatArgs = "Theme: %s", []string{name}
		}
	}
	for _, spec := range s.terminalSpecs() {
		if spec.ID != terminalGoPrefix+"none" {
			spec.Prefix, spec.Section = terminalPaletteMode, "Terminals"
			specs = append(specs, spec)
		}
	}
	return specs
}

// showEntry shows the terminals of an entry of the page's list.
func (st *terminalsState) showEntry(key string) {
	st.selected = key
	st.shell.syncTerminals()
	st.shell.startSpaceTerminal()
	if st.target != nil {
		if active := st.target.app.activeTerminal(); active != nil {
			st.target.app.showTerminalSession(active.id)
		}
	}
}

// pasteClipboard pastes as the terminal's own key does, files and images too.
func (a *app) pasteClipboard(id uint64, window *ui.Context) {
	_, session := a.terminalSessionByID(id)
	if session == nil || session.pane == nil {
		return
	}
	dir := session.startDir
	if dir == "" {
		dir = a.snapshot.Root
	}
	data := window.Clipboard().Data()
	taken := false
	if session.remote {
		taken = a.pasteIntoRemoteTerminal(session, data)
	} else {
		taken = a.pasteIntoTerminal(session.pane, dir, a.terminalKind(session).ID != "", data)
	}
	if !taken {
		session.pane.PasteData(data)
	}
}

// changeTextSize makes the terminals' text larger or smaller by a step, or 0
// for the size it came with.
func (a *app) changeTextSize(step float64) {
	size := defaultTerminalFontSize
	if step != 0 {
		size = min(max(a.settings.TerminalFontSize+step, 6), 40)
	}
	a.settings.TerminalFontSize = size
	a.settingsChanged()
}

// ---- View ---------------------------------------------------------------

// terminalView is the palette's inside in this mode: the field, and the rows.
func (d *paletteDialog) terminalView() {
	s := d.shell
	scroll := ui.ScrollView().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).TrackScroll(lazyScroll(&s.palette.scroll))
	scroll.Children(func() {
		ui.Show(live(func() bool { return len(d.results()) == 0 }), func() {
			ui.Text(tr("No commands match your search")).Style(st.Padding(16, 12), st.TextColor(st.Palette.TextMuted))
		}, func() {
			ui.Column().Role(ui.RoleListBox).Label(tr("Available commands")).
				Style(st.Width(st.Fill), st.Gap(2), st.NoShrink(true)).Children(func() {
				ui.For(live(d.items), func(item paletteItem) commandID { return item.id }, d.terminalRow)
			})
		})
	})
	ui.Show(liveBool(func() bool { return s.palette.notice != "" }), func() {
		ui.Text(live(func() string { return s.palette.notice })).Style(st.TextColor(st.Palette.Warning), smallText(1))
	})
}

// terminalRow is one line: what it does, and its key at the end.
func (d *paletteDialog) terminalRow(item paletteItem) {
	s, candidates := d.shell, ui.Untrack(d.results)
	if item.index < 0 || item.index >= len(candidates) || candidates[item.index].ID != item.id {
		return
	}
	c := candidates[item.index]
	if item.section != "" {
		ui.Text(tr(item.section)).Style(st.Padding(8, 12, 4, 12), st.FontWeight(st.Bold), smallText(1), st.TextColor(st.Palette.TextMuted))
	}
	selected := liveBool(func() bool { return s.palette.selected == item.index })
	row := navButtonBase().Role(ui.RoleOption).Label(strings.TrimSuffix(fmt.Sprintf("%s, %s", c.Label, c.Detail), ", ")).Selected(selected)
	row.Style(st.Direction(st.Horizontal), st.Width(st.Fill), st.MinWidth(0), st.Align(st.Center), st.Gap(10),
		st.Padding(4, 12), st.Height(34), st.NoShrink(true), paletteRadius(0),
		st.Dynamic(func() st.Attr {
			if selected() {
				look := st.Background(st.Palette.Accent.Alpha(0.16))
				return st.Of(look, st.Checked(look, st.TextColor(st.Palette.Text)))
			}
			return st.Hover(st.Background(st.Palette.SurfaceHover))
		}))
	row.OnClick(handler(func() {
		s.palette.selected = item.index
		s.invokeCommand(c.ID)
	}))
	ui.Watch(selected, func(chosen, _ bool) {
		if chosen {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	row.Children(func() {
		ui.Icon(c.Glyph).Style(st.FontSize(14), st.NoShrink(true), st.TextColor(st.Palette.TextMuted))
		if len(c.MatchRanges) > 0 {
			ui.Spans(commandLabelSpans(c.Label, c.MatchRanges, st.Palette.Text, st.Palette.Accent)).Style(st.SingleLine(true), st.MinWidth(0), st.Shrink(1))
		} else {
			ui.Text(c.Label).Style(st.SingleLine(true), st.MinWidth(0), st.Shrink(1), st.TextColor(st.Palette.Text))
		}
		ui.Text(c.Detail).Style(st.Grow(1), st.Basis(0), st.MinWidth(0), st.SingleLine(true), smallText(1), st.TextColor(st.Palette.TextMuted))
		if chord := s.paletteChord(c); chord != "" {
			ui.Text(chord).Style(st.NoShrink(true), st.SingleLine(true), smallText(1), st.TextColor(st.Palette.TextMuted))
		}
	})
}
