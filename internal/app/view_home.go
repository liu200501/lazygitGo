package app

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pickerHeaderHeight         float32 = 60
	pickerFooterHeight         float32 = 32
	pickerHeaderGap            float32 = 10
	pickerContentWidth         float32 = 1200
	pickerPathMaxWidth         float32 = 560
	pickerSplitMinWidth        float32 = 780
	pickerSplitPadding         float32 = 28
	pickerLauncherWidth        float32 = 310
	recentSearchHeight         float32 = 30
	recentComfortableRowHeight float32 = 54
	recentCompactRowHeight     float32 = 36
	recentRowGap               float32 = 2
	recentListPadding          float32 = 6
)

// homeLayout is what the picker's structure depends on; the page is made again
// when one of these changes.
type homeLayout struct {
	anyHistory, hasHistory, wide, split, showTime bool
	// compact is the recent list's view.
	compact bool
	// cleared is for Home with nothing but its background, and scenic for one
	// that has a background to look at.
	cleared, scenic bool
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
	if !a.recentMoreOpen {
		a.visibleRecent = slices.DeleteFunc(a.visibleRecent, func(i int) bool { return a.recentRepositories[i].InMore })
	}
	a.sortVisibleRecent()
	// What is under More comes last, in the same order.
	slices.SortStableFunc(a.visibleRecent, func(left, right int) int {
		l, r := a.recentRepositories[left].InMore, a.recentRepositories[right].InMore
		switch {
		case l == r:
			return 0
		case r:
			return -1
		}
		return 1
	})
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
	if gitReadyOnHome && !a.gitReady.read {
		a.readGitReady(false)
	}
	addWindowKeys(pageKeysRank, func(_ shortcutDefinition, run func()) { run() }, func(bind keyBinder) {
		if a.homeIsCleared() || a.state == stateCloning || a.state == stateLoading || !a.hasRecentHistory() ||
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
			l.anyHistory = len(filterRecentMode(a.recentRepositories, "", nil)) > 0 || a.recentPending()
			l.hasHistory = l.anyHistory && !a.settings.HomeRecentHidden
			l.wide = width >= pickerSplitMinWidth
			l.split = l.hasHistory && !a.pickerStacked && l.wide
			l.showTime = width >= 490
			l.compact = a.recentCompact
			l.scenic = a.homeScenic(window.Theme().Dark)
			l.cleared = l.scenic && a.homeIsCleared()
			return l
		}, func(l homeLayout) {
			if l.cleared {
				// The way back stands where the way here did.
				ui.Row().Style(s.Width(s.Fill), s.Height(pickerHeaderHeight), s.Padding(0, 20), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					// It has no tooltip: one would show over the view, the pointer
					// being there still, and take the first Escape.
					button := quietButton(8).Label(tr("Bring Home back")).OnClick(handler(func() { a.homeCleared = false }))
					button.Children(func() { ui.Icon(clearViewIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Text)) })
				})
				return
			}
			// The viewport the page's content is centred in.
			room := func() float32 {
				return max(window.Size().Get().Height-topInset-pickerHeaderHeight-pickerFooterHeight-2, 0)
			}
			viewport := s.Dynamic(func() s.Attr { return s.MinHeight(room()) })
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				a.pickerHeaderView(l)
				ui.Divider()
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					switch {
					case !l.hasHistory:
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), viewport, s.Padding(24, 20),
							s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							a.pickerLauncher(false, true, topInset)
						})
					case l.split:
						// The two sides start level, and are centred together.
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center),
							viewport, s.Padding(pickerSplitPadding, 20)).Children(func() {
							ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Columns(s.Tracks(s.Fixed(pickerLauncherWidth), s.Fixed(40), s.Fr(1))),
								s.Rows(s.Tracks(s.Fr(1), s.FitContent(), s.Fr(1)))).Children(func() {
								ui.Column().Style(s.ColumnStart(1), s.RowStart(2), s.MinWidth(0)).Children(func() {
									a.pickerLauncher(true, false, topInset)
								})
								// What the list is centred by: its height at rest, not
								// the one it has now.
								ui.Box().PassThrough(true).Style(s.ColumnStart(3), s.RowStart(2), s.Dynamic(func() s.Attr {
									least, rest := a.recentRestingHeights(false)
									return s.Height(max(min(rest, room()-2*pickerSplitPadding), least))
								}))
								a.recentPlace(true, l.showTime, s.ColumnStart(3), s.RowStart(2), s.RowSpan(2))
							})
						})
					default:
						ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.MaxWidth(pickerContentWidth), s.AlignSelf(s.Center),
							viewport, s.Padding(26, 30, 24)).Children(func() {
							// The list takes the room it has rows for at rest, and what is
							// left goes above and below, half and half. Unfolded, it goes
							// on into the half below.
							ui.Box().Style(s.Width(s.Fill), s.Grow(1), s.Columns(s.Tracks(s.Fr(1))), s.Dynamic(func() s.Attr {
								least, rest := a.recentRestingHeights(!l.showTime)
								return s.Rows(s.Tracks(s.Fr(1), s.FitContent(), s.Fixed(28), s.Fr(1000).Min(least).Max(rest), s.Fr(1)))
							})).Children(func() {
								ui.Column().Style(s.ColumnStart(1), s.RowStart(2), s.MinWidth(0)).Children(func() {
									a.pickerLauncher(false, false, topInset)
								})
								a.recentPlace(false, l.showTime, s.ColumnStart(1), s.RowStart(4), s.RowSpan(2))
							})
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
// first one leaves the list for the filter and the options above it; from a
// field the keys only walk the list.
func (a *app) moveRecentSelectionFrom(delta int, fromRow bool) {
	a.syncRecent()
	if len(a.visibleRecent) == 0 {
		return
	}
	current := slices.Index(a.visibleRecent, a.selectedRecent)
	if fromRow && current <= 0 && delta < 0 && a.homeRowStop.Valid() {
		// Up from the first repository goes on to the filter and the options.
		a.moveFromStop(a.homeRowStop, 0, -1)
		return
	}
	next := min(max(current+delta, 0), len(a.visibleRecent)-1)
	if !fromRow && !a.recentMarked && a.recentFilter == "" {
		next = 0 // no row is marked yet, so the first key marks the first one
	}
	a.selectedRecent = a.visibleRecent[next]
	a.revealRecent = true
	a.recentMarked = true
}

// homeFill is a launcher panel's background, thinned over a Home image or an effect.
func (a *app) homeFill(color func(theme *ui.Theme) s.Color) s.Attr {
	return restyled(func(t *ui.Theme) s.Attr { return s.Background(a.homePanel(t, color(t))) })
}

// The Home page's layers are derived from the theme rather than taken from
// its tokens as they are: most themes put the page, panel and border within a
// few percent of each other, which reads as one flat slab on Home, where
// panels sit inside panels. Each layer is nudged toward the text colour until
// it stands clear of the one beneath it, so every theme gets the same depth.
func homeLift(base, under s.Color, text s.Color, ratio float64) s.Color {
	out := base
	for step := 0; step <= 24; step++ {
		out = base.Mix(text, float32(step)*0.01)
		if lighter, darker := colorBrightness(out), colorBrightness(under); math.Max(lighter, darker)+0.05 >= ratio*(math.Min(lighter, darker)+0.05) {
			break
		}
	}
	return out
}

func homeSurface(t *ui.Theme) s.Color  { return homeLift(t.Surface, t.Background, t.Text, 1.16) }
func homeBackdrop(t *ui.Theme) s.Color { return t.Background }

// homeEdge is a panel's outline, kept visible against the panel in any theme.
func homeEdge() s.Attr {
	return themed(func(t *ui.Theme) s.Attr {
		return s.BorderColor(homeLift(t.Border, homeSurface(t), t.Text, 1.5))
	})
}

// homeButtonHover is a borderless button's face under the pointer.
func homeButtonHover(color s.Color) s.Attr {
	return s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(color)))
}

