package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"path"
	"slices"
	"strings"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// registerShortcuts installs the chrome's keys for as long as the window.
func (s *shell) registerShortcuts() {
	addWindowKeys(shellKeysRank, func(def shortcutDefinition, run func()) { s.shortcutHandler(def, run)() }, s.chromeKeys)
}

// chromeKeys is the chrome's table of window shortcuts. Ordinary keys stand
// aside while their preference is off; discovery commands stay available.
func (s *shell) chromeKeys(bind keyBinder) {
	if s.palette.open || s.activity.open {
		return
	}
	inShell := s.shellHasCtrl()
	// The palette and the file search open over what is part of a page, such as
	// a line selection, as their toolbar button does. These discovery commands
	// remain reachable even while ordinary shortcuts are disabled.
	if a := s.activeApp(); a == nil || !a.paletteBlocked() {
		bind(ui.Cmd|ui.Shift, ui.KeyP, shortcut("commands/palette", cmdShortcutChord()+"+Shift+P", tr("Open Command Palette")), s.openCommandPalette)
		if card := a.cardKeysOf(); card != nil {
			bind(ui.Cmd, ui.KeyP, shortcut("commands/find-file", cmdShortcutChord()+"+P", tr("Search files")), func() {
				card.setWorkspaceTab(sectionCode)
				card.onCard.takeFocus = true
				card.focusCodeQuickOpen()
			})
		} else if !inShell {
			bind(ui.Cmd, ui.KeyP, shortcut("commands/find-file", cmdShortcutChord()+"+P", tr("Search files")), func() { s.openCommandPaletteWithQuery("/") })
		}
	}
	if s.settings.DisableShortcuts {
		return
	}
	if a := s.activeApp(); a != nil && a.modalOpen() {
		return
	}
	if a := s.activeApp(); a != nil {
		keys := a.terminalKeysApp()
		// An editor or a field has keys of its own: this one deletes a line.
		if keys != nil || !a.textFocused() {
			a.onGlobalKey(bind, "global/terminal-goto", s.openTerminalPicker)
		}
		if keys != nil && !keys.modalOpen() {
			s.workspaceKeys(bind, a, keys)
		}
	}
	bind(ui.Ctrl, ui.KeyTab, shortcut("tabs/cycle-next", "Ctrl+Tab", tr("Switch to the next tab")), func() { s.request(func() { s.cycleTab(1) }) })
	bind(ui.Ctrl|ui.Shift, ui.KeyTab, shortcut("tabs/cycle-previous", "Ctrl+Shift+Tab", tr("Switch to the previous tab")), func() { s.request(func() { s.cycleTab(-1) }) })
	if inShell {
		return
	}
	bind(ui.Cmd|ui.Shift, ui.KeyA, shortcut("activity/open", cmdShortcutChord()+"+Shift+A", tr("Open Activity Center")), s.openActivityCenter)
	bind(ui.Cmd, ui.KeyT, shortcut("tabs/new-home", cmdShortcutChord()+"+T", tr("Open a new tab or the picker")), func() { s.request(s.showHome) })
	if card := s.activeApp().cardKeysOf(); card != nil && card.workspaceTab == sectionCode {
		return // It closes a file of the Editor in the card.
	}
	bind(ui.Cmd, ui.KeyW, shortcut("tabs/close-active", cmdShortcutChord()+"+W", tr("Close the active tab")), func() {
		s.request(func() {
			if t := s.activeTab(); t != nil {
				s.closeTab(t)
			}
		})
	})
}

// shellHasCtrl says the keyboard is in a terminal and the window's command key
// is Ctrl. Ctrl+W deletes a word there, Ctrl+P goes back in the history, Ctrl+T
// swaps letters and Ctrl+Shift+A selects everything, so those stay with it.
func (s *shell) shellHasCtrl() bool {
	a := s.activeApp()
	return ui.Cmd == ui.Ctrl && a != nil && a.terminalKeysApp() != nil
}

