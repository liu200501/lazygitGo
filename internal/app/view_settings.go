package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingsPageAppearance = iota
	settingsPageTypography
	settingsPageBehavior
	settingsPageEditor
	settingsPageWorkspace
	settingsPageCommands
	settingsPageUpdates
	settingsPageSSHProfiles
	settingsPageCodeEditor
	settingsPageLSP
	settingsPageCache
	settingsPageNetwork
	settingsPageTerminal
)

func (a *app) openSettings() {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	a.settingsUI.open = true
	if a.settingsUI.page == settingsPageNetwork {
		a.beginNetworkSettings()
	}
}

// openSettingsSection opens settings on a specific page, used by the
// commands menu's way into the custom command editor.
func (a *app) openSettingsSection(page int) {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	if page != a.settingsUI.page {
		a.stopEditorShortcutRecording()
	}
	a.settingsUI.page = page
	a.settingsUI.searchQuery = ""
	a.settingsUI.revealShortcuts = page == settingsPageCodeEditor
	a.settingsUI.open = true
	if page == settingsPageNetwork {
		a.beginNetworkSettings()
	}
}

// themeButton is the header's theme control. Its icon shows the appearance in
// use — a sun on a light theme, a moon on a dark one — and a click opens the
// list of themes to choose from, with the current one marked.
func (a *app) themeButton() {
	a.themeMenuButton(compactIconButton(navButton("")))
}

func (a *app) themeMenuButton(button ui.Element) {
	window := ui.Current()
	button.Label(tr("Theme")).
		Tooltip(live(func() string { return trf("Choose a theme (currently %s)", a.settings.Theme) }))
	button.Children(func() {
		ui.DynamicOn(func() bool { return window.Theme().Dark }, func(dark bool) {
			icon := sunIcon
			if dark {
				icon = moonIcon
			}
			ui.Icon(icon).Style(s.FontSize(14))
		})
	})
	button.PopoverMenuButton(a.themeMenuItems)
	keepStopArrows(button)
}

// themeMenuItems writes the theme catalog into a menu, marking the chosen
// theme, and applies a pick. The picker's theme button and the workspace
// header's share it, so both list the same themes.
func (a *app) themeMenuItems(m *ui.Menu) {
	choose := func(name string) func() {
		return handler(func() {
			a.settings.Theme = name
			a.saveSettings()
		})
	}
	// Not a radio item: a radio mark reserves a wide column that the group
	// entries below cannot use. The active entry carries the same small dot.
	system := m.Item(tr("System")).OnClick(safeEvent0(choose("System")))
	if a.settings.Theme == "System" {
		system.Icon(activeGroupDot())
	}
	m.Separator()
	light, dark := themeNamesByBrightness()
	custom := make([]string, 0, len(a.settings.CustomThemes))
	for _, t := range a.settings.CustomThemes {
		custom = append(custom, t.Name)
	}
	groups := []struct {
		label  string
		names  []string
		prefix string
	}{{"Light themes", light, ""}, {"Dark themes", dark, ""}, {"Custom themes", custom, customThemePrefix}}
	for _, group := range groups {
		if len(group.names) == 0 {
			continue
		}
		// The group that holds the active theme carries a dot, since the
		// submenu hides which entry is chosen.
		holdsActive := slices.Contains(group.names, strings.TrimPrefix(a.settings.Theme, group.prefix)) &&
			isCustomThemeValue(a.settings.Theme) == (group.prefix != "")
		item := m.Submenu(tr(group.label), func(sub *ui.Menu) {
			for _, name := range group.names {
				value := group.prefix + name
				item := sub.Item(name).Radio(a.settings.Theme == value).OnClick(safeEvent0(choose(value)))
				if group.prefix != "" {
					// A saved theme carries its own delete button at the right
					// of its name; the button takes its press, so choosing the
					// row still applies the theme.
					item.ID(value).Content(func(ui.MenuItemContent) {
						ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(name).Style(s.Grow(1), s.SingleLine(true))
							button := ui.ButtonBase().Style(s.Padding(3), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).
								Label(trf("Delete %s", name)).Tooltip(tr("Delete this custom theme"))
							button.OnClick(handler(func() { a.confirmDeleteCustomTheme(name) }))
							button.Children(func() {
								ui.Icon(trashIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							})
						})
					})
				}
			}
		})
		if holdsActive {
			item.Icon(activeGroupDot())
		}
	}
	m.Separator()
	m.Item(tr("Customize theme")).OnClick(handler(a.openThemeEditor))
}

// themeNamesByBrightness splits the built-in palettes, in menu order, into
// those with a light page and those with a dark one. System is left out: it
// follows the desktop and has its own entry.
func themeNamesByBrightness() (light, dark []string) {
	for _, name := range themeNames {
		if name == "System" {
			continue
		}
		if themeChoices[name].build().Dark {
			dark = append(dark, name)
		} else {
			light = append(light, name)
		}
	}
	return light, dark
}

func (a *app) closeSettings() {
	a.stopEditorShortcutRecording()
	a.cacheRepositories.close()
	a.settingsUI.close()
	a.settingsUI.terminalFontFeaturesEditing = false
	a.closeTerminalPreview()
	a.closeSSHProfileForm()
	a.saveSettings()
}

// settingsModal is the preferences dialog: it sits over whatever page is
// showing, applies every change to the next frame, and stores it at once.
func (a *app) settingsModal() {
	// The theme editor, like cache management, is a child modal: Settings
	// gives way to it and does not compete for input.
	modalOverlay(func() bool {
		return a.settingsUI.open && !a.settingsUI.themeEditorOpen && !a.cacheRepositories.open
	}, a.settingsDialog)
	a.cacheRepositoriesModal()
}

func (a *app) settingsDialog() {
	window := ui.Current()
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	// Help belongs to the workspace underneath Settings. Opening it here
	// closes Settings first so two modal overlays never compete for input.
	a.helpOverlayShortcuts(back, "settings/modal-current-shortcuts", "settings/modal-all-shortcuts",
		func() bool {
			return a.confirm == nil && !window.FocusTakesText() && a.code.shortcutRecording == ""
		},
		func(open func()) {
			a.closeSettings()
			open()
		})
	// Confirmation and host-key prompts are child overlays. While either is
	// present, Settings must not interpret its click or Escape as an outside
	// dismissal of the parent dialog as well.
	covered := func() bool { return a.confirm != nil || a.ssh.hostKeyPrompt != nil || a.showSafetyJournalWarning }
	dismiss := func() {
		if a.code.shortcutRecording != "" {
			a.stopEditorShortcutRecording()
		} else {
			a.closeSettings()
		}
	}
	escape := shortcut("settings/modal-close", "Escape", tr("Close settings"))
	back.DescribeShortcut(ui.ShortcutDescriptor{ID: escape.id, Label: escape.label, AlreadyRecorded: true}, 0, ui.KeyEscape)
	back.OverlayShortcut(0, ui.KeyEscape, handler(func() {
		if !covered() {
			a.invokeShortcut(escape, shortcutCallback(dismiss))
		}
	}))
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Settings")).
			Style(s.Width(960), s.Height(660), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)),
				s.Padding(22), s.Gap(18), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 10) }),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}), s.Overflow(s.Clip))
		panel.OnPressOutside(handler(func() {
			if !covered() {
				dismiss()
			}
		}))
		panel.Children(func() {
			a.settingsHeader()
			a.settingsBody()
			ui.Divider()
			a.settingsFooter()
		})
	})
}

// helpOverlayShortcuts keeps the shortcut-list keys working inside a modal,
// which holds the window's own back. when is asked as a key is pressed, and
// run is given the list the key opens.
func (a *app) helpOverlayShortcuts(back ui.Element, currentID, allID string, when func() bool, run func(open func())) {
	bind := func(action, id, label string, open func()) {
		for _, b := range a.keysOf(action) {
			def := shortcut(id, boundKeyLabel(b), tr(label))
			back.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, b.mods, b.key)
			back.OverlayShortcut(b.mods, b.key, handler(func() {
				if when() {
					a.invokeShortcut(def, shortcutCallback(func() { run(open) }))
				}
			}))
		}
	}
	bind("global/shortcuts-page", currentID, "Show shortcuts for the current page", a.openCurrentKeybindings)
	bind("global/shortcuts-all", allID, "Open the complete shortcut list", a.openKeybindings)
}