// homeScenic reports whether Home has a picture or an effect behind it.
func (a *app) homeScenic(dark bool) bool { return a.homePictureShows() || backdropShows(dark) }

// homeIsCleared reports whether only that is wanted on screen. What went wrong
// with an open is told all the same.
func (a *app) homeIsCleared() bool { return a.homeCleared && a.state == stateEmpty }

func (a *app) pickerHeaderView(l homeLayout) {
	anyHistory, hasHistory, wide, split := l.anyHistory, l.hasHistory, l.wide, l.split
	header := ui.Row().Style(s.Width(s.Fill), s.Height(pickerHeaderHeight), s.NoShrink(true), s.Padding(0, 20),
		s.Align(s.Center), s.Gap(pickerHeaderGap))
	// The header is the page's toolbar: Up with nothing above straight on
	// goes to its buttons, as on a repository's pages (toolbarAbove).
	a.keyboardPaneRing("toolbar", header, false)
	header.Children(func() {
		// The Home tab right above has the app's icon, so the name stands alone.
		ui.Text(appName).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		// With the recent list hidden there is nothing to lay out.
		ui.Show(live(func() bool { return !a.settings.HomeRecentHidden }), func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Padding(2), a.homeFill(homeBackdrop),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(7)).Children(func() {
				a.pickerLayoutButton("Side-by-side layout", splitIcon, false, hasHistory && wide, split)
				a.pickerLayoutButton("Stacked layout", splitBelowIcon, true, hasHistory, !split && hasHistory)
			})
		})
		if anyHistory {
			a.recentToggleButton()
		}
		flatIconButton("Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon, 16, 8, nil, a.openKeybindings)
		// An element joins its parent where it is made, so the theme button is
		// made after the one it follows. Its icon takes the full text color like
		// its neighbours': a muted one reads as disabled.
		theme := navButtonBase().Style(iconButtonSize(), cornerRadius(6), s.TextColor(s.Palette.Text),
			s.Hover(s.Background(s.Palette.SurfaceHover)), iconFrame(), classicBevel(true))
		a.themeMenuButton(theme)
		flatIconButton("Settings", "Settings (Ctrl+,)", settingsIcon, 16, 8, nil, a.openSettings)
		if l.scenic {
			flatIconButton("Show only the background", "Show only the background", clearViewIcon, 16, 8, nil, func() { a.homeCleared = true })
		}
	})
}