// titleBarView draws the window's own title bar: the brand, the tabs, +, and
// the window controls. The bar drags the window wherever no control does. On
// macOS the system keeps its traffic lights on the left, so the bar starts
// clear of them and draws no controls of its own. The bar's buttons are not
// stops of the page's keyboard travel.
func (s *shell) titleBarView() {
	window := ui.Current()
	bar := window.TitleBar()
	size := window.Size()
	ui.Row().DragWindow().Style(st.Width(st.Fill), st.Align(st.Center), st.Padding(0, 10), st.Gap(8),
		st.Dynamic(func() st.Attr { return st.Height(max(float32(titleBarHeight), bar.Get().Height)) })).Children(func() {
		if systemWindowControls {
			// The bar's 10 of padding is already inside the room the
			// traffic lights take, so the spacer adds what is left.
			ui.Box().Style(st.Dynamic(func() st.Attr { return st.Width(max(bar.Get().Left-10, 0)) }))
		}
		s.tabStripView(func() float32 {
			reserved := titleBarReserved
			if systemWindowControls {
				reserved = titleBarReserved - windowControlsRoom + bar.Get().Left
			}
			return size.Get().Width - reserved
		})
		s.plusView()
		ui.Box().Style(st.Grow(1))
		s.updaterView()
		if !systemWindowControls {
			s.windowControlsView()
		}
	})
}

// chromeButton is a button of the title bar.
func chromeButton() ui.Element {
	return ui.ButtonBase().Style(st.Align(st.Center), st.Justify(st.Center),
		themed(func(t *ui.Theme) st.Attr { return st.Radius(pillRadius(t)) }))
}

// updaterView is always a manual check button. After a background check finds
// a release it gains an accent face and a dot over the icon's top-right corner,
// so the update is visible without interrupting the user's work; clicking opens
// the updater's release notes and install flow.
func (s *shell) updaterView() {
	version := func() string { trackUI(); return strings.TrimSpace(s.availableUpdate) }
	button := chromeButton().Style(st.Height(tabPillHeight), st.Padding(5), restyled(func(t *ui.Theme) st.Attr {
		if version() != "" {
			return st.Background(t.Accent.Alpha(0.14))
		}
		return st.Of(st.Background(st.Transparent), st.Hover(st.Background(t.SurfaceHover)))
	})).Label(func() string {
		if version() != "" {
			return tr("Update available")
		}
		return tr("Check for updates")
	}).Tooltip(func() string {
		if v := version(); v != "" {
			return trf("Update %s is available — click to install", v)
		}
		return tr("Check for updates")
	}).OnClick(handler(func() { s.checkForUpdates() }))
	button.Children(func() {
		ui.Box().Style(st.Width(18), st.Height(18)).Children(func() {
			ui.Icon(updateIcon).Style(st.FontSize(15), restyled(func(t *ui.Theme) st.Attr {
				if version() != "" {
					return st.TextColor(t.Accent)
				}
				return st.TextColor(t.TextMuted)
			}))
			ui.Box().Style(st.Position(st.Absolute), st.Right(0), st.Top(0), st.Width(7), st.Height(7), st.Radius(chromeRadius(4)),
				st.Background(st.Palette.Danger)).Hidden(func() bool { return version() == "" })
		})
	})
}

// plusView opens another repository: the picker, or the one the window already
// shows. It dims once the cap leaves no room for another page.
func (s *shell) plusView() {
	ui.Show(liveBool(func() bool { return !s.hasHome() && s.repositoryCount() >= s.repositoryLimit() }), func() {
		dropStop(flatIconButton("New tab", "", plusIcon, 15, 6, func() bool { return true }, nil).
			Tooltip(live(func() string { return trf("New tab — up to %d repositories", s.repositoryLimit()) })))
	}, func() {
		dropStop(flatIconButton("New tab", "New tab (Ctrl+T) — choose a repository", plusIcon,
			15, 6, nil, func() { s.request(s.showHome) }))
	})
}

// tabStripView lays the pills out across the room the bar leaves them. Pinned
// pills keep a fixed width and the others share the rest. Those that do not fit
// scroll, the pinned ones staying in place, and a button lists them all.
func (s *shell) tabStripView(available func() float32) {
	layout := func() tabLayout { trackUI(); return s.tabLayout(available()) }
	pills := func(tabs func(tabLayout) []*tab) {
		ui.For(func() []*tab { return tabs(layout()) }, func(t *tab) *tab { return t }, func(t *tab) {
			s.tabView(t, func() float32 { return layout().widthFor(t) })
		})
	}
	ui.Row().Style(st.Align(st.Center), st.Gap(tabStripGap)).Children(func() {
		pills(func(l tabLayout) []*tab { return slices.Clone(s.tabs[:l.fixed]) })
		// As high as the bar, so that its scroll bar lies below the pills.
		tabScrollerOn(&s.tabScroll, func(*ui.Theme) st.Color { return st.Transparent }).
			Style(st.Overflow(st.ScrollX), st.Direction(st.Horizontal), st.Align(st.Center), st.Gap(tabStripGap),
				st.NoShrink(true), st.Height(titleBarHeight), st.Dynamic(func() st.Attr { return st.Width(layout().strip) })).
			Children(func() {
				pills(func(l tabLayout) []*tab { return slices.Clone(s.tabs[l.fixed:]) })
			})
		s.followOpenTab(layout)
	})
	ui.Show(func() bool { return layout().crowded }, func() {
		button := flatIconButton("All tabs", "All tabs", chevronDownIcon, 15, 6, nil, nil)
		dropStop(button)
		button.PopoverMenuButton(safeEvent(s.tabListMenu))
	})
}