func (a *app) settingsHeader() {
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		settingsBadge(settingsIcon, 38, 19, 4, 0.12)
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Settings")).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(tr("Make lazygitGo look and work the way you do")).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		a.settingsSearchInput()
		iconButton("Close settings", "Escape", closeIcon, nil, a.closeSettings)
	})
}

// settingsBadge is the tinted square behind a heading's icon.
func settingsBadge(icon *ui.SVG, size, glyph, round, tint float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(tint)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + round) })).Children(func() {
		ui.Icon(icon).Style(s.FontSize(glyph), s.TextColor(s.Palette.Accent))
	})
}

// settingsCard is the bordered ground of a group of settings.
func settingsCard(face, round float32) s.Attr {
	return s.Of(s.Background(s.Palette.Surface.Alpha(face)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + round) }))
}

// settingsNote is a muted line of explanation.
func settingsNote(text string, delta float32) ui.Element {
	return ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), smallText(delta))
}

// settingsRefusable is bindFunc for a switch whose change may be declined or
// asked about first: the switch goes back to what the state says.
func settingsRefusable(get func() bool, set func(bool)) *ui.Signal[bool] {
	signal := ui.NewSignal(ui.Untrack(get))
	ui.Watch(func() bool { trackUI(); return get() }, func(v, _ bool) { signal.Set(v) })
	ui.Watch(signal.Get, func(v, _ bool) {
		if get() != v {
			set(v)
			redraw()
			signal.Set(get())
		}
	})
	return signal
}

// settingsOptionButton is one of a row of choices: the chosen one takes the
// look of a primary button.
func settingsOptionButton(label string, chosen func() bool) ui.Element {
	return navButton(label).Style(restyled(func(t *ui.Theme) s.Attr {
		if !chosen() {
			return s.Attr{}
		}
		return s.Of(s.Background(t.Accent), s.TextColor(t.AccentText), s.BorderColor(t.Accent),
			s.Hover(s.Background(t.AccentHover)), s.Pressed(s.Background(t.AccentPressed)))
	}))
}

// settingsGroup titles a block of related settings.
func settingsGroup(icon *ui.SVG, title, hint string, actions ...func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(0, 0, 5)).Children(func() {
		settingsBadge(icon, 30, 15, 2, 0.1)
		ui.Column().Style(s.Gap(2)).Children(func() {
			revealSetting(ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold)), title)
			if hint != "" {
				settingsNote(tr(hint), 1)
			}
		})
		if len(actions) > 0 {
			ui.Spacer()
			for _, action := range actions {
				action()
			}
		}
	})
}

// settingsBody is a small master/detail dialog: one stable category rail and
// one focused page. It replaces the old all-sections scroll, where controls
// became hard to scan and the footer disappeared below a long form.
func (a *app) settingsBody() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.DynamicOn(live(func() bool { return strings.TrimSpace(a.settingsUI.searchQuery) != "" }), func(searching bool) {
			if searching {
				a.settingsSearchResults()
				return
			}
			a.settingsPages()
		})
	})
}

func (a *app) settingsPages() {
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
		ui.Column().Style(s.Width(158), s.NoShrink(true), s.Gap(4), s.Padding(7),
			s.Background(s.Palette.Surface.Alpha(0.55)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 6) })).Children(func() {
			ui.Text(tr("PREFERENCES")).Style(smallText(3), s.FontWeight(s.Bold),
				s.TextColor(s.Palette.TextMuted), s.Padding(4, 8, 9))
			a.settingsPageButton(settingsPageAppearance, themeIcon, "Appearance")
			a.settingsPageButton(settingsPageTypography, fontIcon, "Typography")
			a.settingsPageButton(settingsPageBehavior, commitIcon, "Behavior")
			a.settingsPageButton(settingsPageEditor, fileCodeIcon, "Editor")
			a.settingsPageButton(settingsPageLSP, terminalIcon, "LSP")
			a.settingsPageButton(settingsPageWorkspace, worktreesIcon, "Workspace")
			a.settingsPageButton(settingsPageTerminal, terminalIcon, "Terminal (Kero)")
			a.settingsPageButton(settingsPageCache, trashIcon, "Cache")
			a.settingsPageButton(settingsPageNetwork, plugIcon, "Network")
			a.settingsPageButton(settingsPageCommands, commandIcon, "Commands")
			a.settingsPageButton(settingsPageSSHProfiles, remotesIcon, "SSH profiles")
			a.settingsPageButton(settingsPageUpdates, updateIcon, "Updates")
		})
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		ui.DynamicOn(live(func() int { return a.settingsUI.page }), func(page int) {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(0), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(3, 8, 12, 4), s.NoShrink(true)).Children(func() {
					a.settingsPage(page)
				})
			})
		})
	})
}

func (a *app) settingsPage(page int) {
	switch page {
	case settingsPageTypography:
		a.typographySettings()
	case settingsPageBehavior:
		a.behaviorSettings()
	case settingsPageEditor, settingsPageCodeEditor:
		a.codeEditorSettings()
	case settingsPageLSP:
		settingsSection(a.languageServerCatalog)
	case settingsPageWorkspace:
		a.workspaceSettings()
	case settingsPageCommands:
		a.commandsSettings()
	case settingsPageSSHProfiles:
		a.sshProfileSettings()
	case settingsPageUpdates:
		settingsSection(a.updatesSettings)
	case settingsPageCache:
		settingsSection(a.cacheSettings)
	case settingsPageNetwork:
		settingsSection(a.networkSettings)
	case settingsPageTerminal:
		a.terminalSettings()
	default:
		a.appearanceSettings()
	}
}

func (a *app) settingsPageButton(page int, icon *ui.SVG, label string) {
	selected := func() bool {
		return a.settingsUI.page == page || page == settingsPageEditor && a.settingsUI.page == settingsPageCodeEditor
	}
	button := navButtonBase().Label(trf("%s settings", tr(label))).Checked(liveBool(selected))
	button.Style(s.Width(s.Fill), s.Height(40), s.Padding(9, 10), s.Gap(10), s.Align(s.Center),
		restyled(func(t *ui.Theme) s.Attr {
			if selected() {
				return s.Of(s.Radius(t.Radius+2), s.Background(t.Accent.Alpha(0.13)), s.TextColor(t.Accent))
			}
			return s.Of(s.Radius(t.Radius+2), s.Hover(s.Background(t.SurfaceHover)))
		}))
	button.OnClick(handler(func() {
		if a.settingsUI.page != page {
			a.stopEditorShortcutRecording()
		}
		a.settingsUI.revealShortcuts = false
		seekSetting("")
		a.settingsUI.page = page
		a.settingsUI.searchQuery = ""
		if page == settingsPageNetwork {
			a.beginNetworkSettings()
		}
	}))
	button.Children(func() {
		ui.Icon(icon).Style(s.FontSize(16))
		ui.Text(tr(label)).Style(s.Grow(1), s.SingleLine(true))
		ui.Show(liveBool(selected), func() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(s.Palette.Accent))
		})
	})
}