// recentToggleButton shows or hides the recent list, so a Home image can be
// seen whole. The choice is a saved setting, also offered in Behavior.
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
		Style(s.Width(24), s.Height(22), cornerRadius(5), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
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
	withBackdrop(ui.Row().Style(s.Width(s.Fill), s.Height(pickerFooterHeight), s.NoShrink(true), s.Padding(0, 20),
		s.Align(s.Center), s.Gap(10)), noteBackdropStep).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Start), s.Gap(4)).Children(func() {
			navButtonBase().Key("whats-new-link").Label(tr("What's new")).Tooltip(tr("Recent features worth a try")).
				Style(quiet, s.Padding(0, 7), s.Gap(6)).Children(func() {
				ui.Icon(sparkIcon).Style(s.FontSize(13))
				ui.Text(tr("What's new")).Style(s.FontSize(11), s.SingleLine(true))
			}).OnClick(handler(a.openWhatsNew))
			// At the foot, not in the launcher: a row there makes the page scroll.
			navButtonBase().Label(tr("Pull request inbox")).Tooltip(tr("Open requests from all your repositories")).
				Style(quiet, s.Padding(0, 7), s.Gap(6)).Children(func() {
				ui.Icon(inboxIcon).Style(s.FontSize(13))
				ui.Text(tr("Pull request inbox")).Style(s.FontSize(11), s.SingleLine(true))
			}).OnClick(handler(a.openRequestInbox))
		})
		navButtonBase().Label(tr("Keyboard shortcuts")).Style(quiet, s.Padding(0, 6), s.Gap(7)).Children(func() {
			ui.Icon(keyboardIcon).Style(s.FontSize(12))
			pickerKeyHint("F1")
			ui.Text(tr("Keyboard shortcuts")).Style(s.FontSize(11), s.SingleLine(true))
		}).OnClick(handler(a.openKeybindings))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End), s.Align(s.Center), s.Gap(10)).Children(func() {
			a.gitReadyChip()
			hint := ui.Text("lazygitgo <path>").Style(s.FontSize(11), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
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
		tip.Style(s.Padding(10, 12), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }),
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
					for _, command := range terminalExamples() {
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

// terminalExamples are the command lines the terminal card shows.
func terminalExamples() []string {
	examples := []string{"lazygitgo .", "lazygitgo ~/work/project", "lazygitgo ssh://user@host/path",
		"lazygitgo docker://container/path", "lazygitgo podman://container/path"}
	if runtime.GOOS == "windows" {
		examples = append(examples, "lazygitgo wsl://Ubuntu/home/me/project")
	}
	return examples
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
// over its still line, once every 1.2 seconds. Where the system asks for less
// motion, the arrow keeps still.
func bobbingDownloadIcon(size float32, color s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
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
		arrow.MoveTo(at(8, 2.5+dy)).LineTo(at(8, 10.5+dy))
		arrow.MoveTo(at(4.8, 7.3+dy)).LineTo(at(8, 10.5+dy)).LineTo(at(11.2, 7.3+dy))
		p.StrokePath(&arrow, width, color)
		var bar ui.Path
		bar.MoveTo(at(3, 13.5)).LineTo(at(13, 13.5))
		p.StrokePath(&bar, width, color)
	}))
}

func (a *app) pickerLauncher(split, empty bool, topInset float32) {
	// The launcher and the recent list are read one after the other by the
	// keys, however their lines meet side by side.
	launcher := recordGroup(ui.Column().Key("workspace-launcher")).Style(s.Gap(22), s.Width(s.Fill))
	align := s.Center
	titleSize := float32(28)
	switch {
	case split:
		launcher.Style(s.Width(pickerLauncherWidth), s.NoShrink(true), s.AlignSelf(s.Start), s.Padding(6, 0, 0), s.Gap(25))
		align = s.Start
	case empty:
		launcher.Style(s.MaxWidth(650))
		titleSize = 32
	}
	launcher.Children(func() {
		ui.Column().Style(s.Align(align), s.Gap(8)).Children(func() {
			// Side by side, the column is narrow: the greeting, the name under it
			// and what to do make three lines. Across the page they are two: the
			// greeting and the name share a line. A long name is cut with an
			// ellipsis; the greeting never is.
			name := func() string { return homeUserName(func() { a.update(redraw) }) }
			greeting := func() string { return homeGreeting(time.Now()) }
			named := live(func() bool { return name() != "" })
			if split {
				ui.Text(live(func() string {
					if name() == "" {
						return tr("Repository")
					}
					return greeting()
				})).Style(s.SingleLine(true), s.MinWidth(0), s.Dynamic(func() s.Attr {
					if name() == "" {
						return s.Of(s.FontSize(titleSize), s.FontWeight(s.Bold))
					}
					return s.Of(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
				}))
				ui.Show(named, func() {
					ui.Text(live(name)).Style(s.FontSize(titleSize), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0),
						s.MaxWidth(s.Percent(100)), s.TextColor(s.Palette.Accent)).TooltipTruncated()
				})
			} else {
				ui.Row().Style(s.Align(s.Baseline), s.Gap(titleSize/4), s.MinWidth(0), s.MaxWidth(s.Percent(100))).Children(func() {
					// The greeting is light and the name semibold, so this reads as a
					// welcome, not as a heading beside the list's bold one.
					ui.Show(live(func() bool { return name() == "" }), func() {
						ui.Text(tr("Repository")).Style(s.FontSize(titleSize), s.FontWeight(s.Bold), s.SingleLine(true))
					})
					ui.Show(named, func() {
						ui.Text(live(greeting)).Style(s.FontSize(titleSize), s.SingleLine(true), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
						ui.Text(live(name)).Style(s.FontSize(titleSize), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0),
							s.TextColor(s.Palette.Accent)).TooltipTruncated()
					})
				})
			}
			ui.Text(tr("Ready when you are.")).
				Style(s.FontSize(14), s.TextAlign(align), s.TextColor(s.Palette.TextMuted))
		})
		// Across the page the field would run far past any path.
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(pickerPathMaxWidth), s.AlignSelf(s.Center), s.Gap(22)).Children(func() {
			a.pickerPathView()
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
		})
		if split {
			ui.Divider()
		}
		// What is missing comes before what is new.
		ui.DynamicOn(live(a.showGitReadyCard), func(shown bool) {
			if shown {
				a.gitReadyCard(split)
			}
		})
		a.pickerActionsView(split)
		ui.DynamicOn(live(a.showGitReadyCard), func(shown bool) {
			if !shown {
				a.whatsNewCard(split, topInset)
			}
		})
	})
}

