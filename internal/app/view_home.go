package app

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pickerHeaderHeight   float32 = 60
	pickerFooterHeight   float32 = 32
	pickerContentWidth   float32 = 1200
	pickerSplitMinWidth  float32 = 780
	recentSearchHeight   float32 = 42
	recentHeaderHeight   float32 = 39
	recentFooterHeight   float32 = 36
	recentRowHeight      float32 = 74
	recentSplitRowHeight float32 = 86
	recentRowGap         float32 = 8
	recentListPadding    float32 = 10
	recentScrollbarGap   float32 = 8
)

// homeLayout is what the picker's structure depends on; the page is made again
// when one of these changes.
type homeLayout struct {
	anyHistory, hasHistory, wide, split, stackPath, showTime bool
}

func (a *app) welcomeView(topInset float32) {
	ui.DynamicOn(live(func() int {
		switch a.state {
		case stateCloning:
			return 1
		case stateLoading:
			return 2
		}
		return 0
	}), func(page int) {
		switch page {
		case 1:
			a.cloneProgressView()
		case 2:
			a.loadingView()
		default:
			a.pickerPage(topInset)
		}
	})
}

// hasRecentHistory says whether the recent list shows at all.
func (a *app) hasRecentHistory() bool {
	return !a.settings.HomeRecentHidden && len(filterRecentMode(a.recentRepositories, "", nil)) > 0
}

// syncRecent brings the filtered, sorted list and the chosen repository up to
// date with the history. Every binding that reads them calls it first.
func (a *app) syncRecent() {
	a.visibleRecent = filterRecentMode(a.recentRepositories, a.recentFilter, nil)
	a.sortVisibleRecent()
	if !slices.Contains(a.visibleRecent, a.selectedRecent) {
		a.selectedRecent = -1
		if len(a.visibleRecent) > 0 {
			a.selectedRecent = a.visibleRecent[0]
		}
	}
}

func (a *app) pickerPage(topInset float32) {
	window := ui.Current()
	a.syncRecent()
	addWindowKeys(pageKeysRank, func(_ shortcutDefinition, run func()) { run() }, func(bind keyBinder) {
		if a.state == stateCloning || a.state == stateLoading || !a.hasRecentHistory() ||
			a.shellOverlayOpen != nil && a.shellOverlayOpen() {
			return
		}
		a.syncRecent()
		if len(a.visibleRecent) == 0 {
			return
		}
		bind(0, ui.KeyUp, shortcutDefinition{}, func() { a.moveRecentSelection(-1) })
		bind(0, ui.KeyDown, shortcutDefinition{}, func() { a.moveRecentSelection(1) })
	})

	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	a.observeClicks(root).Children(func() {
		a.homeBackgroundView()
		ui.DynamicOn(func() homeLayout {
			trackUI()
			width := window.Size().Get().Width
			var l homeLayout
			l.anyHistory = len(filterRecentMode(a.recentRepositories, "", nil)) > 0
			l.hasHistory = l.anyHistory && !a.settings.HomeRecentHidden
			l.wide = width >= pickerSplitMinWidth
			l.split = l.hasHistory && !a.pickerStacked && l.wide
			l.stackPath = l.split || width < 480
			l.showTime = width >= 490
			return l
		}, func(l homeLayout) {
			// The viewport the page's content is centred in.
			viewport := s.Dynamic(func() s.Attr {
				return s.MinHeight(max(window.Size().Get().Height-topInset-pickerHeaderHeight-pickerFooterHeight-2, 0))
			})
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				a.pickerHeaderView(l.anyHistory, l.hasHistory, l.wide, l.split)
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					switch {
					case !l.hasHistory:
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), viewport, s.Padding(24, 20),
							s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							a.pickerLauncher(false, true, l.stackPath)
						})
					case l.split:
						ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center),
							viewport, s.Align(s.Stretch), s.Padding(48, 20, 28), s.Gap(40)).Children(func() {
							a.pickerLauncher(true, false, l.stackPath)
							a.recentSectionView(true, l.showTime)
						})
					default:
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center),
							viewport, s.Padding(26, 30, 24), s.Gap(28)).Children(func() {
							a.pickerLauncher(false, false, l.stackPath)
							a.recentSectionView(false, l.showTime)
						})
					}
				})
				ui.Divider()
				a.pickerFooterView()
			})
		})
	})
}

func (a *app) moveRecentSelection(delta int) { a.moveRecentSelectionFrom(delta, false) }

// moveRecentSelectionFrom chooses another repository. With fromRow, Up from the
// first one leaves the list for the filter and the sort buttons above it; from a
// field the keys only walk the list.
func (a *app) moveRecentSelectionFrom(delta int, fromRow bool) {
	a.syncRecent()
	if len(a.visibleRecent) == 0 {
		return
	}
	current := slices.Index(a.visibleRecent, a.selectedRecent)
	if fromRow && current <= 0 && delta < 0 && a.homeRowStop.Valid() {
		// Up from the first repository goes on to the filter and the sort buttons.
		a.moveFromStop(a.homeRowStop, 0, -1)
		return
	}
	next := min(max(current+delta, 0), len(a.visibleRecent)-1)
	a.selectedRecent = a.visibleRecent[next]
	a.revealRecent = true
}