func (a *app) cacheSettings() {
	// Measured as the page shows, and again after the cache was cleared.
	ui.Watch(func() bool {
		trackUI()
		return !a.cacheUsage.loaded && !a.cacheUsage.loading && !a.cacheCleanupBusy
	}, func(_, _ bool) { a.ensureCacheUsage() })
	totalDescription := "Disk space used by Zoekt code-search indexes and downloaded commit-author avatars."
	indexDescription := "Indexes built and queried by Zoekt. They speed up full-text Code Search across local repository files without rescanning every file for every query."
	avatarDescription := "Commit-author images shown next to commits. Caching avoids repeated downloads from Git hosting services."
	busy := func() bool { return a.cacheCleanupBusy }
	settingsSection(func() {
		settingsGroup(trashIcon, "Cache", "Storage used by Zoekt code-search indexes and downloaded author avatars", func() {
			iconButton("Manage repositories", "Choose which recent repository's search index to clear",
				searchIcon, busy, a.openRepositoryCaches)
		}, func() {
			iconButton("Refresh cache size", "Remeasure the disk space used by Zoekt indexes and cached author avatars", refreshIcon,
				func() bool { return a.cacheUsage.loading || a.cacheCleanupBusy }, a.refreshCacheUsage)
		}, func() {
			iconButton("Clear cache", "Delete ALL Zoekt code-search indexes and cached author avatars across every project. They are recreated when needed.",
				trashIcon, busy, a.openCacheCleaner)
		})
		ui.DynamicOn(live(func() int {
			switch {
			case a.cacheCleanupBusy:
				return 0
			case !a.cacheUsage.loaded:
				return 1
			}
			return 2
		}), func(state int) {
			switch state {
			case 0:
				ui.Text(tr("Clearing cache…")).Style(s.TextColor(s.Palette.TextMuted))
			case 1:
				ui.Text(tr("Measuring cache…")).Style(s.TextColor(s.Palette.TextMuted))
			default:
				cacheUsageRow := func(label, description string, size func() int64) {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
						revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
						cacheInfoBadge(label, description)
						ui.Spacer()
						ui.Text(live(func() string { return formatRemoteTransferBytes(size()) })).
							Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent)).Tooltip(tr(description))
					})
				}
				cacheUsageRow("Total cache", totalDescription, func() int64 { return a.cacheUsage.totalBytes() })
				cacheUsageRow("Zoekt search indexes", indexDescription, func() int64 { return a.cacheUsage.indexBytes })
				cacheUsageRow("Cached avatars", avatarDescription, func() int64 { return a.cacheUsage.avatarBytes })
			}
		})
		a.indexLimitSelect()
		settingsNote(tr("Only Zoekt indexes and downloaded avatars are included. Unsaved editor recovery and Git safety journals are never cleared."), 1)
	})
}

// codeSearchIndexLimitChoicesGiB are the per-repository budgets Settings offers.
var codeSearchIndexLimitChoicesGiB = []int{0, 1, 2, 5, 10, 20, 50}

func indexLimitLabel(gib int) string {
	if gib == 0 {
		gib = defaultCodeSearchIndexLimitGiB
	}
	return trf("%d GiB", gib)
}

// indexLimitSelect chooses how much source one repository may put into its
// Zoekt index. Repositories over it use ripgrep and the native search instead.
// Choosing again lets a repository that was too large try its index again.
func (a *app) indexLimitSelect() {
	options := make([]string, 0, len(codeSearchIndexLimitChoicesGiB))
	for _, gib := range codeSearchIndexLimitChoicesGiB {
		if gib == 0 {
			continue
		}
		options = append(options, indexLimitLabel(gib))
	}
	choice := bindFunc(func() string {
		if !slices.Contains(options, a.settingsUI.indexLimitChoice) {
			return indexLimitLabel(a.settings.CodeSearchIndexLimitGiB)
		}
		return a.settingsUI.indexLimitChoice
	}, func(label string) {
		a.settingsUI.indexLimitChoice = label
		a.applyIndexLimitChoice(label)
	})
	// The same row as the usage figures above: the title, an info badge that
	// carries the explanation, and the control at the end.
	const label = "Index size limit"
	const description = "The most source content one repository may put into its search index. Larger repositories use ripgrep instead. The index on disk is several times bigger than the source it covers."
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
		revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
		cacheInfoBadge(label, description)
		ui.Spacer()
		recordedInput(ui.Select(choice, options)).Label(tr("Index size limit per repository")).Style(s.Width(130))
	})
}

// applyIndexLimitChoice makes a chosen size the budget and stores it.
func (a *app) applyIndexLimitChoice(label string) {
	gib := -1
	for _, choice := range codeSearchIndexLimitChoicesGiB {
		if choice != 0 && indexLimitLabel(choice) == label {
			gib = choice
		}
	}
	if gib < 0 {
		return
	}
	if gib == defaultCodeSearchIndexLimitGiB {
		gib = 0
	}
	a.settings.CodeSearchIndexLimitGiB = gib
	setCodeSearchIndexLimitGiB(gib)
	a.settingsChanged()
	// A repository that was over the old budget may fit this one: look again.
	if state := &a.code.searchIndex; state.status == codeSearchIndexUnavailable {
		state.status = codeSearchIndexMissing
		state.requested = false
		a.ensureCodeSearchIndex()
	}
}

func cacheInfoBadge(label, description string) {
	ui.Box().Role(ui.RoleImage).Label(trf("%s information", tr(label))).Tooltip(tr(description)).
		Style(s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(s.Palette.Accent.Alpha(0.08))).Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
	})
}

func (a *app) appearanceSettings() {
	settingsSection(func() {
		settingsGroup(themeIcon, "Appearance", "Color, language, and your Home screen")
		settingRow("Language", "Language of the interface", a.languageSelect)
		settingRow("Theme", "Palettes for the whole window", func() {
			a.themeSelectButton()
			iconTextButton("Customize", "Build your own theme with a color picker", themeIcon, false, a.openThemeEditor)
		})
		a.themePreview()
		settingRow("Accent color", "Buttons and highlights", a.accentPicker)
		ui.Divider()
		hasImage := live(func() bool { return a.settings.HomeBackgroundPath != "" })
		settingRow("Home background", "An image behind the repository picker", func() {
			toggle := func() {
				settingsSwitch("Enable Home background", "Show or hide the chosen image without removing it",
					bindFunc(func() bool { return !a.settings.HomeBackgroundDisabled }, func(on bool) {
						a.settings.HomeBackgroundDisabled = !on
						a.settingsChanged()
					}))
			}
			choose := func() {
				iconTextButton("Choose image", "Choose a PNG, JPEG, GIF, WebP, or BMP image, up to 10 MiB",
					fileImageIcon, false, a.browseHomeBackground)
			}
			ui.DynamicOn(hasImage, func(has bool) {
				if !has {
					toggle()
					choose()
					return
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					a.homeBackgroundPreview()
					ui.Column().Style(s.Gap(8)).Children(func() {
						toggle()
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
							choose()
							iconTextButton("Remove", "Remove the Home background", trashIcon, false,
								a.removeHomeBackground)
						})
					})
				})
			})
		})
		settingRow("Recent repositories", "Show the recently opened list on Home", func() {
			settingsSwitch("Show recent repositories", "Hide the list to see the whole Home image",
				bindFunc(func() bool { return !a.settings.HomeRecentHidden }, func(on bool) {
					a.settings.HomeRecentHidden = !on
					a.settingsChanged()
				}))
		})
		ui.Show(hasImage, func() {
			opacity := func(label, hint, name, tooltip string, lo float64, value *float64, shown func() float64) {
				settingRow(label, hint, func() {
					ui.Text(live(func() string { return fmt.Sprintf("%.0f%%", shown()*100) })).
						Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
					recordedInput(ui.Slider(bindFunc(func() float64 { return *value }, func(v float64) {
						*value = v
						a.settingsChanged()
					}), lo, 1)).Step(0.01).Label(tr(name)).Tooltip(tr(tooltip)).Style(s.Width(180))
				})
			}
			opacity("Background opacity", "How strongly the Home image shows", "Home image opacity",
				"Adjust the Home image's opacity", 0.05, &a.settings.HomeBackgroundOpacity,
				func() float64 { return a.settings.HomeBackgroundOpacity })
			opacity("Panel opacity", "How solid the Home panels are over the image", "Home panel opacity",
				"Adjust the Home panels' opacity", 0.1, &a.settings.HomePanelOpacity,
				func() float64 { return normalizeHomePanelOpacity(a.settings.HomePanelOpacity) })
		})
	})
}

// homeBackgroundPreview reuses Home's decoded bitmap rather than reading the
// selected file again while the dialog repaints. Its compact size leaves the
// whole Appearance page visible; Wrap on the setting row handles narrow windows.
func (a *app) homeBackgroundPreview() {
	ui.DynamicOn(live(func() *ui.Bitmap {
		if a.settingsUI.homeBackgroundPath != a.settings.HomeBackgroundPath {
			return nil
		}
		return a.settingsUI.homeBackground
	}), func(image *ui.Bitmap) {
		if image != nil {
			ui.Image(image).Fit(ui.Cover).Role(ui.RoleImage).Label(tr("Home background preview")).
				Tooltip(live(func() string { return a.settings.HomeBackgroundPath })).
				Style(s.Width(138), s.Height(62), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 2) }))
			return
		}
		ui.Row().Style(s.Width(138), s.Height(62), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
			settingsCard(0.6, 2), s.BorderStyle(s.Dashed)).Children(func() {
			ui.Icon(fileImageIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			settingsNote(tr("Preparing preview…"), 2)
		})
	})
}