// followOpenTab scrolls the strip to the open tab when another is opened or
// moved, or the strip changes. The user may scroll away from it meanwhile.
func (s *shell) followOpenTab(layout func() tabLayout) {
	type place struct {
		tab   *tab
		index int
		count int
		tabLayout
	}
	var last place
	ui.AfterFrame(safeEvent0(func() {
		l := layout()
		now := place{s.activeTab(), s.active, len(s.tabs), l}
		if now.tab == last.tab && now.index == last.index && now.count == last.count && now.tabLayout.equal(last.tabLayout) {
			return
		}
		last = now
		index := s.active - l.fixed
		if index < 0 {
			return
		}
		// A strip whose pinned tabs scroll too has those before it.
		var from, long, end float32
		for i, t := range s.tabs[l.fixed:] {
			width := l.widthFor(t)
			if i == index {
				from, long = end, width
			}
			end += width + tabStripGap
		}
		x := s.tabScroll.X()
		if to := tabInSight(x, max(end-tabStripGap-l.strip, 0), l.strip, from, long); to != x {
			s.tabScroll.ScrollTo(to, 0)
		}
	}))
}

// tabListMenu lists every tab to go to. Tabs of one name say their folder too.
func (s *shell) tabListMenu(m *ui.Menu) {
	count := map[string]int{}
	for _, t := range s.tabs {
		count[t.title()]++
	}
	for i, t := range s.tabs {
		title := t.title()
		item := m.Item(title).Radio(i == s.active).Tooltip(t.tooltip()).
			OnClick(handler(func() { s.request(func() { s.activateTab(t) }) }))
		if count[title] > 1 && t.path() != "" {
			item.Trailing(repoName(path.Dir(strings.ReplaceAll(t.path(), "\\", "/"))))
		}
	}
}

// tabLayout is how the strip shares its room.
type tabLayout struct {
	// width is that of each tab that is not pinned.
	width float32
	// fixed is how many tabs, from the first, stay in place, and strip the width
	// of the part after them, which scrolls.
	fixed int
	strip float32
	// crowded says that the tabs do not all fit.
	crowded bool
	// pinnedWidths is each pinned tab's own width, sized to its title.
	pinnedWidths map[*tab]float32
}

// equal reports whether two layouts place and size the tabs the same way.
func (l tabLayout) equal(other tabLayout) bool {
	if l.width != other.width || l.fixed != other.fixed || l.strip != other.strip || l.crowded != other.crowded || len(l.pinnedWidths) != len(other.pinnedWidths) {
		return false
	}
	for t, w := range l.pinnedWidths {
		if ow, ok := other.pinnedWidths[t]; !ok || ow != w {
			return false
		}
	}
	return true
}

// widthFor is the width of a tab in this layout.
func (l tabLayout) widthFor(t *tab) float32 {
	if t.pinned {
		if w, ok := l.pinnedWidths[t]; ok {
			return w
		}
		return pinnedTabWidth
	}
	return l.width
}