func (a *app) pickerPathView() {
	ui.Row().Key("workspace-path-field").Style(s.Width(s.Fill), s.Height(44), s.NoShrink(true), s.Padding(0, 5, 0, 13),
		s.Align(s.Center), s.Gap(10), a.homeFill(homeSurface),
		s.BorderWidth(1), homeEdge(), cornerRadius(8), classicBevel(false)).Children(func() {
		ui.DynamicOn(live(func() *ui.SVG { return addressIcon(a.path) }), func(icon *ui.SVG) {
			// A folder is what the button at the other end shows already.
			if icon != folderIcon {
				ui.Icon(icon).Style(s.FontSize(16), s.NoShrink(true), s.TextColor(s.Palette.Accent))
			}
		})
		input := ui.TextInputBase(bind(&a.path))
		input.Label(tr("Folder path"))
		input.Placeholder(tr("Folder, Git URL or ssh://")).AutoFocus()
		input.OnPaste(safeEventBool(func(text string) bool {
			address, ok := gitAddress(text)
			return ok && a.openCloneFormFor(address)
		}))
		input.OnSubmit(handler(a.openFromPicker))
		input.Style(s.Grow(1), s.MinWidth(0), s.Height(38))
		a.pickerPathFocus = recordedInput(input.Element)
		// The two ends of the field are as close as its own edge.
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			a.pickerCloneButton()
			a.pickerBrowseButton()
		})
	})
}