// typographyGroup keeps one typography domain inside its own card. The small
// inner indent makes the controls belong to the heading without flattening
// interface, code, and shared layout into one long form.
func typographyGroup(title, hint string, content func()) {
	ui.Column().Style(s.Gap(12), s.Padding(14), settingsCard(0.55, 5)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
			settingsNote(tr(hint), 1)
		})
		ui.Column().Style(s.Gap(12), s.Padding(0, 4)).Children(content)
	})
}

// The tabs of the Typography page.
const (
	typographyTabInterface = iota
	typographyTabCode
	typographyTabDiff
)

// typographyTabSignal is the selected tab of the Typography page.
func (a *app) typographyTabSignal() *ui.Signal[int] {
	if a.settingsUI.typographyTab == nil {
		a.settingsUI.typographyTab = ui.NewSignal(typographyTabInterface)
	}
	return a.settingsUI.typographyTab
}

func (a *app) typographySettings() {
	number := func(label, hint string, value *float64, lo, hi, step float64) {
		settingRow(label, hint, func() {
			recordedInput(ui.NumberInput(bindFunc(func() float64 { return *value }, func(v float64) {
				*value = v
				a.settingsChanged()
			}), lo, hi, step)).Label(trf("%s settings", tr(label)))
		})
	}
	weight := func(label, hint string, value *int) {
		settingRow(label, hint, func() {
			recordedInput(ui.NumberInput(bindFunc(func() float64 { return float64(*value) }, func(v float64) {
				*value = normalizeFontWeight(int(v), defaultFontWeight)
				a.settingsChanged()
			}), 100, 900, 100)).Label(trf("%s settings", tr(label)))
		})
	}
	font := func(label, hint, name string, value *string) {
		settingRow(label, hint, func() {
			field := ui.Combobox(bindFunc(func() string { return *value }, func(v string) {
				*value = v
				a.settingsChanged()
			}), live(func() []string { return fontChoices(*value) }))
			field.Label(tr(name)).Style(s.Grow(1))
			recordedInput(field.Element)
		})
	}
	settingsSection(func() {
		settingsGroup(fontIcon, "Typography and layout", "Comfortable text and spacing, everywhere")
		tab := a.typographyTabSignal()
		recordedInput(ui.Tabs(tab, tr("Interface"), tr("Code buffers"), tr("Diff")).Element).Label(tr("Typography group"))
		ui.TabPanels(tab, func() {
			ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
				typographyGroup("Interface", "Menus, labels, and controls", func() {
					number("Interface font size", "Text size in controls and panes", &a.settings.FontSize, 9, 26, 1)
					font("Interface font", "System is the desktop's font", "Search interface fonts", &a.settings.Font)
					number("Interface spacing", "Padding inside and between controls", &a.settings.Spacing, 2, 10, 1)
				})
				typographyGroup("Layout", "Button and panel rounding", func() {
					number("Corner radius", "Button and panel rounding", &a.settings.Radius, 0, 20, 1)
				})
			})
		}, func() {
			typographyGroup("Code buffers", "Source files, conflicts, and blame", func() {
				number("Buffer font size", "Text size in source files, conflicts, and blame", &a.settings.BufferFontSize, 9, 26, 1)
				font("Buffer font", "Code buffers; System is monospaced", "Search buffer fonts", &a.settings.BufferFont)
				weight("Buffer font weight", "Thickness of the text, 400 is regular", &a.settings.BufferFontWeight)
				number("Buffer line spacing", "Line height as a multiple of font size", &a.settings.BufferLineHeight, 1, 2.5, 0.1)
			})
		}, func() {
			typographyGroup("Diff", "File diffs, in the changes, history and requests", func() {
				number("Diff font size", "Text size in diffs", &a.settings.DiffFontSize, 9, 26, 1)
				font("Diff font", "Diffs; System is monospaced", "Search diff fonts", &a.settings.DiffFont)
				weight("Diff font weight", "Thickness of the text, 400 is regular", &a.settings.DiffFontWeight)
				number("Diff line spacing", "Line height as a multiple of font size", &a.settings.DiffLineHeight, 1, 2.5, 0.1)
			})
		})
	})
}

var backgroundFetchIntervals = []int{1, 5, 15, 30, 60}

const backgroundFetchCustomChoice = -1

func backgroundFetchCustomInterval(minutes int) bool {
	if minutes <= 0 {
		return false
	}
	for _, preset := range backgroundFetchIntervals {
		if minutes == preset {
			return false
		}
	}
	return true
}