// tabLayout spreads the room across the tabs, clamped so that a pill keeps a
// name to read at one end and does not sprawl at the other.
func (s *shell) tabLayout(available float32) tabLayout {
	pinned := 0
	pinnedWidths := make(map[*tab]float32, len(s.tabs))
	pinnedTotal := float32(0)
	for _, t := range s.tabs {
		if t.pinned {
			w := pinnedTabWidthFor(t.title())
			pinnedWidths[t] = w
			pinnedTotal += w
			pinned++
		}
	}
	rest := len(s.tabs) - pinned
	long := func(count int, width float32) float32 {
		return max(float32(count)*(width+tabStripGap)-tabStripGap, 0)
	}
	// The gap between the pinned tabs and the strip is there with either empty.
	front := pinnedTotal + float32(pinned)*tabStripGap
	l := tabLayout{width: tabMaxWidth, fixed: pinned, pinnedWidths: pinnedWidths}
	if rest > 0 {
		l.width = min(max((available-front+tabStripGap)/float32(rest)-tabStripGap, tabMinWidth), tabMaxWidth)
	}
	l.strip = long(rest, l.width)
	// A window that has no size yet is not crowded.
	if available <= 0 || front+l.strip <= available+0.5 {
		return l
	}
	l.crowded = true
	available = max(available-tabListRoom, 0)
	if front > available/2 {
		// So many are pinned that they would leave the others no room.
		l.fixed, front = 0, 0
	}
	l.strip = available - front
	return l
}

// pinnedTabTitleWidth estimates the room a title takes at the title bar's
// font size: wide (CJK) runes count double, everything else single.
func pinnedTabTitleWidth(title string) float32 {
	units := float32(0)
	for _, r := range title {
		switch {
		case r >= 0x1100 && r <= 0x115F,
			r >= 0x2E80 && r <= 0xA4CF,
			r >= 0xAC00 && r <= 0xD7A3,
			r >= 0xF900 && r <= 0xFAFF,
			r >= 0xFE30 && r <= 0xFE4F,
			r >= 0xFF00 && r <= 0xFF60,
			r >= 0xFFE0 && r <= 0xFFE6,
			r >= 0x20000 && r <= 0x3FFFD:
			units += 2
		default:
			units++
		}
	}
	return units * 7.2
}

// pinnedTabWidthFor is the width of a pinned pill: room for its pin, its
// padding and its title, clamped so a short name stays a target and a long
// one does not crowd the strip.
func pinnedTabWidthFor(title string) float32 {
	width := 16 + 12 + 7 + pinnedTabTitleWidth(title) + 8
	return min(max(width, pinnedTabMinWidth), tabMaxWidth)
}

// pillRadius keeps the pills rounded in every theme, sharp when the settings
// ask for sharp corners and square in the classic themes, whose controls are.
func pillRadius(theme *ui.Theme) float32 {
	if currentChrome().sharp || currentChrome().square {
		return 0
	}
	return min(max(theme.Radius+2, 3), 10)
}

// tabFace is what a pill shows.
type tabFace struct {
	active, pinned, linked, overview, workbench, terminals, home, close, colored bool
	title                                                                        string
	color                                                                        st.Color
	mark                                                                         agentMark
}

