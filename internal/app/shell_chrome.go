package app

import (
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
	// The palette and the file search open over what is part of a page, such as
	// a line selection, as their toolbar button does. These discovery commands
	// remain reachable even while ordinary shortcuts are disabled.
	if a := s.activeApp(); a == nil || !a.paletteBlocked() {
		bind(ui.Cmd|ui.Shift, ui.KeyP, shortcut("commands/palette", cmdShortcutChord()+"+Shift+P", tr("Open Command Palette")), s.openCommandPalette)
		bind(ui.Cmd, ui.KeyP, shortcut("commands/find-file", cmdShortcutChord()+"+P", tr("Search files")), func() { s.openCommandPaletteWithQuery("/") })
	}
	if s.settings.DisableShortcuts {
		return
	}
	if a := s.activeApp(); a != nil && a.modalOpen() {
		return
	}
	bind(ui.Cmd|ui.Shift, ui.KeyA, shortcut("activity/open", cmdShortcutChord()+"+Shift+A", tr("Open Activity Center")), s.openActivityCenter)
	bind(ui.Cmd, ui.KeyT, shortcut("tabs/new-home", cmdShortcutChord()+"+T", tr("Open a new tab or the picker")), func() { s.request(s.showHome) })
	bind(ui.Cmd, ui.KeyW, shortcut("tabs/close-active", cmdShortcutChord()+"+W", tr("Close the active tab")), func() {
		s.request(func() {
			if t := s.activeTab(); t != nil {
				s.closeTab(t)
			}
		})
	})
	bind(ui.Ctrl, ui.KeyTab, shortcut("tabs/cycle-next", "Ctrl+Tab", tr("Switch to the next tab")), func() { s.request(func() { s.cycleTab(1) }) })
	bind(ui.Ctrl|ui.Shift, ui.KeyTab, shortcut("tabs/cycle-previous", "Ctrl+Shift+Tab", tr("Switch to the previous tab")), func() { s.request(func() { s.cycleTab(-1) }) })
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
		s.appMarkView()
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
			ui.Box().Style(st.Position(st.Absolute), st.Right(0), st.Top(0), st.Width(7), st.Height(7), st.Radius(4),
				st.Background(st.Palette.Danger)).Hidden(func() bool { return version() == "" })
		})
	})
}

// appMarkView is the brand on the left: a quiet way back to the picker.
func (s *shell) appMarkView() {
	button := chromeButton().Style(st.Width(28), st.Height(tabPillHeight), st.Background(st.Palette.Accent.Alpha(0.12)),
		st.Hover(st.Background(st.Palette.SurfaceHover)))
	button.Label(tr("lazygitGo home")).Tooltip(tr("lazygitGo — open the repository picker")).
		OnClick(handler(func() { s.request(s.showHome) }))
	button.Children(func() { appLogo(22) })
}

// plusView opens another repository: the picker, or the one the window already
// shows. It dims once the cap leaves no room for another page.
func (s *shell) plusView() {
	ui.Show(liveBool(func() bool { return !s.hasHome() && s.repositoryCount() >= maxRepositoryTabs }), func() {
		dropStop(flatIconButton("New tab", "New tab — up to 10 repositories", plusIcon,
			15, 6, func() bool { return true }, nil))
	}, func() {
		dropStop(flatIconButton("New tab", "New tab (Ctrl+T) — choose a repository", plusIcon,
			15, 6, nil, func() { s.request(s.showHome) }))
	})
}

// tabStripView lays the pills out across the room the bar leaves them. Pinned
// pills keep a fixed width; the others share the rest, so ten tabs still fit.
func (s *shell) tabStripView(available func() float32) {
	ui.Row().Style(st.Align(st.Center), st.Gap(tabStripGap)).Children(func() {
		ui.For(func() []*tab { trackUI(); return slices.Clone(s.tabs) }, func(t *tab) *tab { return t }, func(t *tab) {
			s.tabView(t, func() float32 {
				trackUI()
				room := available()
				if i := s.indexOf(t); i >= 0 {
					return s.tabWidths(room)[i]
				}
				return 0
			})
		})
	})
}