// homeFill is a launcher panel's background, thinned over a Home image.
func (a *app) homeFill(color func(theme *ui.Theme) s.Color) s.Attr {
	return restyled(func(t *ui.Theme) s.Attr { return s.Background(a.homePanel(color(t))) })
}

func homeSurface(t *ui.Theme) s.Color      { return t.Surface }
func homeSurfaceHover(t *ui.Theme) s.Color { return t.SurfaceHover }
func homeBackdrop(t *ui.Theme) s.Color     { return t.Background }

// homeButtonHover is a borderless button's face under the pointer.
func homeButtonHover(color s.Color) s.Attr {
	return s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(color)))
}

func (a *app) pickerHeaderView(anyHistory, hasHistory, wide, split bool) {
	header := ui.Row().Style(s.Width(s.Fill), s.Height(pickerHeaderHeight), s.NoShrink(true), s.Padding(0, 20),
		s.Align(s.Center), s.Gap(10))
	// The header is the page's toolbar: Up with nothing above straight on
	// goes to its buttons, as on a repository's pages (toolbarAbove).
	a.keyboardPaneRing("toolbar", header, false)
	header.Children(func() {
		// The icon already sits at the left of the tab bar above, which is also
		// the Home button, so the header carries the name alone.
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(appName).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(tr("A lightning-fast, feature-rich native client for Git and Jujutsu")).
				Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), a.homeFill(homeBackdrop),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7)).Children(func() {
			a.pickerLayoutButton("Side-by-side layout", splitIcon, false, hasHistory && wide, split)
			a.pickerLayoutButton("Stacked layout", splitBelowIcon, true, hasHistory, !split && hasHistory)
		})
		if anyHistory {
			a.recentToggleButton()
		}
		flatIconButton("Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon, 16, 8, nil, a.openKeybindings)
		// An element joins its parent where it is made, so the theme button is
		// made after the one it follows.
		theme := navButtonBase().Style(s.Width(32), s.Height(32), s.Radius(6), s.Padding(0), s.Align(s.Center),
			s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), homeButtonHover(s.Palette.SurfaceHover))
		a.themeMenuButton(theme)
		flatIconButton("Settings", "Settings (Ctrl+,)", settingsIcon, 16, 8, nil, a.openSettings)
	})
}

// recentToggleButton shows or hides the recent list, so a Home image can be
// seen whole. The choice is a saved setting, also offered in Appearance.
func (a *app) recentToggleButton() {
	label, icon := "Hide recent repositories", eyeOffIcon
	if ui.Untrack(func() bool { return a.settings.HomeRecentHidden }) {
		label, icon = "Show recent repositories", eyeIcon
	}
	flatIconButton(label, label, icon, 16, 8, nil, func() {
		a.settings.HomeRecentHidden = !a.settings.HomeRecentHidden
		a.saveSettings()
	})
}

func (a *app) pickerLayoutButton(label string, icon *ui.SVG, stacked, enabled, selected bool) {
	button := navButtonBase().Key(label).Label(tr(label)).Tooltip(tr(label)).
		Disabled(!enabled).Selected(selected).
		Style(s.Width(24), s.Height(22), s.Radius(5), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
	switch {
	case selected:
		button.Style(s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent))
	case enabled:
		button.Style(homeButtonHover(s.Palette.SurfaceHover))
	default:
		button.Style(s.Background(s.Transparent), s.BorderWidth(0))
	}
	button.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
	button.OnClick(a.on(func() { a.pickerStacked = stacked }))
}

func (a *app) pickerFooterView() {
	quiet := s.Of(s.Height(26), s.Align(s.Center), s.TextColor(s.Palette.TextMuted),
		homeButtonHover(s.Palette.SurfaceHover))
	ui.Row().Style(s.Width(s.Fill), s.Height(pickerFooterHeight), s.NoShrink(true), s.Padding(0, 20),
		s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start)).Children(func() {
			navButtonBase().Label(tr("Git hosting settings")).Tooltip(tr("Create, edit and load named Git hosting settings")).
				Style(quiet, s.Padding(0, 7)).
				Children(func() { ui.Icon(gitIcon).Style(s.FontSize(15)) }).OnClick(handler(a.openHostingAccess))
		})
		navButtonBase().Label(tr("Keyboard shortcuts")).Style(quiet, s.Padding(0, 6), s.Gap(7)).Children(func() {
			ui.Icon(keyboardIcon).Style(s.FontSize(12))
			pickerKeyHint("F1")
			ui.Text(tr("Keyboard shortcuts")).Style(s.FontSize(11), s.SingleLine(true))
		}).OnClick(handler(a.openKeybindings))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End)).Children(func() {
			hint := ui.Text("lazygitGo <path>").Style(s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
			a.terminalLaunchTooltip(hint)
		})
	})
}

// terminalCardGrace is how long the terminal card stays after the pointer
// leaves its hint and the card, for the way across between them.
const terminalCardGrace = 300 * time.Millisecond