// tabView is one pill: its name and the close control on the page the pointer
// is on. A right click opens the tab's menu.
func (s *shell) tabView(t *tab, width func() float32) {
	hovered := ui.NewSignal(false)
	dragOver := ui.NewSignal(false)
	active := func() bool { trackUI(); return s.activeTab() == t }
	pill := ui.Row().Role(ui.RoleTab).Checked(active).Focusable().FocusRing(true).
		Label(func() string { trackUI(); return t.title() }).
		Tooltip(func() string { trackUI(); return t.tooltip() }).
		OnHover(safeEvent(hovered.Set))
	pill.Style(st.Height(tabPillHeight), st.Align(st.Center), st.NoShrink(true), st.BorderWidth(1),
		st.Dynamic(func() st.Attr {
			if t.pinned {
				return st.Of(st.Width(width()), st.Gap(3), st.Padding(0, 4))
			}
			return st.Of(st.Width(width()), st.Gap(7), st.Padding(0, 8))
		}),
		restyled(func(theme *ui.Theme) st.Attr {
			var background, border st.Color
			if currentChrome().raisedTabs {
				// The classic themes give a tab the face of their buttons, or
				// all of its color.
				background, border = classicTabFace(theme, t, active(), hovered.Get())
			} else {
				// No outline: the open tab has a light fill, the others are bare
				// names. A color is the dot before the name.
				background, border = st.Transparent, st.Transparent
				switch {
				case active() && tabGlides():
					// The fill is a separate one that glides to the open tab.
				case active():
					background = tabOpenFill(theme)
				case hovered.Get():
					background = theme.Text.Alpha(0.05)
				}
			}
			width := float32(1)
			if dragOver.Get() {
				border, width = theme.Accent, 2
			}
			// Raised while it waits, sunken while it is the open one.
			face := st.Of(st.Radius(pillRadius(theme)), st.Background(background), st.BorderColor(border), st.BorderWidth(width))
			if !currentChrome().raisedTabs {
				return face
			}
			return st.Of(face, classicBevelFor(theme, !active()))
		}))
	s.tabKeyboard(pill, t)
	activate := func() { s.request(func() { s.activateTab(t) }) }
	closeTab := func() { s.request(func() { s.closeTab(t) }) }
	canClose := func() bool { return s.canClose(t) }
	pill.OnClick(handler(activate))
	onMiddleClick(canClose, closeTab, pill)
	s.onElementShortcut(pill, 0, ui.KeyEnter, shortcut("tabs/activate-enter", "Enter", tr("Open the chosen item")), activate)
	s.onElementShortcut(pill, 0, ui.KeySpace, shortcut("tabs/activate-space", "Space", tr("Open the chosen item")), activate)
	// Dragging a pill onto another moves it there. The payload names the tab
	// itself, not its position, so a drop still lands right if the strip changed.
	pill.Drag(tabDrag{tab: t})
	takes := func(dragged tabDrag) bool { return dragged.tab != t && dragged.tab.pinned == t.pinned }
	pill.OnDragOver(safeEvent2(func(dragged tabDrag, over bool) { dragOver.Set(over && takes(dragged)) }))
	pill.OnDrop(safeEvent2(func(dragged tabDrag, _ ui.Point) {
		source := dragged.tab
		handler(func() { s.request(func() { s.moveTab(source, t) }) })()
	}))
	pill.PopoverMenu(safeEvent(func(m *ui.Menu) { s.tabMenu(m, t, currentServices()) }))
	pill.Children(func() {
		// The open tab's tint. Each tab draws its own while it is open, matched by
		// name, so on a switch it flies from the tab that was open to the new one.
		ui.Show(func() bool {
			trackUI()
			if !active() || !tabGlides() {
				return false
			}
			_, colored := t.tabColor()
			return !colored || !currentChrome().raisedTabs
		}, func() {
			fill := ui.Box().PassThrough(true).Style(st.Position(st.Absolute), st.Top(-1), st.Left(-1), st.Right(-1), st.Bottom(-1),
				restyled(func(theme *ui.Theme) st.Attr {
					if currentChrome().raisedTabs {
						return st.Of(st.Radius(pillRadius(theme)), st.BorderWidth(1),
							st.Background(theme.Accent.Alpha(0.2)), st.BorderColor(theme.Accent.Alpha(0.55)))
					}
					return st.Of(st.Radius(pillRadius(theme)), st.Background(tabOpenFill(theme)))
				}))
			fill.Style(ui.Animate(&ui.Transition{Animation: commitModeGlide, Match: "tab-open-fill", Fly: true, Position: true, Size: true}))
		})
		ui.DynamicOn(func() tabFace {
			trackUI()
			face := tabFace{active: active(),
				pinned: t.pinned, linked: t.linkedWorktree(), overview: t.isOverview(), workbench: t.isWorkbench(), terminals: t.isTerminals(),
				home: t.isHome() && t.path() == "", title: t.title()}
			face.close = (face.active || hovered.Get()) && s.canClose(t)
			face.color, face.colored = t.tabColor()
			face.mark = s.terminals.tabMark(t)
			return face
		}, func(face tabFace) { s.tabContent(t, face, canClose, closeTab) })
	})
	open := bindFunc(func() bool { return s.tabColorTab == t && s.tabColorOpen }, func(v bool) {
		s.tabColorOpen = v
		if !v {
			s.tabColorTab = nil
		}
	})
	ui.Popover(pill, open, func(panel ui.Element) {
		panel.Children(func() { s.tabColorPanel(t) })
	})
}

// tabOpenFill is the face of the open tab, a soft tint of the theme's accent.
// A light page shows a tint sooner than a dark one.
func tabOpenFill(theme *ui.Theme) st.Color {
	if theme.Dark {
		return theme.Accent.Alpha(0.18)
	}
	return theme.Accent.Alpha(0.13)
}