// pickerCloneButton is the way to a repository that is not on this computer yet.
func (a *app) pickerCloneButton() {
	navButtonBase().Key("workspace-clone").Label(tr("Clone repository")).Tooltip(tr("Clone a remote repository")).
		Style(homeButtonHover(s.Palette.SurfaceHover), s.BorderWidth(0), s.Height(34), s.NoShrink(true), cornerRadius(5),
			s.Align(s.Center), s.Justify(s.Center), s.Width(34), s.Padding(0)).
		Children(func() {
			ui.Icon(downloadIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		}).OnClick(handler(a.openCloneForm))
}

// pickerBrowseButton is the end of the path field: it picks the folder the
// field would otherwise have typed into it. Its icon leaves the room to the path.
func (a *app) pickerBrowseButton() {
	navButtonBase().Key("workspace-browse").Label(tr("Browse folder")).
		Tooltip(tr("Choose a folder — it opens once you pick it")).
		Style(themed(func(t *ui.Theme) s.Attr {
			fill, hover := float32(0.12), float32(0.22)
			if t.Dark {
				fill, hover = 0.24, 0.36
			}
			return s.Of(s.Background(t.Accent.Alpha(fill)), s.Hover(s.Background(t.Accent.Alpha(hover))))
		}), s.BorderWidth(0), s.Height(34), s.NoShrink(true), cornerRadius(5), classicBevel(true),
			s.Align(s.Center), s.Justify(s.Center), s.Width(34), s.Padding(0)).
		Children(func() {
			ui.Icon(folderOpenIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		}).OnClick(handler(a.browse))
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
		ui.Show(live(func() bool { return a.openWorkbenchTab != nil }), func() {
			pickerAction("Workbench", "Find worktrees and branches across your repositories", workbenchIcon, split, func() { a.openWorkbenchTab() })
		})
		pickerAction("SSH or Docker", "Connect to a remote workspace", remotesIcon, split, a.openRemotePicker)
		ui.Show(live(func() bool { return a.openTerminalsPage != nil }), func() {
			pickerAction("Terminals", "See and manage the terminals of every repository", terminalIcon, split, func() { a.openTerminalsPage() }, a.terminalsRunning).
				PopoverMenu(safeEvent(a.homeTerminalsMenu))
		})
	})
}