// terminalLaunchTooltip explains opening a path from the terminal. The commands
// sit in monospace badges so they read as something to type, apart from the
// sentences around them. On macOS, where the app installs the command itself,
// its title row carries a button that installs it in one click, so the card
// is a hover popover the pointer can enter rather than a tooltip.
func (a *app) terminalLaunchTooltip(anchor ui.Element) {
	window := ui.Current()
	open := ui.NewSignal(false)
	a.terminalCard, a.terminalCardHover = false, false
	overAnchor := false
	var update func()
	update = func() {
		switch {
		case overAnchor || a.terminalCardHover:
			a.terminalCardLeft = time.Time{}
			if !a.terminalCard {
				a.terminalCard, a.terminalCardChecked = true, false
				if cliCommandSupported() && a.installTerminalCommand != nil {
					a.terminalCardHere, a.terminalCardChecked = cliCommandPointsHere(), true
				}
				open.Set(true)
			}
		case a.terminalCard && a.terminalCardLeft.IsZero():
			a.terminalCardLeft = time.Now()
			window.After(terminalCardGrace, safeEvent0(update))
		case a.terminalCard && time.Since(a.terminalCardLeft) >= terminalCardGrace:
			a.terminalCard, a.terminalCardHover = false, false
			open.Set(false)
		}
	}
	anchor.OnHover(safeEvent(func(in bool) {
		overAnchor = in
		update()
	}))
	// A press outside the card or Escape closes it too.
	ui.Watch(open.Get, func(on, was bool) {
		if was && !on {
			a.terminalCard, a.terminalCardHover = false, false
		}
	})
	ui.PopoverBase(anchor, open, func(tip ui.Element) {
		installable := cliCommandSupported() && a.installTerminalCommand != nil
		tip.Style(s.Padding(10, 12), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.25)}), s.Margin(2, 0, 2, 0))
		tip.OnHover(safeEvent(func(in bool) {
			a.terminalCardHover = in
			update()
		}))
		tip.Children(func() {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(terminalIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Open a repository or folder from the terminal")).
						Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.Grow(1))
					if installable {
						a.terminalInstallButton()
					}
				})
				ui.Column().Style(s.Gap(5)).Children(func() {
					for _, command := range []string{"lazygitGo .", "lazygitGo ~/work/project", "lazygitGo ssh://user@host/path"} {
						ui.Box().Style(s.Padding(3, 8), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
							s.Background(s.Palette.Accent.Alpha(0.12)), s.BorderWidth(1),
							s.BorderColor(s.Palette.Accent.Alpha(0.3))).Children(func() {
							ui.Text(command).Style(restyled(func(*ui.Theme) s.Attr { return s.Font(a.settings.BufferFont) }),
								smallText(1), s.TextColor(s.Palette.Text), s.SingleLine(true))
						})
					}
				})
				ui.Text(tr("If the app is already running, the path opens in a new tab.")).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
		})
	})
}

// terminalInstallButton installs the terminal command in one click. Once it
// is installed for this app, it shows so with a check, and a click installs
// it again, as after the link was changed by hand.
func (a *app) terminalInstallButton() {
	ui.DynamicOn(live(func() int {
		switch {
		case a.terminalInstalling:
			return 1
		case !a.terminalCardChecked && cliCommandPointsHere(), a.terminalCardChecked && a.terminalCardHere:
			return 2
		}
		return 0
	}), func(state int) {
		if state == 1 {
			flatIconButton("Installing the terminal command", "Installing the terminal command", downloadIcon, 14, 4,
				func() bool { return true }, func() {})
			return
		}
		label := "Install the lazygitGo terminal command"
		tooltip := "Link lazygitGo into /usr/local/bin so lazygitGo . opens a folder from a terminal"
		if state == 2 {
			label = "Reinstall the lazygitGo terminal command"
			tooltip = "The terminal command is installed. Click to reinstall it."
		}
		button := navButtonBase().Label(tr(label)).Tooltip(tr(tooltip)).
			Style(s.Padding(4), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
				homeButtonHover(s.Palette.SurfaceHover))
		button.OnClick(handler(func() { a.installTerminalCommand() }))
		button.Children(func() {
			if state == 2 {
				ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success))
				return
			}
			// The arrow bobs into its tray to draw the eye to the one thing
			// left to do here.
			bobbingDownloadIcon(14, s.Palette.Accent)
		})
	})
}