// classicTabFace is a tab's face and edge in the themes with raised buttons.
func classicTabFace(theme *ui.Theme, t *tab, active, hovered bool) (background, border st.Color) {
	color, colored := t.tabColor()
	black, white := st.RGB(0, 0, 0), st.RGB(255, 255, 255)
	switch {
	case active && colored:
		return color, color.Mix(black, 0.25)
	case active && tabGlides():
		return st.Transparent, st.Transparent
	case active:
		return theme.Accent.Alpha(0.2), theme.Accent.Alpha(0.55)
	case hovered && colored:
		return color.Mix(white, 0.18), color.Mix(black, 0.2)
	case hovered:
		return theme.SurfaceHover.Alpha(0.6), theme.Border.Alpha(0.8)
	case colored:
		return color.Alpha(0.5), color.Mix(black, 0.2).Alpha(0.4)
	}
	return theme.Surface, theme.Border
}

func (s *shell) tabContent(t *tab, face tabFace, canClose func() bool, closeTab func()) {
	muted := st.TextColor(st.Palette.TextMuted)
	foreground, linked := muted, st.TextColor(st.Palette.Accent)
	// The classic themes fill a tab with its color, so its words are in ink that
	// reads on it. The others keep theirs, and show the color as a dot.
	filled := face.colored && currentChrome().raisedTabs
	if filled {
		foreground = st.TextColor(accentText(face.color))
		linked = foreground
	}
	dot := face.colored && !filled
	closeButton := func() { onMiddleClick(canClose, closeTab, s.tabCloseButton(t, foreground)) }
	if face.pinned {
		icon := pinIcon
		if face.linked {
			icon = worktreesIcon
		}
		if face.overview {
			icon = overviewIcon
		}
		if face.workbench {
			icon = workbenchIcon
		}
		if face.terminals {
			icon = terminalIcon
		}
		mark := ui.Icon(icon).Style(st.FontSize(11), st.NoShrink(true), foreground)
		if dot {
			mark.Style(st.TextColor(face.color))
		}
		if face.mark != markNone {
			mark.Style(st.TextColor(face.mark.color()))
		}
		color := muted
		if face.active {
			color = st.TextColor(st.Palette.Text)
		}
		if face.colored {
			color = foreground
		}
		title := ui.Text(face.title).Style(st.Grow(1), st.MinWidth(0), st.SingleLine(true), color)
		if face.active {
			title.Style(st.FontWeight(st.Bold))
		}
		return
	}
	if dot {
		ui.Box().Style(st.Width(8), st.Height(8), cornerRadius(4), st.NoShrink(true), st.Background(face.color))
	}
	if face.linked {
		ui.Icon(worktreesIcon).Style(st.FontSize(12), linked)
	}
	if face.overview {
		ui.Icon(overviewIcon).Style(st.FontSize(12), linked)
	}
	if face.workbench {
		ui.Icon(workbenchIcon).Style(st.FontSize(12), linked)
	}
	if face.terminals {
		ui.Icon(terminalIcon).Style(st.FontSize(12), linked)
	}
	if face.home {
		// The app names itself on its own page; a repository's tab has no mark.
		appLogo(18)
	}
	if face.mark != markNone {
		agentDot(func() agentMark { return face.mark })
	}
	color := muted
	if face.active {
		color = st.TextColor(st.Palette.Text)
	}
	if filled {
		color = foreground
	}
	title := ui.Text(face.title).Style(st.Grow(1), st.MinWidth(0), st.SingleLine(true), color)
	if face.active {
		title.Style(st.FontWeight(st.Bold))
	}
	if face.close {
		closeButton()
	}
}

// tabCloseButton closes one page from its pill, without also switching to it.
func (s *shell) tabCloseButton(t *tab, foreground st.Attr) ui.Element {
	button := ui.ButtonBase().Style(st.Width(16), st.Height(16), st.Radius(chromeRadius(4)), st.NoShrink(true),
		st.Align(st.Center), st.Justify(st.Center), st.Hover(st.Background(st.Palette.SurfacePressed)))
	button.Label(tr("Close tab") + " " + t.title()).Tooltip(live(func() string { return s.closeTabHint(t) })).
		OnClick(handler(func() { s.request(func() { s.closeTab(t) }) }))
	button.Children(func() {
		ui.Icon(closeIcon).Style(st.FontSize(10), foreground)
	})
	return button
}