func (a *app) behaviorSettings() {
	// preference is a switch over a setting that takes effect on the page.
	preference := func(label, tooltip string, get func() bool, set func(bool)) {
		settingsSwitch(label, tooltip, bindFunc(get, func(on bool) {
			set(on)
			a.applySettingsChange()
		}))
	}
	field := func(label string, value *bool) {
		preference(label, "", func() bool { return *value }, func(on bool) { *value = on })
	}
	inverted := func(label, tooltip string, off *bool) {
		preference(label, tooltip, func() bool { return !*off }, func(on bool) { *off = !on })
	}
	settingsSection(func() {
		settingsGroup(commitIcon, "Behavior", "Diff reading, files, and keyboard controls")
		ui.Column().Style(s.Gap(12), s.Padding(15), settingsCard(0.55, 5)).Children(func() {
			settingRow("Conflict and hunk buttons", "Choose icons, icons with labels, or guided conflict resolution", func() {
				choice := bindFunc(func() int { return a.settingsUI.conflictActionStyleChoice }, func(v int) {
					a.settingsUI.conflictActionStyleChoice = v
					a.settings.ConflictActionStyle = conflictActionStyleForChoice(v)
					a.settingsChanged()
				})
				recordedInput(ui.Segmented(choice, tr("Icons"), tr("Icons + labels"), tr("Guided")).Element).
					Label(tr("Conflict and hunk button style")).
					Tooltip(tr("Show conflict and Changes hunk actions as icons, icons with labels, or labeled actions with step-by-step guidance"))
			})
			ui.Divider()
			field("Show diffs side by side", &a.settings.DiffSplit)
			inverted("Show tabs above diffs", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.", &a.settings.HideDiffTabs)
			preference("Wrap long diff lines", "", func() bool { return a.settings.DiffWrap }, func(on bool) {
				a.settings.DiffWrap, a.settings.DiffWrapConfigured = on, true
			})
			field("Mark moved lines in diffs", &a.settings.ShowMovedLines)
			preference("Show the line ending in the Editor", "Show whether a file's lines end in LF or CRLF in the Editor's header, where it can be converted. The palette's Convert line endings commands work either way.",
				func() bool { return a.settings.ShowLineEndings }, func(on bool) { a.settings.ShowLineEndings = on })
			preference("Open the Graph on every branch", "The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch.",
				func() bool { return a.settings.GraphAllBranches }, func(on bool) {
					a.settings.GraphAllBranches = on
					a.applyGraphDefaultScope()
				})
			inverted("Review commits and files before pushing", "Show what a push will send, with its diffs, instead of a plain confirmation", &a.settings.SimplePushConfirm)
			inverted("Highlight changed files and folders", "Color the names of uncommitted files, and the folders that hold them, in the Code file tree", &a.settings.NoHighlightChanges)
			inverted("Fold folders that hold only one folder", "", &a.settings.NoFoldSingleFolders)
			field("Ignore untracked files", &a.settings.IgnoreUntracked)
			a.hotkeysSwitch()
			preference("Reopen my repositories when the app starts", "Remember the open repository tabs, and open them all again the next time the app starts. Pinned tabs are always restored.",
				func() bool { return a.settings.RestoreTabs }, func(on bool) { a.settings.RestoreTabs = on })
			preference("Resume my workspace", "Reopen each repository on its last page with its filters, selection and scroll position",
				func() bool { return a.settings.RestoreWorkspace }, func(on bool) { a.settings.RestoreWorkspace = on })
			ui.Divider()
			settingRow("Clean fork default folder", "The local destination folder starts as this folder followed by the upstream repository name. Leave empty to use your home folder.", func() {
				input := ui.TextInput(bindFunc(func() string { return a.settings.CleanForkParentFolder }, func(value string) {
					a.settings.CleanForkParentFolder = value
					a.saveSettings()
				})).Placeholder(tr("Parent folder, for example D:\\tools\\GitHub"))
				recordedField(input.Element).Label(tr("Clean fork default folder")).Style(s.Grow(1), s.MinWidth(0))
			})
			ui.Divider()
			a.closeBehaviorSetting()
			ui.Divider()
			a.safetyJournalSetting()
			ui.Divider()
			inverted("Read jj repositories with jj", "", &a.settings.DisableJJ)
			settingsNote(tr("In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it."), 1).
				Style(s.MaxWidth(480))
			ui.Divider()
			revealSetting(ui.Text(tr("Background fetch")).Style(s.FontWeight(s.Bold)), "Background fetch")
			settingsNote(tr("Fetches every remote of the tab on screen in the background, at the chosen interval, while the window is focused. Closing the tab or the window stops it, even with the app in the tray. Your working tree is not touched."), 1).
				Style(s.MaxWidth(480))
			fetchOn := func() bool { return a.settings.AutoFetchInterval > 0 }
			preference("Fetch remotes in the background", "", fetchOn, func(on bool) {
				if on {
					a.settings.AutoFetchInterval = 5
					a.settingsUI.autoFetchChoice = 5
				} else {
					a.settings.AutoFetchInterval = 0
				}
				a.settings.AutoFetchConfigured = true
			})
			ui.Show(live(fetchOn), a.backgroundFetchIntervalChoice)
			field("Prune stale remote-tracking branches on fetch", &a.settings.FetchPrune)
		})
	})
}

// backgroundFetchIntervalChoice replaces a column of preset buttons with one
// selector. Custom keeps the persisted interval in minutes and exposes a
// bounded numeric editor, so a user's existing non-preset value round-trips.
func (a *app) backgroundFetchIntervalChoice() {
	labels := make([]string, 0, len(backgroundFetchIntervals)+1)
	for _, minutes := range backgroundFetchIntervals {
		labels = append(labels, trf("%d min", minutes))
	}
	custom := tr("Custom")
	labels = append(labels, custom)
	chosen := bindFunc(func() string {
		if a.settingsUI.autoFetchChoice == backgroundFetchCustomChoice {
			return custom
		}
		return trf("%d min", a.settings.AutoFetchInterval)
	}, func(label string) {
		if label == custom {
			a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
		} else {
			for _, minutes := range backgroundFetchIntervals {
				if trf("%d min", minutes) == label {
					a.settingsUI.autoFetchChoice = minutes
					a.settings.AutoFetchInterval = minutes
				}
			}
		}
		a.settings.AutoFetchConfigured = true
		a.settingsChanged()
	})
	recordedInput(ui.Select(chosen, labels)).Label(tr("Background fetch interval")).
		Tooltip(tr("Choose a preset or enter a custom interval in minutes")).Style(s.Width(170))

	ui.Show(live(func() bool { return a.settingsUI.autoFetchChoice == backgroundFetchCustomChoice }), func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			minutes := bindFunc(func() float64 { return float64(a.settings.AutoFetchInterval) }, func(v float64) {
				a.settings.AutoFetchInterval = int(v)
				a.settings.AutoFetchConfigured = true
				a.settingsChanged()
			})
			recordedInput(ui.NumberInput(minutes, 1, 24*60, 1)).Label(tr("Custom fetch interval in minutes")).Style(s.Width(140))
			ui.Text(tr("min")).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (a *app) openCustomEditorForm() {
	a.settingsUI.customEditorFormOpen = true
	a.settingsUI.customEditorFormName = ""
	a.settingsUI.customEditorFormCommand = ""
	a.settingsUI.customEditorFormError = ""
}

func (a *app) closeCustomEditorForm() {
	a.settingsUI.closeCustomEditorForm()
}

func (a *app) submitCustomEditorForm() {
	editor := editorPreset{
		Name:    strings.TrimSpace(a.settingsUI.customEditorFormName),
		Command: strings.TrimSpace(a.settingsUI.customEditorFormCommand),
	}
	if editor.Name == "" || editor.Command == "" {
		a.settingsUI.customEditorFormError = tr("Enter an editor name and command line.")
		return
	}
	for _, preset := range a.allEditorPresets() {
		if strings.EqualFold(editor.Name, preset.Name) {
			a.settingsUI.customEditorFormError = tr("Enter a unique editor name.")
			return
		}
	}
	if !validExternalEditor(editor) {
		a.settingsUI.customEditorFormError = tr("Enter a valid single-line command.")
		return
	}
	a.settings.ExternalEditors = append(a.settings.ExternalEditors, editor)
	a.closeCustomEditorForm()
	a.settingsChanged()
}

func (a *app) customEditorForm() {
	ui.Show(live(func() bool { return a.settingsUI.customEditorFormOpen }), func() {
		ui.Column().Style(s.Gap(12), s.Padding(15), settingsCard(0.55, 5)).Children(func() {
			ui.Text(tr("New external editor")).Style(s.FontWeight(s.Bold))
			settingRow("Editor name", "Shown in the external-editor menu", func() {
				name := ui.TextInput(bind(&a.settingsUI.customEditorFormName))
				name.Placeholder(tr("Editor name")).Label(tr("Custom editor name")).Style(s.Grow(1)).AutoFocus()
				recordedField(name.Element)
			})
			settingRow("Command line", "Command and arguments", func() {
				input := ui.TextInput(bind(&a.settingsUI.customEditorFormCommand))
				input.Placeholder("my-editor --wait {{filename}}").OnSubmit(handler(a.submitCustomEditorForm)).
					Label(tr("Custom editor command line")).Style(s.Grow(1))
				recordedField(input.Element)
			})
			ui.Text(live(func() string {
				if a.settingsUI.customEditorFormError != "" {
					return a.settingsUI.customEditorFormError
				}
				return tr("Use {{filename}} for the repository path and {{line}} for a line number.")
			})).Style(smallText(1), restyled(func(t *ui.Theme) s.Attr {
				if a.settingsUI.customEditorFormError != "" {
					return s.TextColor(t.Danger)
				}
				return s.TextColor(t.TextMuted)
			}))
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCustomEditorForm))
				navPrimaryButton(tr("Add editor")).OnClick(handler(a.submitCustomEditorForm))
			})
		})
	})
}

func (a *app) editorSettings() {
	builtIn := func() bool { return effectiveEditorCommand(a.settings.EditorCommand) == builtInEditorCommand }
	settingsSection(func() {
		settingsGroup(fileCodeIcon, "Editor", "Built-in Code or an external program")
		ui.Show(live(func() bool { return !builtIn() }), func() {
			settingRow("Editor command", "Fills in {{filename}} and {{line}}", func() {
				input := ui.TextInput(bindFunc(func() string { return a.settings.EditorCommand }, func(v string) {
					a.settings.EditorCommand = v
					a.settingsChanged()
				}))
				input.Placeholder(vsCodeEditorCommand).Label(tr("Editor command")).Style(s.Grow(1))
				recordedField(input.Element)
			})
		})
		settingRow("Presets", "Choose the editor buttons' destination", func() {
			ui.For(live(a.allEditorPresets), func(preset editorPreset) string { return preset.Name }, func(preset editorPreset) {
				settingsOptionButton(tr(preset.Name), func() bool {
					return effectiveEditorCommand(a.settings.EditorCommand) == preset.Command
				}).Tooltip(preset.Command).OnClick(handler(func() {
					a.settings.EditorCommand = preset.Command
					a.settingsChanged()
				}))
			})
			flatIconButton("Add custom editor", "Add a custom external editor", plusIcon, 14, 4,
				func() bool { return a.settingsUI.customEditorFormOpen }, a.openCustomEditorForm)
		})
		a.customEditorForm()
		settingsNote("", 1).Style(s.MaxWidth(480))
		ui.Divider()
		a.searchExclusionSettings()
	})
}