// tabWidths spreads the room across the tabs, clamped so a pill is still a
// target at one end and still readable at the other.
func (s *shell) tabWidths(available float32) []float32 {
	widths := make([]float32, len(s.tabs))
	pinned := 0
	pinnedTotal := float32(0)
	for i := range s.tabs {
		if s.tabs[i].pinned {
			widths[i] = pinnedTabWidthFor(s.tabs[i].title())
			pinnedTotal += widths[i]
			pinned++
		}
	}
	rest := len(s.tabs) - pinned
	gaps := float32(len(s.tabs)-1) * tabStripGap
	if rest > 0 {
		total := available - gaps - pinnedTotal
		width := total / float32(rest)
		if width < tabMinWidth {
			width = tabMinWidth
		}
		if width > tabMaxWidth {
			width = tabMaxWidth
		}
		for i := range s.tabs {
			if !s.tabs[i].pinned {
				widths[i] = width
			}
		}
	}
	// Pinned pills keep room for their pin, but a strip of them at the
	// smallest window must not push the + and the controls out of the bar:
	// every pill gives up the same share instead.
	used := gaps
	for _, w := range widths {
		used += w
	}
	if available > 0 && used > available {
		scale := available / used
		for i := range widths {
			widths[i] *= scale
		}
	}
	return widths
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

// pillRadius keeps the pills rounded in every theme, sharp only when the
// settings ask for sharp corners.
func pillRadius(theme *ui.Theme) float32 {
	return min(max(theme.Radius+2, 3), 10)
}

// tabFace is what a pill shows.
type tabFace struct {
	active, narrow, tiny, pinned, linked, overview, close, colored bool
	title                                                          string
	color                                                          st.Color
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
			w := width()
			gap, pad := float32(7), float32(8)
			if w < tabNarrowWidth {
				gap, pad = 3, 4
			}
			return st.Of(st.Width(w), st.Gap(gap), st.Padding(0, pad))
		}),
		// A remembered tab background belongs to the repository, not the
		// session: the pill keeps it through every start until reset.
		restyled(func(theme *ui.Theme) st.Attr {
			color, colored := t.tabColor()
			black, white := st.RGB(0, 0, 0), st.RGB(255, 255, 255)
			var background, border st.Color
			switch {
			case active() && colored:
				background, border = color, color.Mix(black, 0.25)
			case active():
				// The open tab is tinted with the accent so it stands out from
				// the quiet outlines of the others.
				background, border = theme.Accent.Alpha(0.2), theme.Accent.Alpha(0.55)
			case hovered.Get() && colored:
				background, border = color.Mix(white, 0.18), color.Mix(black, 0.2)
			case hovered.Get():
				background, border = theme.SurfaceHover.Alpha(0.6), theme.Border.Alpha(0.8)
			case colored:
				background, border = color.Alpha(0.5), color.Mix(black, 0.2).Alpha(0.4)
			default:
				// A quiet outline, lighter than the active tab's, so every tab
				// reads as a tab rather than loose text.
				background, border = st.Transparent, theme.Border.Alpha(0.5)
			}
			width := float32(1)
			if dragOver.Get() {
				border, width = theme.Accent, 2
			}
			return st.Of(st.Radius(pillRadius(theme)), st.Background(background), st.BorderColor(border), st.BorderWidth(width))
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
	pill.PopoverMenu(func(m *ui.Menu) { s.tabMenu(m, t, currentServices()) })
	pill.Children(func() {
		ui.DynamicOn(func() tabFace {
			trackUI()
			w := width()
			face := tabFace{active: active(), narrow: w < tabNarrowWidth, tiny: w < tabTinyWidth,
				pinned: t.pinned, linked: t.linkedWorktree(), overview: t.isOverview(), title: t.title()}
			face.close = (face.active || hovered.Get()) && s.canClose(t) && !face.tiny
			face.color, face.colored = t.tabColor()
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

func (s *shell) tabContent(t *tab, face tabFace, canClose func() bool, closeTab func()) {
	muted := st.TextColor(st.Palette.TextMuted)
	foreground, linked := muted, st.TextColor(st.Palette.Accent)
	if face.colored {
		foreground = st.TextColor(accentText(face.color))
		linked = foreground
	}
	closeButton := func() { onMiddleClick(canClose, closeTab, s.tabCloseButton(t, foreground)) }
	if face.pinned {
		icon := pinIcon
		if face.linked {
			icon = worktreesIcon
		}
		if face.overview {
			icon = overviewIcon
		}
		ui.Icon(icon).Style(st.FontSize(11), st.NoShrink(true), foreground)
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
	if face.linked && !face.narrow {
		ui.Icon(worktreesIcon).Style(st.FontSize(12), linked)
	}
	if face.overview && !face.narrow {
		ui.Icon(overviewIcon).Style(st.FontSize(12), linked)
	}
	if face.close && face.narrow {
		// The close control takes the room the title would have, so a crowded
		// strip can still put away the page on screen.
		closeButton()
		return
	}
	if face.tiny {
		// The tooltip and menu still name a page too narrow for either a title
		// or a control.
		return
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
	if face.close {
		closeButton()
	}
}

// tabCloseButton closes one page from its pill, without also switching to it.
func (s *shell) tabCloseButton(t *tab, foreground st.Attr) ui.Element {
	button := ui.ButtonBase().Style(st.Width(16), st.Height(16), st.Radius(4), st.NoShrink(true),
		st.Align(st.Center), st.Justify(st.Center), st.Hover(st.Background(st.Palette.SurfacePressed)))
	button.Label(tr("Close tab") + " " + t.title()).Tooltip(tr("Close tab")).
		OnClick(handler(func() { s.request(func() { s.closeTab(t) }) }))
	button.Children(func() {
		ui.Icon(closeIcon).Style(st.FontSize(10), foreground)
	})
	return button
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
	if t.repository() || t.isOverview() {
		item("Rename tab", func() { s.renameTab(t) })
		item("Tab color", func() { s.tabColorTab = t; s.tabColorOpen = true })
		m.Separator()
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

// tabColorPanel is the palette picker a tab offers: a row of the accent
// swatches, a well for a custom color, and the way back to the theme. The
// chosen color is written to the repository's remembered history entry, so it
// follows the repository into every future opening.
func (s *shell) tabColorPanel(t *tab) {
	hex, has := t.tabColorHex()
	done := func() {
		s.tabColorOpen = false
		s.tabColorTab = nil
	}
	custom, ok := parseCustomAccent(hex)
	if !ok {
		custom = st.RGB(64, 105, 225)
	}
	s.tabColorCustom = custom
	ui.Column().Style(st.Gap(10), st.Padding(12)).Children(func() {
		ui.Row().Style(st.Align(st.Center), st.Gap(8)).Children(func() {
			ui.Text(tr("Tab color")).Style(st.FontWeight(st.Bold))
			ui.Box().Style(st.Grow(1))
			if has {
				ui.Button(tr("Reset tab color")).OnClick(handler(func() {
					t.clearTabColor()
					done()
				}))
			}
		})
		ui.Row().Style(st.Gap(6), st.Wrap(true)).Children(func() {
			for _, name := range accentNames {
				color := accentChoices[name]
				chosen := has && hex == formatCustomAccent(color)
				swatch := ui.ButtonBase().Style(st.Width(26), st.Height(26), st.Align(st.Center), st.Justify(st.Center),
					st.Background(color), st.BorderWidth(2), themed(func(t *ui.Theme) st.Attr { return st.Radius(t.Radius + 4) }))
				if chosen {
					swatch.Style(st.BorderColor(st.Palette.Text))
				} else {
					swatch.Style(st.BorderColor(st.Transparent), st.Hover(st.BorderColor(st.Palette.Text.Alpha(0.5))))
				}
				swatch.Label(tr(name)).Tooltip(tr(name)).OnClick(handler(func() {
					// A swatch is a finished choice: apply it and put the palette away.
					t.setTabColor(formatCustomAccent(color))
					done()
				}))
				swatch.Children(func() {
					if chosen {
						ui.Icon(commitIcon).Style(st.FontSize(14), st.TextColor(accentText(color)))
					}
				})
			}
			well := bindFunc(func() st.Color { return s.tabColorCustom }, func(v st.Color) {
				s.tabColorCustom = v
				t.setTabColor(formatCustomAccent(v))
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
		ui.Icon(icon).Style(st.FontSize(13), st.TextColor(st.Palette.TextMuted))
	})
}

// windowCloseView is the close control, red on hover as every window's is.
func (s *shell) windowCloseView() {
	button := chromeButton().Style(st.Width(windowControlSize), st.Height(tabPillHeight),
		st.TextColor(st.Palette.TextMuted),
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