// closeTabHint is the tooltip of a tab's close button. That of the Terminals page
// says that closing it ends no shell, and what does.
func (s *shell) closeTabHint(t *tab) string {
	switch {
	case !t.isTerminals():
		return tr("Close tab")
	case termhost.Supported && s.currentSettings().KeepTerminals:
		return tr("Close tab. Your terminals keep running in the background, also after you quit lazygitGo.")
	}
	return tr("Close tab. Your terminals keep running in the background until you quit lazygitGo.")
}

// renameTab asks for the name of the page's repository. The page is brought
// forward first, so the modal that takes the name sits on it.
func (s *shell) renameTab(t *tab) {
	if t == nil || t.app == nil {
		return
	}
	if t.isOverview() {
		// An Overview is named in its own dialog, which also checks for a duplicate.
		s.activateTab(t)
		t.app.openOverviewSetup()
		return
	}
	if !t.repository() {
		return
	}
	s.activateTab(t)
	t.app.openTabRename(t.path())
}

// spreadRecentName gives a name chosen in one page to every other page, so a
// pill and the picker's card name the repository the same way. The page that
// chose it has already stored the name.
func (s *shell) spreadRecentName(source *app, path, name string) {
	for _, t := range s.tabs {
		if t.app == nil || t.app == source {
			continue
		}
		t.app.setRecentName(path, name)
	}
}

// tabMenu is Chrome's tab menu in the app's own look: pin, close, close the
// neighbours, close all, then the repository's path.
func (s *shell) tabMenu(m *ui.Menu, t *tab, services uiServices) {
	item := func(label string, run func()) *ui.MenuItem {
		entry := m.Item(tr(label))
		entry.OnClick(handler(func() { s.request(run) }))
		return entry
	}
	if t.repository() || t.ownPage() {
		if t.repository() || t.isOverview() {
			item("Rename tab", func() { s.renameTab(t) })
		}
		if !t.isTerminals() {
			item("Tab color", func() { s.tabColorTab = t; s.tabColorOpen = true })
			m.Separator()
		}
		label := "Pin tab"
		if t.pinned {
			label = "Unpin tab"
		}
		item(label, func() { s.togglePin(t) })
		m.Separator()
	}
	item("Close tab", func() { s.closeTab(t) }).Disabled(!s.canClose(t))
	item("Close other tabs", func() { s.closeOthers(t) }).Disabled(!s.hasOtherClosable(t))
	item("Close tabs to the right", func() { s.closeRight(t) }).Disabled(!s.hasClosableRight(t))
	if len(s.tabs) > 1 {
		item("Close all tabs", s.closeAll)
	}
	if t.repository() {
		m.Separator()
		m.Item(tr("Copy repository path")).OnClick(handler(func() {
			// The confirmation belongs on the page in front, which may not be
			// the tab the menu was opened on.
			toast := s.activeApp()
			if toast == nil {
				toast = t.app
			}
			toast.notifyCopied(services, "repository path", t.path())
		}))
	}
}

// tabColorPanel is the palette picker a tab offers. The chosen color is written
// to the repository's remembered history entry, so it follows the repository
// into every future opening.
func (s *shell) tabColorPanel(t *tab) {
	hex, _ := t.tabColorHex()
	tabColorPalette(hex, t.setTabColor, t.clearTabColor, func() {
		s.tabColorOpen = false
		s.tabColorTab = nil
	})
}

// tabColorPalette is a row of the accent swatches, a well for a custom color,
// and the way back to the theme, for a tab whose color is hex, "" for none.
func tabColorPalette(hex string, choose func(hex string), reset, done func()) {
	colorPalette("Tab color", "Reset tab color", hex, choose, reset, done)
}