// bobbingDownloadIcon draws downloadIcon's arrow moving gently up and down
// over its still tray, once every 1.2 seconds. Where the system asks for less
// motion, the arrow keeps still.
func bobbingDownloadIcon(size float32, color s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		color := color
		if color == s.Palette.Accent {
			color = p.Theme().Accent
		}
		// downloadIcon's 16-unit box, scaled to the icon's size.
		unit := r.W / 16
		at := func(x, y float32) (float32, float32) { return r.X + x*unit, r.Y + y*unit }
		var dy float32
		if !p.Preferences().ReduceMotion {
			const period = 1200
			phase := float64(p.Now().UnixMilli()%period) / period
			dy = float32(math.Sin(2*math.Pi*phase)) * 1.3
			// A slow wave: 30 frames a second is smooth enough and spares
			// the display's full rate.
			p.AnimationFrameRate(30)
		}
		width := 1.5 * unit
		var arrow ui.Path
		arrow.MoveTo(at(8, 2.6+dy)).LineTo(at(8, 9.8+dy))
		arrow.MoveTo(at(4.8, 6.7+dy)).LineTo(at(8, 9.8+dy)).LineTo(at(11.2, 6.7+dy))
		p.StrokePath(&arrow, width, color)
		// x and y scale downloadIcon's units for the four numbers QuadTo
		// takes.
		x := func(v float32) float32 { return r.X + v*unit }
		y := func(v float32) float32 { return r.Y + v*unit }
		var tray ui.Path
		tray.MoveTo(at(2.9, 11.4)).LineTo(at(2.9, 12.7)).QuadTo(x(2.9), y(13.8), x(4), y(13.8)).
			LineTo(at(12, 13.8)).QuadTo(x(13.1), y(13.8), x(13.1), y(12.7)).LineTo(at(13.1, 11.4))
		p.StrokePath(&tray, width, color)
	})
}

func (a *app) pickerLauncher(split, empty, stackPath bool) {
	// The launcher and the recent list are read one after the other by the
	// keys, however their lines meet side by side.
	launcher := recordGroup(ui.Column().Key("workspace-launcher")).Style(s.Gap(22), s.Width(s.Fill))
	align := s.Center
	titleSize := float32(30)
	switch {
	case split:
		launcher.Style(s.Width(310), s.NoShrink(true), s.AlignSelf(s.Start), s.Padding(6, 0, 0), s.Gap(25))
		align = s.Start
	case empty:
		launcher.Style(s.MaxWidth(650))
		titleSize = 36
	}
	launcher.Children(func() {
		ui.Column().Style(s.Align(align), s.Gap(8)).Children(func() {
			ui.Text(strings.ToUpper(tr("Workspace"))).Style(s.FontSize(10), s.LetterSpacing(1.5),
				s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Open a workspace")).Style(s.FontSize(titleSize), s.FontWeight(s.Bold))
			ui.Text(tr("Pick up where you left off, or start something new.")).
				Style(s.FontSize(14), s.TextAlign(align), s.TextColor(s.Palette.TextMuted))
		})
		a.pickerPathView(split, stackPath)
		ui.DynamicOn(live(func() int {
			switch {
			case a.state == stateError:
				return 1
			case a.offerInitPath != "":
				return 2
			}
			return 0
		}), func(kind int) {
			switch kind {
			case 1:
				a.pickerErrorView()
			case 2:
				a.initPromptView()
			}
		})
		if split {
			ui.Divider()
		}
		a.pickerActionsView(split)
	})
}

func (a *app) pickerPathView(split, stack bool) {
	label, placeholder := "Folder path", "/path/to/folder"
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(tr(label)).Style(s.AlignSelf(s.Start), s.FontSize(12), s.FontWeight(s.Bold)).
			OnClick(safeEvent0(func() {
				if a.pickerPathFocus.Valid() {
					a.pickerPathFocus.Focus()
				}
			}))
		fields := ui.Row
		if stack {
			fields = ui.Column
		}
		fields().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			bar := ui.Row().Key("workspace-path-field").Style(s.Height(44), s.NoShrink(true), s.Padding(0, 13),
				s.Align(s.Center), s.Gap(10), a.homeFill(homeSurface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8))
			if stack {
				bar.Style(s.Width(s.Fill))
			} else {
				bar.Style(s.Grow(1), s.MinWidth(0))
			}
			bar.Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
				input := ui.TextInputBase(bind(&a.path))
				input.Label(tr(label))
				input.Placeholder(tr(placeholder)).AutoFocus()
				input.OnSubmit(handler(a.openFromPicker))
				input.Style(s.Grow(1), s.MinWidth(0), s.Height(38))
				a.pickerPathFocus = recordedInput(input.Element)
			})
			// A solid accent fill is harsh (saturated orange on white, bright blue
			// on dark), so the button is a tint of the accent with a matching
			// outline. On dark the tint is stronger: a faint one sinks into the
			// panel, and this is the page's main action.
			browse := navButton("").Key("workspace-browse").Style(themed(func(t *ui.Theme) s.Attr {
				fill, line, hover := float32(0.14), float32(0.5), float32(0.24)
				if t.Dark {
					fill, line, hover = 0.30, 0.75, 0.42
				}
				return s.Of(s.Background(t.Accent.Alpha(fill)), s.BorderWidth(1), s.BorderColor(t.Accent.Alpha(line)),
					s.Hover(s.Background(t.Accent.Alpha(hover))))
			}), s.Height(44), s.NoShrink(true), s.Padding(0, 18), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Gap(9))
			browse.Label(tr("Browse folder")).Tooltip(tr("Choose a folder — it opens once you pick it"))
			if stack {
				browse.Style(s.Width(s.Fill))
			} else {
				browse.Style(s.MinWidth(162))
			}
			browse.Children(func() {
				ui.Icon(folderIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
				ui.Text(tr("Browse folder")).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(s.Palette.Text))
			}).OnClick(handler(a.browse))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			pickerKeyHint("↵")
			ui.Text(tr("Enter opens the path")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *app) pickerActionsView(split bool) {
	layout := ui.Row
	if split {
		layout = ui.Column
	}
	actions := layout().Style(s.Gap(8))
	if !split {
		actions.Style(s.AlignSelf(s.Center), s.Justify(s.Center), s.Wrap(true))
	}
	actions.Children(func() {
		pickerAction("Clone repository", "From a remote Git URL", downloadIcon, split, a.openCloneForm)
		pickerAction("Clean fork", "Official code only, no upstream history", downloadIcon, split, a.openCleanForkForm)
		pickerAction("Open SSH", "Connect to a remote workspace", remotesIcon, split, a.openSSHWorkspacePicker)
		ui.Show(live(func() bool { return a.openOverviewTab != nil }), func() {
			pickerAction("Overview", "View your repositories together", workspaceOverviewIcon, split, a.openOverviewPicker)
		})
	})
}