// pickerAction is one button of the picker's actions. A count shows once it is
// not zero.
func pickerAction(label, description string, icon *ui.SVG, split bool, run func(), count ...func() int) ui.Element {
	button := navButtonBase().Key(label).Label(tr(label)).Tooltip(tr(description)).
		Style(homeButtonHover(s.Palette.SurfaceHover), s.Align(s.Center), s.Padding(0, 12), s.Gap(12), cornerRadius(8))
	if split {
		button.Style(s.Width(s.Fill), s.Height(50))
	} else {
		// The frame, face and bevel come from the theme, as on Browse folder, so a
		// classic theme gets its raised buttons and a flat one stays flat.
		button.Style(s.Height(38), s.BorderWidth(1), s.BorderColor(s.Palette.Border), classicFrame(), classicBevel(true),
			s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(16), s.TextColor(s.Palette.Accent))
		if split {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
				ui.Text(tr(description)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			pickerCount(count)
			ui.Icon(chevronRightIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.Text(tr(label)).Style(s.FontSize(14), s.SingleLine(true))
			pickerCount(count)
		}
	}).OnClick(handler(run))
	return button
}

// homeTerminalsMenu is the menu of Home's way to the terminals.
func (a *app) homeTerminalsMenu(m *ui.Menu) {
	m.Item(tr("Open Terminals")).OnClick(handler(func() { a.openTerminalsPage() }))
	m.Separator()
	m.Item(tr("End all terminals")).Danger().Disabled(a.terminalsRunning() == 0).OnClick(handler(a.requestEndAllTerminals))
}

func pickerCount(count []func() int) {
	if len(count) == 0 || count[0] == nil {
		return
	}
	ui.Show(liveBool(func() bool { return count[0]() > 0 }), func() {
		pillBadge(live(func() string { return strconvCount(count[0]()) }))
	})
}

// recentIndex is where the repository is in the history, -1 if it left.
func (a *app) recentIndex(key recentHistoryKey) int {
	return slices.IndexFunc(a.recentRepositories, func(r recentRepository) bool {
		return recentKey(r.Path, r.EditorOnly) == key
	})
}

// recentRowActions are a row's buttons, and returns the first of them.
func (a *app) recentRowActions(repo recentRepository, row ui.Element, selected func() bool, menu func(m *ui.Menu)) ui.Element {
	window := ui.Current()
	var first ui.Element
	action := func(label, tooltip string, icon *ui.SVG, grey ...func() bool) ui.Element {
		button := navButtonBase().Label(label).Tooltip(tooltip).
			Style(s.Width(28), s.Height(30), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), homeButtonHover(s.Palette.SurfacePressed))
		button.Children(func() {
			ui.Icon(icon).Style(s.FontSize(16), restyled(func(t *ui.Theme) s.Attr {
				if len(grey) > 0 && grey[0]() {
					return s.TextColor(t.TextMuted.Alpha(0.35))
				}
				return s.TextColor(t.Text)
			}))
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
			gone := func() bool { return a.recentFolderGone(repo.Path) }
			none := func() bool { return gone() || a.recentNoWorktrees[cleanRecentPath(repo.Path)] }
			worktrees := action(tr("Open worktree")+" "+repo.Path, "", worktreesIcon, none).
				Tooltip(live(func() string {
					if gone() {
						return tr("Repository folder no longer exists")
					}
					if none() {
						return tr("No linked worktrees")
					}
					return tr("Choose a main or linked worktree to open")
				})).
				Disabled(liveBool(func() bool {
					// Not under the menu that has just found there are none.
					state := &a.homeWorktrees
					return gone() || none() && !(state.dropdown && state.menuOpen && state.source == repo.Path)
				}))
			a.recentWorktreeMenu(window, worktrees, repo.Path)
		}
		editorTooltip := "Open in built-in editor"
		gone := func() bool { return a.recentFolderGone(repo.Path) }
		action(trf("Open %s in editor", repo.Path), "", fileCodeIcon, gone).
			Tooltip(live(func() string {
				if gone() {
					return tr("Repository folder no longer exists")
				}
				return tr(editorTooltip)
			})).Disabled(liveBool(gone)).
			OnClick(handler(func() { a.openRecentInEditor(repo.Path) }))
		more := action(tr("More actions")+" "+repo.Path, tr("More actions"), moreIcon).
			PopoverMenuButton(safeEvent(menu),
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
	button.PopoverMenuButton(safeEvent(func(m *ui.Menu) { a.homeWorktreeMenu(m, source) }),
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
func (a *app) recentRowMenu(m *ui.Menu, repo recentRepository, tabColor func(), services uiServices) {
	m.Item(tr("Open")).OnClick(handler(func() { a.openRecent(repo.Path) }))
	m.Item(tr("Open in built-in editor")).OnClick(handler(func() { a.openRecentInEditor(repo.Path) }))
	// An SSH repository's folder is not on this computer, so no editor
	// installed here can open it.
	_, remote := canonicalRemoteReference(repo.Path)
	m.Submenu(tr("Open in editor"), func(sub *ui.Menu) {
		a.externalEditorItems(sub, func(command string) {
			if localFolderMissing(repo.Path) != nil {
				a.notify("error", tr("Could not open the editor"), tr("Repository folder no longer exists"))
				return
			}
			a.launchEditorCommand(command, repo.Path, 0)
		})
	}).Disabled(remote)
	if !repo.EditorOnly && a.openTab != nil {
		m.Item(tr("Open in new tab")).OnClick(handler(func() {
			a.recentMoreOpen = false
			a.openTab(repo.Path, a.pickerOpenPolicy())
		}))
	}
	if !repo.EditorOnly {
		m.Item(tr("Open worktree")).OnClick(handler(func() { a.openHomeWorktrees(repo.Path) }))
	}
	pinLabel := "Pin to top"
	if repo.Pinned {
		pinLabel = "Unpin from top"
	}
	m.Item(tr(pinLabel)).OnClick(handler(func() { a.setRecentPinned(repo.Path, repo.EditorOnly, !repo.Pinned) }))
	moreLabel := "Move to More"
	if repo.InMore {
		moreLabel = "Move back to the list"
	}
	m.Item(tr(moreLabel)).OnClick(handler(func() { a.moveRecentToMore([]string{repo.Path}, !repo.InMore) }))
	m.Item(tr("Copy path")).OnClick(handler(func() { a.notifyCopied(services, "repository path", repo.Path) }))
	m.Item(tr("Rename")).OnClick(handler(func() { a.openRecentRename(repo.Path) }))
	if !repo.EditorOnly {
		m.Item(tr("Tab color")).OnClick(handler(tabColor))
		m.Item(tr("Git setup")).OnClick(handler(func() { a.openHostingAccessForRepository(repo.Path) }))
	}
	m.Item(tr("Remove from list")).OnClick(handler(func() {
		a.pendingForget = repo.Path
		a.pendingForgetEditorOnly = repo.EditorOnly
	}))
}

// sortVisibleRecent orders the filtered list as its options say. The default,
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
	// The compact view's groups need the times in order.
	if !a.recentSortByName && !a.recentSortReversed && !a.recentCompact {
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