func (a *app) codeEditorSettings() {
	a.ensureBuiltInEditorPreferences()
	settingsSection(func() {
		a.editorSettings()
		ui.Divider()
		a.builtInEditorPreferenceSettings()
		ui.Divider()
		a.editorShortcutSettings()
	})
}

func (a *app) builtInEditorPreferenceSettings() {
	ui.Text(tr("Built-in editor preferences")).Style(s.FontWeight(s.Bold), smallText(-1))
	choice := func(label, hint string, value *string, options []string) {
		settingRow(label, hint, func() {
			field := ui.Combobox(bindFunc(func() string { return *value }, func(v string) {
				*value = v
				a.settingsChanged()
			}), options)
			field.Label(tr(label))
			recordedInput(field.Element)
		})
	}
	choice("Line numbers", "Absolute, relative, or hidden", &a.settings.EditorLineNumbers, []string{"on", "relative", "off"})
	choice("Whitespace", "Choose which spaces and tabs are visible", &a.settings.EditorWhitespace, []string{"selection", "none", "all", "trailing", "boundary"})
	for _, item := range []struct {
		label string
		value *bool
	}{
		{"Wrap long lines", &a.settings.EditorWordWrap},
		{"Auto-close brackets and quotes", &a.settings.EditorAutoClose},
		{"Inlay hints", &a.settings.EditorInlayHints},
		{"Semantic highlighting", &a.settings.EditorSemanticHighlighting},
		{"Minimap", &a.settings.EditorMinimap},
		{"Sticky symbol header", &a.settings.EditorStickyScroll},
	} {
		settingsSwitch(item.label, "", bindFunc(func() bool { return *item.value }, func(on bool) {
			*item.value = on
			a.settingsChanged()
		}))
	}
	a.zoektSearchSettings()
}

// zoektSearchSettings is the per-repository opt-out for indexed search.
// It shares the Settings switch layout; only disabling asks for confirmation
// because that action also deletes this repository's index cache.
func (a *app) zoektSearchSettings() {
	ui.DynamicOn(live(func() bool { return a.currentZoektRepositoryRoot() == "" }), func(none bool) {
		if none {
			settingRow("Code search", tr("Open a repository to choose whether it uses Zoekt."), func() {})
			return
		}
		settingsSwitch("Use Zoekt code search",
			"Zoekt builds a local full-text index of repository files to speed up Code Search. Disable it to use ripgrep or the built-in search and save disk space.",
			settingsRefusable(a.zoektCodeSearchEnabled, func(on bool) {
				if on {
					a.enableZoekt()
				} else {
					a.confirmDisableZoekt()
				}
			}))
	})
}

// searchExclusionSettings edits one durable list shared by content search.
// Entries are folder names rather than globs, which makes their behavior
// consistent at every repository depth and across both backends.
func (a *app) searchExclusionSettings() {
	revealSetting(ui.Text(tr("Search exclusions")).Style(s.FontWeight(s.Bold), smallText(-1)), "Search exclusions")
	settingsNote(tr("Folders skipped by content search and by the search index"), 1).Style(s.MaxWidth(480))
	// Folders of other people's code and generated files, recognized by their
	// names and by what they contain, so unknown ones are covered too.
	smart := func() bool { return !a.settings.SmartSearchSkipDisabled }
	settingsSwitch("Skip dependencies and generated folders automatically",
		"Leaves out folders such as third_party and generated, folders marked linguist-vendored or linguist-generated in .gitattributes, and whole upstream projects copied into the repository (a folder with its own license and configure or Kconfig step, such as a Linux kernel tree). Searching and indexing are faster; turn the switch off to search them.",
		bindFunc(smart, func(on bool) {
			a.settings.SmartSearchSkipDisabled = !on
			a.searchExclusionsChanged()
		}))
	ui.Show(live(func() bool { return len(a.code.smartSkips) > 0 && smart() }), func() {
		ui.Text(live(func() string {
			return trf("Skipped in this repository: %s", strings.Join(a.code.smartSkips, ", "))
		})).Selectable().Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxWidth(560))
	})
	draft := func() []string {
		return normalizeWorkspaceSearchExcludedDirectories([]string{a.settingsUI.searchExcludedDirectoryDraft})
	}
	add := func() {
		name := draft()
		if len(name) == 0 {
			return
		}
		a.settings.SearchExcludedDirectories = normalizeWorkspaceSearchExcludedDirectories(
			append(a.settings.SearchExcludedDirectories, name[0]))
		a.settingsUI.searchExcludedDirectoryDraft = ""
		a.searchExclusionsChanged()
	}
	settingRow("Excluded folder", "A folder name matches at any depth; a path such as docs/archive matches one folder", func() {
		input := ui.TextInput(bind(&a.settingsUI.searchExcludedDirectoryDraft))
		input.Placeholder("node_modules").OnSubmit(handler(add)).Label(tr("New excluded folder")).Style(s.Grow(1))
		recordedField(input.Element)
		iconTextButtonState("Add", "Add this folder to the search exclusions", plusIcon, false,
			func() bool { return len(draft()) == 0 }, add)
	})
	settingsChoiceCard("Excluded folders", "Applied before searching", func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Show(live(func() bool { return len(a.settings.SearchExcludedDirectories) == 0 }), func() {
				ui.Text(tr("No excluded folders")).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.For(live(func() []string { return a.settings.SearchExcludedDirectories }),
				func(directory string) string { return directory }, func(directory string) {
					button := navButtonBase().Label(trf("Remove excluded folder %s", directory)).
						Tooltip(trf("Stop excluding %s from content search", directory))
					button.Style(s.Height(28), s.Padding(3, 8), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover)),
						themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
					button.OnClick(handler(func() {
						kept := make([]string, 0, len(a.settings.SearchExcludedDirectories))
						for _, candidate := range a.settings.SearchExcludedDirectories {
							if candidate != directory {
								kept = append(kept, candidate)
							}
						}
						a.settings.SearchExcludedDirectories = kept
						a.searchExclusionsChanged()
					}))
					button.Children(func() {
						ui.Text(directory).Style(s.SingleLine(true))
						ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})
		})
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Show(live(func() bool { return len(a.settings.SearchExcludedDirectories) > 0 }), func() {
			iconTextButton("Clear list", "Allow content search in every folder", closeIcon, false, func() {
				a.settings.SearchExcludedDirectories = []string{}
				a.searchExclusionsChanged()
			})
		})
		iconTextButton("Restore defaults", "Restore the common generated and dependency folder exclusions", refreshIcon, false, func() {
			a.settings.SearchExcludedDirectories = defaultWorkspaceSearchExcludedDirectories()
			a.searchExclusionsChanged()
		})
	})
}

// settingsChoiceChip is the common enabled/disabled button used by Workspace
// selectors. A checkbox role preserves its accessible state without drawing a
// second, visually unrelated checkbox control beside the label.
func settingsChoiceChip(label, tooltip string, shown func() bool) ui.Element {
	chip := navButtonBase().Role(ui.RoleCheckBox).Checked(liveBool(shown)).Label(label).Tooltip(tooltip)
	chip.Style(s.Height(28), s.Padding(3, 8), s.Gap(6), s.Align(s.Center), s.BorderWidth(1),
		restyled(func(t *ui.Theme) s.Attr {
			if shown() {
				return s.Of(s.Radius(t.Radius), s.Background(t.Accent.Alpha(0.16)), s.BorderColor(t.Accent.Alpha(0.45)),
					s.TextColor(t.Accent), s.Hover(s.Background(t.Accent.Alpha(0.24))))
			}
			return s.Of(s.Radius(t.Radius), s.Background(t.Surface), s.BorderColor(t.Border),
				s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
		}))
	return chip
}

// settingsChoiceCard gives each related group of choices its own visual
// boundary and enough room to scan its heading independently.
func settingsChoiceCard(title, hint string, build func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14), settingsCard(0.55, 4)).Children(func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			revealSetting(ui.Text(tr(title)).Style(s.FontWeight(s.Bold)), title)
			settingsNote(tr(hint), 1)
		})
		build()
	})
}