func pickerAction(label, description string, icon *ui.SVG, split bool, run func()) {
	button := navButtonBase().Key(label).Label(tr(label)).Tooltip(tr(description)).
		Style(homeButtonHover(s.Palette.SurfaceHover), s.Align(s.Center), s.Padding(0, 12), s.Gap(12), s.Radius(8))
	if split {
		button.Style(s.Width(s.Fill), s.Height(50))
	} else {
		button.Style(s.Height(38), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	}
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		if split {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
				ui.Text(tr(description)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			ui.Icon(chevronRightIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
		}
	}).OnClick(handler(run))
}

// recentIndex is where the repository is in the history, -1 if it left.
func (a *app) recentIndex(key recentHistoryKey) int {
	return slices.IndexFunc(a.recentRepositories, func(r recentRepository) bool {
		return recentKey(r.Path, r.EditorOnly) == key
	})
}

func (a *app) recentSectionView(split, showTime bool) {
	services := currentServices()
	title, searchLabel, noMatches := "Recent folders", "Search recent folders", "No folders match your search"
	columnLabel, singular, plural := "Folder", "%d folder", "%d folders"
	actionWidth := float32(84)
	rowHeight := recentRowHeight
	gap := float32(12)
	section := recordGroup(ui.Column().Key("workspace-recent")).Style(s.Grow(1), s.MinWidth(0))
	if split {
		rowHeight = recentSplitRowHeight
		gap = 20
	} else {
		section.Style(s.Width(s.Fill))
	}
	section.Style(s.Gap(gap)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Grow(1)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(live(func() string {
					return strconv.Itoa(len(filterRecentMode(a.recentRepositories, "", nil)))
				})).Style(smallText(1), s.TextColor(s.Palette.TextMuted))
			})
			filter := ui.SearchField(bind(&a.recentFilter))
			filter.Label(tr(searchLabel))
			filter.Placeholder(tr("Filter by name or path"))
			filter.OnSubmit(handler(func() {
				a.syncRecent()
				if a.selectedRecent >= 0 {
					a.openRecent(a.recentRepositories[a.selectedRecent].Path)
				}
			}))
			filter.Style(s.Width(234), s.MaxWidth(s.Percent(100)), s.Height(recentSearchHeight),
				themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize) }), s.Radius(8), a.homeFill(homeSurface))
			// Down chooses among the matching repositories, as it always
			// has; Up leaves the filter for the header's buttons.
			field := recordedInput(filter.Element)
			a.onElementShortcut(field, 0, ui.KeyUp, shortcut("home/filter-up", "Up", tr("Move up out of the filter")), func() {
				a.moveFromStop(field, 0, -1)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), a.homeFill(homeSurface), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border), s.Radius(12), s.Overflow(s.Clip)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(recentHeaderHeight), s.NoShrink(true),
				s.Padding(0, 16+recentListPadding+recentScrollbarGap, 0, 16+recentListPadding), s.Align(s.Center),
				a.homeFill(homeSurfaceHover), s.Gap(8)).Children(func() {
				a.recentSortHeader(columnLabel, true, 0)
				if showTime {
					a.recentSortHeader("Last opened", false, recentTimeWidth)
				}
				ui.Box().Style(s.Width(actionWidth))
			})
			ui.Divider()
			minRowsHeight := 2*rowHeight + recentRowGap + 2*recentListPadding
			ui.Show(live(func() bool { a.syncRecent(); return len(a.visibleRecent) == 0 }), func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(minRowsHeight), a.homeFill(homeBackdrop),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(26)).Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(20), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr(noMatches)).Style(s.FontWeight(s.Bold))
					ui.Text(tr("Try a different name or path.")).Style(s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				list := ui.ScrollView().Label(tr(title)).KeepScrollbars(true).
					Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(minRowsHeight), a.homeFill(homeBackdrop))
				// The chosen row is the list's one stop; for the arrows it
				// stands for the whole list (recentRowView).
				ui.AfterFrame(safeEvent0(func() { a.homeListRect = list.Bounds() }))
				list.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(recentRowGap),
						s.Padding(recentListPadding, recentListPadding+recentScrollbarGap, recentListPadding, recentListPadding)).Children(func() {
						ui.For(live(func() []recentHistoryKey {
							a.syncRecent()
							keys := make([]recentHistoryKey, 0, len(a.visibleRecent))
							for _, i := range a.visibleRecent {
								r := a.recentRepositories[i]
								keys = append(keys, recentKey(r.Path, r.EditorOnly))
							}
							return keys
						}), func(key recentHistoryKey) recentHistoryKey { return key }, func(key recentHistoryKey) {
							a.recentRowView(key, list, rowHeight, showTime, services)
						})
					})
				})
			})
			ui.Divider()
			ui.Row().Style(s.Width(s.Fill), s.Height(recentFooterHeight), s.NoShrink(true), s.Padding(0, 16),
				s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(live(func() string {
					a.syncRecent()
					count := len(a.visibleRecent)
					countLabel := plural
					if count == 1 {
						countLabel = singular
					}
					return trf(countLabel, count)
				})).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), smallText(1), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