// colorPalette is tabColorPalette under a title of its own.
func colorPalette(title, resetLabel, hex string, choose func(hex string), reset, done func()) {
	custom, has := parseCustomAccent(hex)
	if !has {
		custom = st.RGB(64, 105, 225)
	}
	ui.Column().Style(st.Gap(10), st.Padding(12)).Children(func() {
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			ui.Text(tr(title)).Style(st.FontWeight(st.Bold))
			ui.Box().Style(st.Grow(1))
			if has {
				ui.Button(tr(resetLabel)).OnClick(handler(func() {
					reset()
					done()
				}))
			}
		})
		ui.Row().Style(st.Gap(6), st.Wrap(true)).Children(func() {
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := has && hex == formatCustomAccent(color)
				swatch := ui.ButtonBase().Style(st.Width(26), st.Height(26), st.Align(st.Center), st.Justify(st.Center),
					st.Background(color), st.BorderWidth(2), themed(func(t *ui.Theme) st.Attr { return st.Radius(chromeRadius(t.Radius + 4)) }))
				if chosen {
					swatch.Style(st.BorderColor(st.Palette.Text))
				} else {
					swatch.Style(st.BorderColor(st.Transparent), st.Hover(st.BorderColor(st.Palette.Text.Alpha(0.5))))
				}
				swatch.Label(tr(name)).Tooltip(tr(name)).OnClick(handler(func() {
					// A swatch is a finished choice: apply it and put the palette away.
					choose(formatCustomAccent(color))
					done()
				}))
				swatch.Children(func() {
					if chosen {
						ui.Icon(commitIcon).Style(st.FontSize(14), st.TextColor(accentText(color)))
					}
				})
			}
			well := bindFunc(func() st.Color { return custom }, func(v st.Color) {
				custom = v
				choose(formatCustomAccent(v))
			})
			ui.ColorWell(well).Label(tr("Custom tab color")).Tooltip(tr("Choose a custom tab color"))
		})
	})
}

// windowControlsView draws minimize, maximize or restore, full screen, and
// close, since the system's are hidden.
func (s *shell) windowControlsView() {
	size := ui.Current().Size()
	// The window's state changes with its size.
	state := func(read func() bool) func() bool {
		return func() bool { trackUI(); size.Get(); return read() }
	}
	ui.Row().Style(st.Align(st.Center), st.Gap(2)).Children(func() {
		s.windowControlView("Minimize window", "Minimize", minimizeIcon,
			false, func() {
				if s.window != nil {
					s.window.Minimize()
				}
			})
		ui.DynamicOn(state(s.isMaximized), func(maximized bool) {
			icon, tip := maximizeIcon, "Maximize"
			if maximized {
				icon, tip = restoreIcon, "Restore"
			}
			s.windowControlView("Maximize window", tip, icon, true, func() {
				if s.window != nil {
					s.window.ToggleMaximize()
				}
			})
		})
		ui.DynamicOn(state(s.isFullScreen), func(full bool) {
			icon, tip := fullscreenIcon, "Enter full screen"
			if full {
				icon, tip = exitFullscreenIcon, "Exit full screen"
			}
			s.windowControlView("Full screen", tip, icon, false, func() {
				switch {
				case s.window == nil:
				case full:
					// Always out to a window that can be dragged: one that was
					// maximized before would come back maximized, which only a
					// long pull downwards moves.
					s.window.SetFullScreen(false)
					s.window.Unmaximize()
				default:
					s.window.ToggleFullScreen()
				}
			})
		})
		s.windowCloseView()
	})
}

// windowControlView is one window control, with the maximize one telling
// Windows where its snap layouts belong.
func (s *shell) windowControlView(label, tip string, icon *ui.SVG, maximize bool, run func()) {
	button := chromeButton().Style(st.Width(windowControlSize), st.Height(tabPillHeight),
		st.Hover(st.Background(st.Palette.SurfaceHover)))
	button.Label(tr(label)).Tooltip(tr(tip)).OnClick(handler(run))
	if maximize && s.window != nil {
		button.MaximizeButton()
	}
	button.Children(func() {
		ui.Icon(icon).Style(st.FontSize(13), st.TextColor(st.Palette.Text))
	})
}

// windowCloseView is the close control, red on hover as every window's is.
func (s *shell) windowCloseView() {
	button := chromeButton().Style(st.Width(windowControlSize), st.Height(tabPillHeight),
		st.TextColor(st.Palette.Text),
		st.Hover(st.Background(st.Palette.Danger.Alpha(0.16)), st.TextColor(st.Palette.Danger)))
	button.Label(tr("Close window")).Tooltip(func() string {
		trackUI()
		if hideOnCloseEnabled() {
			return tr("Minimize to the tray")
		}
		return tr("Close")
	}).OnClick(handler(func() {
		if s.window != nil {
			s.window.Close()
		}
	}))
	button.Children(func() { ui.Icon(closeIcon).Style(st.FontSize(13)) })
}

// isMaximized reports the window's state, false while a test has no window.
func (s *shell) isMaximized() bool {
	return s.window != nil && s.window.IsMaximized()
}

// tabGlides says the open tab's tint travels between tabs. A desktop that asks
// for less motion gets the tint in place at once.
func tabGlides() bool { return modalMotionEnabled && !modalsRebuilding }