// toolbarActionChoices edits one toolbar without requiring a visible action.
// Every button defaults on, including when older settings have no saved list.
func (a *app) toolbarActionChoices(actions []toolbarAction, hidden func() []string, labelFormat string, update func([]string)) {
	ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
		for _, action := range actions {
			visible := func() bool { return toolbarActionVisible(hidden(), action.id) }
			chip := settingsChoiceChip(trf(labelFormat, tr(action.label)), trf(labelFormat, tr(action.label)), visible)
			chip.Children(func() {
				ui.Icon(toolbarActionIcon(action.id)).Style(s.FontSize(14))
				ui.Text(tr(action.label)).Style(s.SingleLine(true))
			})
			chip.OnClick(handler(func() {
				update(setToolbarActionVisible(hidden(), actions, action.id, !visible()))
				a.settingsChanged()
			}))
		}
	})
}

func toolbarActionIcon(id string) *ui.SVG {
	switch id {
	case "palette":
		return searchIcon
	case "fetch":
		return fetchIcon
	case "pull":
		return pullIcon
	case "push":
		return pushIcon
	case "refresh":
		return refreshIcon
	case "editor":
		return fileCodeIcon
	case "theme":
		return themeIcon
	case "settings":
		return settingsIcon
	case "pull-requests":
		return pullRequestIcon
	case "activity":
		return historyIcon
	case "terminal":
		return terminalIcon
	case "keyboard-shortcuts":
		return keyboardIcon
	case "command-log":
		return logIcon
	default:
		return settingsIcon
	}
}

func (a *app) workspaceSettings() {
	settingsSection(func() {
		settingsGroup(worktreesIcon, "Workspace sections", "The tabs the sidebar lists")
		settingsChoiceCard("Sidebar tabs", "Click to toggle; drag to reorder", func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(a.workspaceSectionChips)
			settingsNote(tr("Keep the tools you use close at hand. At least one section always stays visible."), 1).
				Style(s.MaxWidth(480))
		})
		settingsChoiceCard("Sidebar counts", "Choose which tabs show their item count", func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(a.sectionCountChips)
		})
		ui.Divider()
		settingsGroup(settingsIcon, "Toolbar buttons", "Choose which global actions stay visible")
		ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
			settingsChoiceCard("Header toolbar", "Repository, editor, and application actions", func() {
				a.toolbarActionChoices(headerToolbarActions, func() []string { return a.settings.HiddenHeaderActions }, "Show %s in header", func(hidden []string) {
					a.settings.HiddenHeaderActions = hidden
				})
			})
			settingsChoiceCard("Status bar", "Command, pull request, terminal, and help actions", func() {
				a.toolbarActionChoices(statusToolbarActions, func() []string { return a.settings.HiddenStatusActions }, "Show %s in status bar", func(hidden []string) {
					a.settings.HiddenStatusActions = hidden
				})
			})
		})
		ui.Divider()
		settingsGroup(terminalIcon, "Terminal", "Default layout for new terminal docks")
		settingRow("Default terminal position", "Where new terminal docks open", func() {
			for _, dock := range terminalDockChoices {
				chosen := func() bool { return normalizeTerminalDock(a.settings.TerminalDock) == dock }
				settingsOptionButton(terminalDockName(dock), chosen).
					Label(tr("Default terminal position") + ": " + terminalDockName(dock)).
					OnClick(handler(func() {
						// A Settings default must not unexpectedly relocate an existing
						// dock. Freeze that tab's current edge before saving the default.
						if len(a.term.sessions) > 0 && a.term.dock == "" {
							a.term.dock = a.terminalDock()
						}
						a.settings.TerminalDock = dock
						a.settingsChanged()
					}))
			}
		})
		settingsSwitch("Terminal follows the app theme", "Use the colors of the app theme instead of the dark terminal",
			bindFunc(func() bool { return a.settings.TerminalFollowTheme }, func(on bool) {
				a.settings.TerminalFollowTheme = on
				a.settingsChanged()
			}))
		ui.Divider()
		settingsGroup(appIcon, "Repository start", "Choose the first page for newly opened repositories")
		a.startSectionSelect()
	})
}

// startSectionSelect chooses the page a newly opened repository starts on, among
// the pages the sidebar shows.
func (a *app) startSectionSelect() {
	labels := func() []string {
		sections := a.visibleSections()
		out := make([]string, 0, len(sections))
		for _, section := range sections {
			out = append(out, tr(workspaceSections[section]))
		}
		return out
	}
	current := func() string {
		all := labels()
		if label := tr(workspaceSections[a.repositoryStartSection()]); slices.Contains(all, label) {
			a.startSectionChoice = label
		} else if len(all) > 0 {
			a.startSectionChoice = all[0]
		}
		return a.startSectionChoice
	}
	choice := bindFunc(current, func(label string) {
		index := slices.Index(labels(), label)
		if index < 0 {
			return
		}
		a.startSectionChoice = label
		section := a.visibleSections()[index]
		a.settings.StartSection = workspaceSectionIDs[section]
		a.settings.OpenRepositoriesOnOverview = section == sectionOverview
		a.settings.OverviewStartConfigured = true
		a.settingsChanged()
	})
	settingRow("Start page", "The first page of a repository you open", func() {
		recordedInput(ui.Select(choice, live(labels))).Label(tr("Start page")).Style(s.Grow(1))
	})
}

func (a *app) updatesSettings() {
	window := ui.Current()
	settingRow("Version", "", func() {
		version := currentAppVersion()
		tag := "v" + strings.TrimPrefix(version, "v")
		ui.Link(version, projectRepositoryURL+"/releases/tag/"+url.PathEscape(tag)).Style(s.Underline(true))
	})
	settingRow("Update status", "", func() {
		status := func(t *ui.Theme) (string, s.Color) {
			info := a.updateInfo()
			switch {
			case info.AvailableVersion != "":
				return trf("Version %s is available", info.AvailableVersion), t.Warning
			case !info.Enabled:
				return tr("Updates are unavailable for this build"), t.TextMuted
			case !info.LastCheck.IsZero():
				return trf("Up to date · checked %s", relTime(info.LastCheck.Unix())), t.Success
			}
			return tr("Waiting for the first update check"), t.TextMuted
		}
		ui.Text(live(func() string { text, _ := status(window.Theme()); return text })).
			Style(restyled(func(t *ui.Theme) s.Attr { _, color := status(t); return s.TextColor(color) }))
	})
	settingRow("Repository", "", func() {
		ui.Link(projectRepositoryURL, "").OnClick(handler(func() {
			if a.openExternalURL != nil {
				a.openExternalURL(projectRepositoryURL)
				return
			}
			window.OpenURL(projectRepositoryURL)
		}))
	})
}

// workspaceSectionChips toggles sidebar pages directly, keeping their state
// visible while users choose which pages to keep.
type workspaceSectionDrag struct{ id string }

func (a *app) workspaceSectionChips() {
	ui.For(live(a.orderedSections), func(section int) string { return workspaceSectionIDs[section] }, func(section int) {
		id := workspaceSectionIDs[section]
		shown := func() bool { return a.sectionVisible(section) }
		last := func() bool { return shown() && len(a.visibleSections()) == 1 }
		over := ui.NewSignal(false)
		chip := settingsChoiceChip(trf("Show %s", tr(workspaceSections[section])),
			tr("Click to toggle; drag to reorder"), shown).Drag(workspaceSectionDrag{id: id})
		chip.Tooltip(live(func() string {
			if a.jjMode() && jjUnsupportedSection(section) {
				return tr("The open jj repository has no equivalent of this page")
			}
			if last() {
				return tr("The workspace keeps at least one section")
			}
			return tr("Click to toggle; drag to reorder")
		}))
		chip.Style(restyled(func(t *ui.Theme) s.Attr {
			if over.Get() {
				return s.Of(s.Background(t.Accent.Alpha(0.3)), s.BorderWidth(2), s.BorderColor(t.Accent))
			}
			return s.Attr{}
		}))
		chip.OnDragOver(safeEvent2(func(dragged workspaceSectionDrag, on bool) { over.Set(on && dragged.id != id) }))
		chip.OnDrop(safeEvent2(func(dragged workspaceSectionDrag, _ ui.Point) {
			over.Set(false)
			if a.moveWorkspaceSection(dragged.id, id) {
				a.settingsChanged()
			}
		}))
		chip.Children(func() {
			ui.Icon(sectionIcons[section]).Style(s.FontSize(14))
			ui.Text(tr(workspaceSections[section])).Style(s.SingleLine(true))
		})
		chip.OnClick(handler(func() {
			if last() {
				return
			}
			a.setSectionVisible(section, !shown())
			a.settingsChanged()
		}))
	})
}