func (a *app) recentRowView(key recentHistoryKey, list ui.Element, height float32, showTime bool, services uiServices) {
	window := ui.Current()
	repository := func() recentRepository {
		if i := a.recentIndex(key); i >= 0 {
			return a.recentRepositories[i]
		}
		return recentRepository{Path: key.path, EditorOnly: key.editorOnly}
	}
	selected := func() bool {
		a.syncRecent()
		return a.selectedRecent >= 0 && a.selectedRecent == a.recentIndex(key)
	}
	row := ui.Row().Focusable().Role(ui.RoleButton).Label(trf("Open %s", key.path)).FocusRing(true).
		AccessSelected(live(selected))
	row.Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Align(s.Stretch),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip),
		restyled(func(t *ui.Theme) s.Attr {
			if selected() {
				return s.Background(a.homePanel(t.Accent.Alpha(0.12).Over(t.Surface)))
			}
			return s.Of(s.Background(a.homePanel(t.Surface)), s.Hover(s.Background(a.homePanel(t.SurfaceHover))))
		}))
	// The list is one stop: the chosen repository. Up and Down choose
	// another; Right goes on to its actions, Left back to the page's left side.
	recordedInput(row)
	skipStop(row, func() bool { return !selected() })
	stopArea(row, list)
	var first ui.Element
	own := func() bool { return selected() && row.Focused() }
	a.onKeyShortcut(row, 0, ui.KeyUp, shortcut("home/recent-up", "Up", tr("Choose the repository above")), own,
		func() { a.moveRecentSelectionFrom(-1, true) })
	a.onKeyShortcut(row, 0, ui.KeyDown, shortcut("home/recent-down", "Down", tr("Choose the repository below")), own,
		func() { a.moveRecentSelection(1) })
	a.onKeyShortcut(row, 0, ui.KeyRight, shortcut("home/recent-actions", "Right", tr("Move to the repository's actions")), own,
		func() { a.focusStop(first) })
	a.onKeyShortcut(row, 0, ui.KeyLeft, shortcut("home/recent-left", "Left", tr("Move to the left side of the page")), own,
		func() { a.moveFromStop(row, -1, 0) })
	ui.Watch(live(selected), func(chosen, _ bool) {
		if chosen {
			a.homeRowStop = row
		}
	})
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if !a.revealRecent || !selected() {
			return
		}
		a.revealRecent = false
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		if !window.FocusTakesText() {
			row.Focus()
		}
	})
	row.OnClick(handler(func() {
		if i := a.recentIndex(key); i >= 0 {
			a.selectedRecent = i
		}
		a.openRecent(key.path)
	}))
	row.PopoverMenu(func(m *ui.Menu) { a.recentRowMenu(m, repository(), services) })
	row.Children(func() {
		ui.Box().Style(s.Width(3), restyled(func(t *ui.Theme) s.Attr {
			if selected() {
				return s.Background(t.Accent)
			}
			return s.Background(s.Transparent)
		}))
		ui.DynamicOn(live(repository), func(repo recentRepository) {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Padding(0, 16, 0, 13), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(35), s.Height(35), s.NoShrink(true), s.Radius(9), s.Align(s.Center),
					s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
					ui.Icon(folderIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
				})
				a.recentRowIdentity(repo)
				if showTime {
					ui.Text(live(func() string { return relTime(repo.LastOpened) })).Style(s.Width(recentTimeWidth),
						s.NoShrink(true), s.SingleLine(true), smallText(1), s.TextColor(s.Palette.TextMuted))
				}
				first = a.recentRowActions(repo, row, selected, services)
			})
		})
	})
}

// recentRowIdentity is a row's name, path and branch.
func (a *app) recentRowIdentity(repo recentRepository) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(0, 0, 0, 4)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
			title := ui.Text(repo.displayName()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
			if repo.renamed() {
				title.Tooltip(repo.Path)
			}
			if repo.Pinned {
				ui.Icon(pinIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true)).
					Label(tr("Pinned")).Tooltip(tr("Pinned to the top"))
			}
		})
		ui.Text(repo.Path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(repo.Path)
		identity := strings.TrimSpace(repo.Branch)
		if identity == "(no branch)" {
			identity = ""
		}
		if repo.Worktree {
			if identity == "" {
				identity = strings.TrimSpace(repo.WorktreeName)
			}
			if identity == "" {
				identity = tr("Worktree")
			} else {
				identity = tr("Worktree") + " · " + identity
			}
		}
		if repo.EditorOnly {
			a.noGitBadge()
		}
		if !repo.EditorOnly && identity != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				a.branchBadge(identity, repo.Worktree)
				if ownerPath := strings.TrimSpace(repo.RepositoryPath); repo.Worktree && ownerPath != "" {
					ui.Text(tr("Main worktree")+" · "+repoName(ownerPath)).
						Style(s.MinWidth(0), s.SingleLine(true), smallText(1), s.TextColor(s.Palette.TextMuted)).
						Tooltip(tr("Main worktree") + ": " + ownerPath)
				}
			})
		}
	})
}

// recentRowActions are a row's buttons, and returns the first of them.
func (a *app) recentRowActions(repo recentRepository, row ui.Element, selected func() bool, services uiServices) ui.Element {
	window := ui.Current()
	var first ui.Element
	action := func(label, tooltip string, icon *ui.SVG) ui.Element {
		button := navButtonBase().Label(label).Tooltip(tooltip).
			Style(s.Width(28), s.Height(30), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), homeButtonHover(s.Palette.SurfacePressed))
		button.Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
		})
		// Only the chosen repository's actions are stops. Up and Down on
		// them choose the repository above or below, as on the row.
		skipStop(button, func() bool { return !selected() })
		stopVertical(button, func(dir float32) {
			a.revealRecent = true
			a.moveRecentSelectionFrom(int(dir), true)
		})
		if !first.Valid() {
			first = button
			stopBack(button, row)
		}
		return button
	}
	ui.Row().Style(s.NoShrink(true), s.Align(s.Center)).Children(func() {
		if repo.EditorOnly {
			// A plain folder has none, but keeps the button's place so that
			// every row's columns line up. It is never a keyboard stop.
			none := tr("This folder is not a Git repository, so it has no worktrees")
			button := navButtonBase().Label(tr("Open worktree")+" "+repo.Path).Tooltip(none).Disabled(true).
				Style(s.Width(28), s.Height(30), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.BorderWidth(0))
			button.Children(func() {
				ui.Icon(worktreesIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted.Alpha(0.35)))
			})
		} else {
			// Existing checkouts are one click away from the row, without
			// opening the source repository first or replacing the whole row.
			worktrees := action(tr("Open worktree")+" "+repo.Path, tr("Choose a main or linked worktree to open"), worktreesIcon)
			a.recentWorktreeMenu(window, worktrees, repo.Path)
		}
		editorTooltip := "Open this repository in the editor"
		if repo.EditorOnly {
			editorTooltip = "Open this folder in the editor"
		}
		action(trf("Open %s in editor", repo.Path), tr(editorTooltip), fileCodeIcon).
			OnClick(handler(func() { a.openRecentInEditor(repo.Path) }))
		more := action(tr("More actions")+" "+repo.Path, tr("More actions"), moreIcon).
			PopoverMenuButton(func(m *ui.Menu) { a.recentRowMenu(m, repo, services) },
				ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
		keepStopArrows(more)
	})
	return first
}

// recentWorktreeMenu hangs a repository's worktrees from button. A menu's items
// are made as it opens, so the menu is opened again when the read it started
// ends.
func (a *app) recentWorktreeMenu(window *ui.Context, button ui.Element, source string) {
	open := ui.NewSignal(false)
	rebuilding := false
	state := &a.homeWorktrees
	button.PopoverMenuButton(func(m *ui.Menu) { a.homeWorktreeMenu(m, source) },
		ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}, Open: open})
	keepStopArrows(button)
	ui.Watch(open.Get, func(on, was bool) {
		if was && !on && !rebuilding && state.dropdown && state.source == source {
			state.menuOpen = false
			redraw()
		}
	})
	ui.Watch(live(func() bool {
		return state.dropdown && state.menuOpen && state.source == source && !state.loading
	}), func(done, _ bool) {
		if !done || !open.Peek() {
			return
		}
		rebuilding = true
		open.Set(false)
		window.Post(safeEvent0(func() {
			rebuilding = false
			if state.dropdown && state.menuOpen && state.source == source {
				open.Set(true)
			}
		}))
	})
}