// sectionCountChips toggles the count beside each sidebar tab that has one.
func (a *app) sectionCountChips() {
	for _, section := range countableSections {
		shown := func() bool { return a.sectionCountShown(section) }
		chip := settingsChoiceChip(trf("Show %s count", tr(workspaceSections[section])), tr("Click to toggle"), shown)
		chip.Children(func() {
			ui.Icon(sectionIcons[section]).Style(s.FontSize(14))
			ui.Text(tr(workspaceSections[section])).Style(s.SingleLine(true))
		})
		chip.OnClick(handler(func() {
			a.setSectionCountShown(section, !shown())
			a.settingsChanged()
		}))
	}
}

// settingsSection groups the heading and rows of one settings part, so the
// modal can space the parts further apart than the rows inside them.
func settingsSection(build func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(build)
}

// languageSelect is the interface language drop-down: every supported
// language is listed by its own name, and the stored code follows the choice.
func (a *app) languageSelect() {
	names := make([]string, len(languageChoices))
	for index, choice := range languageChoices {
		names[index] = choice.Name
	}
	chosen := bindFunc(func() string { return languageName(a.settings.Language) }, func(name string) {
		for _, choice := range languageChoices {
			if choice.Name == name {
				a.settings.Language = choice.Code
				a.settingsChanged()
				return
			}
		}
	})
	recordedInput(ui.Select(chosen, names)).Style(s.Grow(1))
}

// accentPicker starts with the palette's own color, then the colors that can
// replace it. One wrapping row lets the dialog's width choose the line breaks.
// Each swatch carries a check when it is the one in use, so the row answers
// without a name to read.
func (a *app) accentPicker() {
	window := ui.Current()
	palette := func(t *ui.Theme) s.Color {
		return themeForSettingsCached(appSettings{Theme: a.settings.Theme}, t.Dark).Accent
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
		a.accentThemeSwatch(palette)
		for _, name := range accentNames {
			a.accentSwatch(name)
		}
		color := bindFunc(func() s.Color {
			if chosen, ok := accentColor(a.settings.Accent); ok {
				a.settingsUI.customAccent = chosen
			} else {
				a.settingsUI.customAccent = palette(window.Theme())
			}
			return a.settingsUI.customAccent
		}, func(picked s.Color) {
			a.settingsUI.customAccent = s.RGB(picked.R, picked.G, picked.B)
			a.settings.Accent = formatCustomAccent(a.settingsUI.customAccent)
			a.settingsChanged()
		})
		recordedInput(ui.ColorWell(color)).Label(tr("Custom accent color")).Tooltip(tr("Choose a custom accent color"))
	})
}

// accentThemeSwatch is the way back to the palette's own accent: a dot of that
// color on the surface, since it is a rule rather than a color of our own.
func (a *app) accentThemeSwatch(color func(t *ui.Theme) s.Color) {
	chosen := func() bool { return a.settings.Accent == "" }
	button := navButtonBase().Label(tr("Theme color")).Tooltip(tr("Keep the palette's own accent")).Checked(liveBool(chosen))
	button.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)), restyled(func(t *ui.Theme) s.Attr {
			if chosen() {
				return s.Of(s.Radius(t.Radius+4), s.BorderWidth(2), s.BorderColor(t.Text))
			}
			return s.Of(s.Radius(t.Radius+4), s.BorderWidth(1), s.BorderColor(t.Border))
		}))
	button.OnClick(handler(func() {
		a.settings.Accent = ""
		a.settingsChanged()
	}))
	button.Children(func() {
		ui.Box().Style(s.Width(11), s.Height(11), s.Radius(6), restyled(func(t *ui.Theme) s.Attr {
			return s.Background(color(t))
		}))
	})
}

// accentSwatch is one color of the accent row: the fill of buttons once it is
// chosen, with a check on it and a ring under the pointer.
func (a *app) accentSwatch(name string) {
	color := accentChoices[name]
	chosen := func() bool { return a.settings.Accent == name }
	button := navButtonBase().Label(tr(name)).Tooltip(tr(name)).Checked(liveBool(chosen))
	button.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(color),
		restyled(func(t *ui.Theme) s.Attr {
			if chosen() {
				return s.Of(s.Radius(t.Radius+4), s.BorderWidth(2), s.BorderColor(t.Text))
			}
			return s.Of(s.Radius(t.Radius+4), s.Hover(s.BorderWidth(2), s.BorderColor(t.Text.Alpha(0.5))))
		}))
	button.OnClick(handler(func() {
		a.settings.Accent = name
		a.settingsChanged()
	}))
	button.Children(func() {
		ui.Show(liveBool(chosen), func() {
			ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color)))
		})
	})
}

// themePreview draws the chosen palette's own colors, so a theme can be
// judged without leaving the dialog.
func (a *app) themePreview() {
	settingRow("Palette", "The theme's own colors", func() {
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Background }, "Background")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Surface }, "Surface")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Border }, "Border")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Text }, "Text")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Accent }, "Accent")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Success }, "Success")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Warning }, "Warning")
		a.themeSwatch(func(t *ui.Theme) s.Color { return t.Danger }, "Danger")
	})
}

func (a *app) themeSwatch(color func(preview *ui.Theme) s.Color, label string) {
	ui.Box().Tooltip(tr(label)).Style(s.Width(26), s.Height(20), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		restyled(func(t *ui.Theme) s.Attr {
			return s.Of(s.Radius(t.Radius), s.Background(color(themeForSettingsCached(a.settings, t.Dark))))
		}))
}

func (a *app) confirmResetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset settings to defaults",
		message:      tr("Reset every setting to its default?"),
		detail:       tr("Custom themes, custom commands and SSH profiles are removed. Repository files and Git history are not changed."),
		confirmLabel: "Reset to defaults",
		destructive:  true,
		run:          a.resetSettingsToDefaults,
	})
}

func (a *app) resetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.invalidateHomeBackgroundWork()
	a.clearSSHProfileSecrets()
	a.closeSSHProfileForm()
	a.settings = defaultSettings()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.loadGoLanguageServerDraft()
	a.applySettingsChange()
}

func (a *app) settingsFooter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		iconButton("Reset to defaults", "Restore every setting", revertIcon,
			a.languageServerLifecycleBusy, a.confirmResetSettingsToDefaults)
		ui.Spacer()
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeSettings))
	})
}

// themeSelectButton is the Settings page's theme control: the same menu as the
// header's, with System, the light and dark themes in submenus and the custom
// ones, rather than one flat list of every palette.
func (a *app) themeSelectButton() {
	button := navButton("")
	button.Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Padding(6, 10))
	button.Label(tr("Theme")).Tooltip(live(func() string { return trf("Choose a theme (currently %s)", a.settings.Theme) }))
	button.Children(func() {
		ui.Text(live(func() string {
			current := strings.TrimPrefix(a.settings.Theme, customThemePrefix)
			if current == "System" {
				current = tr("System")
			}
			return current
		})).Style(s.Grow(1), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	})
	button.PopoverMenuButton(a.themeMenuItems)
	keepStopArrows(button)
}

var (
	activeGroupDotOnce sync.Once
	activeGroupDotIcon *mygo.MenuIcon
)

// activeGroupDot is the small dot shown at the left of a theme group that
// holds the active theme: the same mark a radio item gets, which a submenu
// item cannot show. It is made once, as menu icons are meant to be.
func activeGroupDot() ui.MenuIcon {
	activeGroupDotOnce.Do(func() {
		dot := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16"><circle cx="8" cy="8" r="2.4" fill="#000"/></svg>`))
		activeGroupDotIcon, _ = mygo.NewMenuIconSVG(dot, true)
	})
	if activeGroupDotIcon == nil {
		return nil
	}
	return activeGroupDotIcon
}