// recentRowMenu is shared by the More button and the row’s context menu.
func (a *app) recentRowMenu(m *ui.Menu, repo recentRepository, services uiServices) {
	m.Item(tr("Open")).OnClick(handler(func() { a.openRecent(repo.Path) }))
	m.Item(tr("Open in editor")).OnClick(handler(func() { a.openRecentInEditor(repo.Path) }))
	if !repo.EditorOnly && a.openTab != nil {
		m.Item(tr("Open in new tab")).OnClick(handler(func() { a.openTab(repo.Path, a.pickerOpenPolicy()) }))
	}
	if !repo.EditorOnly {
		m.Item(tr("Open worktree")).OnClick(handler(func() { a.openHomeWorktrees(repo.Path) }))
	}
	pinLabel := "Pin to top"
	if repo.Pinned {
		pinLabel = "Unpin from top"
	}
	m.Item(tr(pinLabel)).OnClick(handler(func() { a.setRecentPinned(repo.Path, repo.EditorOnly, !repo.Pinned) }))
	m.Item(tr("Copy path")).OnClick(handler(func() { a.notifyCopied(services, "repository path", repo.Path) }))
	m.Item(tr("Rename")).OnClick(handler(func() { a.openRecentRename(repo.Path) }))
	if !repo.EditorOnly {
		m.Item(tr("Git hosting settings")).OnClick(handler(func() { a.openHostingAccessForRepository(repo.Path) }))
	}
	m.Item(tr("Remove from list")).OnClick(handler(func() {
		a.pendingForget = repo.Path
		a.pendingForgetEditorOnly = repo.EditorOnly
	}))
}

// sortVisibleRecent orders the filtered list by the clicked column. The default,
// last opened with the newest first, is the history's own order and is left
// alone; the sort is stable, so ties keep that order.
func (a *app) sortVisibleRecent() {
	repos := a.recentRepositories
	// Pinned cards stay on top in every order; the sort only orders each group.
	defer slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		switch {
		case repos[left].Pinned == repos[right].Pinned:
			return 0
		case repos[left].Pinned:
			return -1
		}
		return 1
	})
	if !a.recentSortByName && !a.recentSortReversed {
		return
	}
	slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		var order int
		if a.recentSortByName {
			order = strings.Compare(strings.ToLower(repos[left].displayName()), strings.ToLower(repos[right].displayName()))
		} else {
			// Newest first.
			order = cmp.Compare(repos[right].LastOpened, repos[left].LastOpened)
		}
		if a.recentSortReversed {
			order = -order
		}
		return order
	})
}

// recentSortHeader is one column title that sorts by itself when clicked: a
// first click picks the column, the next ones flip its direction. The active
// column shows its direction with a sort icon; the other shows one on hover.
// Each column starts in the direction people expect: names from A to Z, and
// times with the newest first.
func (a *app) recentSortHeader(label string, byName bool, width float32) {
	active := func() bool { return a.recentSortByName == byName }
	name := strings.ToLower(tr(label))
	hovered := ui.NewSignal(false)
	button := navButtonBase().Style(s.Padding(2, 0), s.Align(s.Center), s.Justify(s.Start), s.Gap(5),
		s.Background(s.Transparent), s.BorderWidth(0))
	button.Label(trf("Sort by %s", name)).Checked(live(active))
	button.Tooltip(live(func() string {
		switch {
		case active() && !a.recentSortReversed:
			return trf("Sorted by %s. Click to reverse.", name)
		case active():
			return trf("Sorted by %s, reversed. Click to restore.", name)
		}
		return trf("Sort by %s", name)
	}))
	if width > 0 {
		button.Style(s.Width(width))
	} else {
		button.Style(s.Grow(1), s.MinWidth(0))
	}
	button.OnHover(safeEvent(func(in bool) { hovered.Set(in) }))
	button.OnClick(a.on(func() {
		if active() {
			a.recentSortReversed = !a.recentSortReversed
		} else {
			a.recentSortByName, a.recentSortReversed = byName, false
		}
	}))
	button.Children(func() {
		ui.Text(tr(label)).Style(s.SingleLine(true), smallText(1), s.Shrink(1), s.MinWidth(0),
			restyled(func(t *ui.Theme) s.Attr {
				if active() {
					return s.TextColor(t.Text)
				}
				return s.TextColor(t.TextMuted)
			}))
		type glyph struct {
			icon   *ui.SVG
			active bool
		}
		ui.DynamicOn(func() glyph {
			trackUI()
			on, over := active(), hovered.Get()
			if !on && !over {
				return glyph{}
			}
			// Names run A to Z and times newest first, so reversing flips each.
			icon := sortDescendingIcon
			if byName != (on && a.recentSortReversed) {
				icon = sortAscendingIcon
			}
			return glyph{icon, on}
		}, func(g glyph) {
			if g.icon == nil {
				return
			}
			ui.Icon(g.icon).Style(smallText(1), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
				if g.active {
					return s.TextColor(t.Text)
				}
				return s.TextColor(t.TextMuted.Alpha(0.55))
			}))
		})
	})
}

// openRecentInEditor opens the repository in a tab and lands on the Code page,
// where its files and the editor are, instead of on the page the settings pick.
func (a *app) openRecentInEditor(path string) {
	if !a.sectionVisible(sectionCode) {
		a.setSectionVisible(sectionCode, true)
		a.saveSettings()
	}
	a.startSectionOnce = sectionCode + 1
	a.openRecent(path)
}

// recentTimeWidth is the last-opened column's width, in the header and in every
// row, wide enough for its title and the sort icon beside it.
const recentTimeWidth = float32(112)
