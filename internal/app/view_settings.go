package app

import (
	"fmt"
	"maps"
	"math"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	settingsPageAppearance = iota
	settingsPageTypography
	settingsPageBehavior
	settingsPageEditor
	settingsPageWorkspace
	settingsPageCommands
	settingsPageAbout
	settingsPageSSHProfiles
	settingsPageCodeEditor
	settingsPageLSP
	settingsPageCache
	settingsPageHooks
	settingsPageLayout
	settingsPageIdentities
	settingsPageNetwork
	settingsPageTerminal
	settingsPageTerminalKero
)

func (a *app) openSettings() {
	a.loadGoLanguageServerDraft()
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.hunkWordingChoice = hunkWordingChoice(a.settings.HunkButtonWording)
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
	a.settingsUI.hunkWordingChoice = hunkWordingChoice(a.settings.HunkButtonWording)
	a.settingsUI.autoFetchChoice = a.settings.AutoFetchInterval
	if backgroundFetchCustomInterval(a.settingsUI.autoFetchChoice) {
		a.settingsUI.autoFetchChoice = backgroundFetchCustomChoice
	}
	if page != a.settingsUI.page {
		a.stopEditorShortcutRecording()
	}
	a.settingsUI.page = page
	if page == settingsPageHooks {
		a.hooksRun.git.loaded = false
		a.refreshGitHooks()
	}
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
	button.PopoverMenuButton(safeEvent(a.themeMenuItems))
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
								ui.Icon(trashIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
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
	m.Item(tr("Corners, edges & shadows")).OnClick(handler(func() { a.openSettingsSection(settingsPageLayout) }))
	m.Item(tr("Background effect")).OnClick(handler(func() {
		seekSetting("Background effect")
		a.openSettingsSection(settingsPageAppearance)
	}))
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
	a.stopKeyRecording()
	a.cacheRepositories.close()
	a.settingsUI.close()
	a.settingsUI.terminalFontFeaturesEditing = false
	a.closeTerminalPreview()
	a.closeSSHProfileForm()
	a.closeCustomLanguageServerForm()
	a.saveSettings()
	a.reopenAfterJJPath()
	a.returnToContainers()
}

// settingsModal is the preferences dialog: it sits over whatever page is
// showing, applies every change to the next frame, and stores it at once.
func (a *app) settingsModal() {
	// The dialogs that open from it, as the theme editor and cache management,
	// stack over Settings, which stays beneath them and leaves them the input.
	modalOverlay(func() bool { return a.settingsUI.open }, a.settingsDialog)
	// The Hooks page's dialogs float over Settings, which stays beneath them.
	modalOverlay(func() bool { return a.settingsUI.open && a.hookDialogOpen() }, a.hookDialog)
	a.cacheRepositoriesModal()
	a.settingsModifiedModal()
	a.terminalKeysModal()
	a.prefixKeysModal()
	a.terminalBackupsModal()
	a.integrationsModal()
	a.licensesModal()
	a.settingsImportModal()
	a.customCommandModal()
	a.customLanguageServerModal()
	a.editorFormatterModal()
	a.editorSnippetModal()
	a.commitTagsModal()
	a.commitTagRuleModal()
}

// settingsFormModal shows a form over Settings, which stays beneath it. The title
// and the close button stay while the form scrolls.
func (a *app) settingsFormModal(open func() bool, title func() string, close func(), form func()) {
	modalOverlay(func() bool { return a.settingsUI.open && open() }, func() {
		title := title()
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(close))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(680), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Overflow(s.Clip),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(18, 18, 14)).Children(func() {
					ui.Text(tr(title)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, close)
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1), s.Padding(0, 18, 18), s.Gap(14)).Children(form)
			})
		})
	})
}

// settingsMaxHeight is the most the dialog takes of a tall window. Below it the
// dialog is as high as the window lets it, so that its pages scroll little.
const settingsMaxHeight = 1100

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
	covered := func() bool {
		trackUI()
		return a.confirm != nil || a.ssh.hostKeyPrompt != nil || a.showSafetyJournalWarning || a.hookDialogOpen() || a.cacheRepositories.open ||
			a.settingsUI.modifiedOpen || a.settingsUI.terminalKeysOpen || a.settingsUI.prefixKeysOpen || a.settingsUI.terminalBackupsOpen || a.settingsUI.integrations.open || a.settingsUI.licensesOpen || a.settingsUI.customCommandFormOpen || a.lsp.customForm.Open || a.ssh.profileFormOpen || a.identity.formOpen ||
			a.settingsUI.themeEditorOpen || a.effectEditor.open || a.effectsManagerOpen || a.settingsUI.formatterForm.open || a.settingsUI.snippetForm.open || a.settingsUI.commitTagForm.open || a.settingsUI.commitTagsOpen || a.lfs.open || a.settingsUI.transfer.open
	}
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
			Style(s.Width(960), s.Height(s.Percent(95)), s.MaxWidth(s.Percent(94)), s.MaxHeight(settingsMaxHeight),
				s.Padding(22), s.Gap(18), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }),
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
		iconButton("Close settings", "Escape", closeIcon, nil, a.closeSettings).Style(s.Width(settingsControlHeight), s.Height(settingsControlHeight))
	})
}

// settingsBadge is the tinted square behind a heading's icon.
func settingsBadge(icon *ui.SVG, size, glyph, round, tint float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(tint)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + round)) })).Children(func() {
		ui.Icon(icon).Style(s.FontSize(glyph), s.TextColor(s.Palette.Accent))
	})
}

// settingsCard is the bordered ground of a group of settings.
func settingsCard(face, round float32) s.Attr {
	return s.Of(s.Background(s.Palette.Surface.Alpha(face)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + round)) }))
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

// settingsControlHeight is the one height of the settings dialog's fields and
// buttons, so a row of them lines up whatever each is made of.
const settingsControlHeight float32 = 26

// settingsOptionButton is one of a row of choices: the chosen one takes the
// look of a primary button.
func settingsOptionButton(label string, chosen func() bool) ui.Element {
	return navButton(label).Style(s.Height(settingsControlHeight), restyled(func(t *ui.Theme) s.Attr {
		if !chosen() {
			return s.Attr{}
		}
		return s.Of(s.Background(onColor(t)), s.TextColor(t.AccentText), s.BorderColor(onColor(t)),
			s.Hover(s.Background(onHover(t))), s.Pressed(s.Background(onHover(t))))
	}))
}

// settingsGroup titles a block of related settings.
func settingsGroup(icon *ui.SVG, title, hint string, actions ...func()) {
	settingsGroupInfo(icon, title, hint, nil, actions...)
}

// settingsGroupInfo is settingsGroup with more to read behind an info badge.
func settingsGroupInfo(icon *ui.SVG, title, hint string, info []string, actions ...func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(0, 0, 5)).Children(func() {
		settingsBadge(icon, 30, 15, 2, 0.1)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				revealSetting(ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold)), title)
				if len(info) > 0 {
					infoBadge(title, info...)
				}
			})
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
	collapsed := func() bool { trackUI(); return a.settingsUI.navCollapsed }
	nav := func() {
		ui.Column().Style(s.NoShrink(true), s.MinHeight(0), s.Height(s.Fill), s.Gap(4), s.Padding(7),
			s.Background(s.Palette.Surface.Alpha(0.55)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 6)) }),
			s.Dynamic(func() s.Attr {
				if collapsed() {
					return s.Width(58)
				}
				return s.Width(s.Fill)
			})).Children(func() {
			// The same fold as the workspace sidebar: the header's toggle
			// shrinks the list to its icons and brings the names back.
			ui.DynamicOn(live(collapsed), func(folded bool) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(2, 2, 6)).Children(func() {
					if !folded {
						ui.Text(tr("PREFERENCES")).Style(smallText(3), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.Padding(0, 6))
					} else {
						ui.Spacer().Style(s.Grow(1))
					}
					label := "Collapse settings menu"
					if folded {
						label = "Expand settings menu"
					}
					paneCollapseButton(&a.settingsUI.navCollapsed, label)
					if folded {
						ui.Spacer().Style(s.Grow(1))
					}
				})
			})
			// In a short window the pages scroll under the fixed header,
			// rather than running over the dialog's title.
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				// The focus ring reaches 3 DIPs past a button; the scroll area clips
				// what goes beyond its edge, so the list keeps that room.
				// Room that is left in a tall window goes between the pages.
				ui.Column().Style(s.Width(s.Fill), s.MinHeight(s.Percent(100)), s.Gap(0), s.Padding(4), s.NoShrink(true)).Children(func() {
					a.settingsNavHeading("Look")
					a.settingsPageButton(settingsPageAppearance, themeIcon, "Appearance")
					a.settingsPageButton(settingsPageLayout, layoutIcon, "Layout & density")
					a.settingsPageButton(settingsPageTypography, fontIcon, "Text & fonts")
					settingsNavRoom(3, 40)
					a.settingsNavHeading("Work")
					a.settingsPageButton(settingsPageWorkspace, worktreesIcon, "Workspace")
					a.settingsPageButton(settingsPageBehavior, commitIcon, "Behavior")
					a.settingsPageButton(settingsPageEditor, fileCodeIcon, "Editor")
					a.settingsPageButton(settingsPageTerminal, terminalIcon, "Terminal")
					a.settingsPageButton(settingsPageTerminalKero, terminalIcon, "Terminal (Kero)")
					a.settingsPageButton(settingsPageLSP, languageServerOnlineIcon, "LSP")
					settingsNavRoom(3, 40)
					a.settingsNavHeading("Git & tools")
					// Hooks check a Git push or commit; jj never runs them.
					ui.Show(liveBool(func() bool { return !a.jjMode() }), func() {
						a.settingsPageButton(settingsPageHooks, hookIcon, "Hooks")
					})
					a.settingsPageButton(settingsPageIdentities, identityIcon, "Git identities")
					a.settingsPageButton(settingsPageSSHProfiles, remotesIcon, "SSH profiles")
					a.settingsPageButton(settingsPageCommands, commandIcon, "Commands")
					settingsNavRoom(3, 40)
					a.settingsNavHeading("App")
					a.settingsPageButton(settingsPageCache, trashIcon, "Storage & cache")
					a.settingsPageButton(settingsPageNetwork, plugIcon, "Network")
					a.settingsPageButton(settingsPageAbout, infoIcon, "About")
				})
			})
		})
	}
	pages := func() {
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		ui.DynamicOn(live(func() int { return a.settingsUI.page }), func(page int) {
			if page == settingsPageLSP {
				// Its catalog scrolls by itself, down to the foot of the page.
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(0), s.Height(s.Fill), s.Gap(12), s.Padding(3, 8, 0, 4)).Children(a.languageServerCatalog)
				return
			}
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(0), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(3, 8, 12, 4), s.NoShrink(true)).Children(func() {
					a.settingsPage(page)
				})
			})
		})
	}
	if a.settingsUI.navWidth == 0 {
		a.settingsUI.navWidth = settingsNavWidth
	}
	// Folded to its icons the list is a fixed strip; open, its width is the
	// user's to drag.
	ui.DynamicOn(live(collapsed), func(folded bool) {
		if folded {
			ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
				nav()
				pages()
			})
			return
		}
		paneSplitLimited(settingsNavMin, settingsNavMax, &a.settingsUI.navWidth, false, false, paneSecondMinWidth,
			func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(0, 9, 0, 0)).Children(nav)
			},
			func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(9), s.Padding(0, 0, 0, 0)).Children(pages)
			})
	})
}

// The width of the settings page list, and the least and most it can be dragged to.
const (
	// The list itself is 176 wide, as it was before it could be dragged; the
	// pane also holds the 9 of room beside the divider.
	settingsNavWidth float32 = 176 + 9
	settingsNavMin   float32 = 150 + 9
	settingsNavMax   float32 = 320 + 9
)

func (a *app) settingsPage(page int) {
	switch page {
	case settingsPageTypography:
		a.typographySettings()
	case settingsPageLayout:
		a.layoutSettings()
	case settingsPageBehavior:
		a.behaviorSettings()
	case settingsPageEditor, settingsPageCodeEditor:
		a.codeEditorSettings()
	case settingsPageWorkspace:
		a.workspaceSettings()
	case settingsPageTerminal:
		a.terminalSettings()
	case settingsPageCommands:
		a.commandsSettings()
	case settingsPageHooks:
		if a.jjMode() {
			a.behaviorSettings()
			return
		}
		a.hooksSettings()
	case settingsPageIdentities:
		a.identitySettings()
	case settingsPageSSHProfiles:
		a.sshProfileSettings()
	case settingsPageAbout:
		settingsSection(a.aboutSettings)
	case settingsPageCache:
		settingsSection(a.cacheSettings)
		settingsSection(a.settingsTransferSettings)
	case settingsPageNetwork:
		settingsSection(a.networkSettings)
	case settingsPageTerminalKero:
		a.terminalKeroSettings()
	default:
		a.appearanceSettings()
	}
}

// settingsNavHeading is a small title over a group of pages in the sidebar. A
// folded sidebar shows only icons, so it shows a thin rule there instead.
func (a *app) settingsNavHeading(title string) {
	ui.DynamicOn(live(func() bool { return a.settingsUI.navCollapsed }), func(folded bool) {
		if folded {
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Margin(2, 0), s.Background(s.Palette.Border))
			return
		}
		ui.Text(tr(title)).Style(smallText(3), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Padding(3, 6, 0))
	})
}

// settingsNavRoom takes a share of the height the list of pages has left, up to
// most, and nothing when it has none.
func settingsNavRoom(share, most float32) {
	ui.Box().Style(s.Height(0), s.Grow(share), s.MaxHeight(most))
}

func (a *app) settingsPageButton(page int, icon *ui.SVG, label string) {
	settingsNavRoom(1, 14)
	selected := func() bool {
		return a.settingsUI.page == page || page == settingsPageEditor && a.settingsUI.page == settingsPageCodeEditor
	}
	button := navButtonBase().Label(trf("%s settings", tr(label))).Checked(liveBool(selected))
	folded := func() bool { trackUI(); return a.settingsUI.navCollapsed }
	button.Tooltip(live(func() string {
		if folded() {
			return tr(label)
		}
		return ""
	}))
	button.Style(s.Width(s.Fill), s.Height(32), s.Padding(6, 10), s.Gap(10), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if folded() {
				return s.Justify(s.Center)
			}
			return s.Justify(s.Start)
		}),
		restyled(func(t *ui.Theme) s.Attr {
			if selected() {
				return s.Of(s.Radius(chromeRadius(t.Radius+2)), s.Background(onColor(t)), s.TextColor(t.AccentText),
					s.Hover(s.Background(onHover(t))))
			}
			return s.Of(s.Radius(chromeRadius(t.Radius+2)), s.Hover(s.Background(t.SurfaceHover)))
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
		ui.Icon(icon).Style(s.FontSize(16), s.NoShrink(true))
		ui.Show(liveBool(func() bool { return !folded() }), func() {
			ui.Text(tr(label)).Style(s.Grow(1), s.SingleLine(true))
		})
	})
}

func (a *app) cacheSettings() {
	// Measured as the page shows, and again after the cache was cleared.
	ui.Watch(func() bool {
		trackUI()
		return !a.cacheUsage.loaded && !a.cacheUsage.loading && !a.cacheCleanupBusy
	}, func(_, _ bool) { a.ensureCacheUsage() })
	totalDescription := "Disk space used by everything the application can recreate: search indexes, avatars and author lists. Clear cache removes exactly these."
	busy := func() bool { return a.cacheCleanupBusy }
	settingsSection(func() {
		settingsGroup(trashIcon, "Cache", "Everything the application keeps on disk, where it is, and what can be cleared", func() {
			iconButton("Manage repositories", "Choose which recent repository's search index to clear",
				searchIcon, busy, a.openRepositoryCaches)
		}, func() {
			iconButton("Refresh cache size", "Remeasure every folder listed below", refreshIcon,
				func() bool { return a.cacheUsage.loading || a.cacheCleanupBusy }, a.refreshCacheUsage)
		}, func() {
			iconButton("Clear cache", "Delete ALL search indexes, avatars and author lists across every project. They are recreated when needed. Your work, settings and safety copies are kept.",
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
				a.cacheInventoryRows(totalDescription)
			}
		})
		a.indexLimitSelect()
		a.largeFileIndexSelect()
		a.clearEverythingRow()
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
// Flit index. Repositories over it cannot be searched.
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
	const description = "The most source content one repository may put into its search index. Larger repositories cannot be searched."
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
		revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
		cacheInfoBadge(label, description)
		ui.Spacer()
		recordedInput(selectField(choice, options)).Label(tr("Index size limit per repository")).Style(s.Width(130))
	})
}

func (a *app) largeFileIndexSelect() {
	labels := []string{tr("Off"), indexLimitLabel(1), indexLimitLabel(2)}
	values := []int{-1, 1, 0}
	choice := bindFunc(func() string { return labels[max(0, slices.Index(values, a.settings.FlitLargeFileGiB))] }, func(label string) {
		i := slices.Index(labels, label)
		if i < 0 || values[i] == a.settings.FlitLargeFileGiB {
			return
		}
		a.settings.FlitLargeFileGiB = values[i]
		a.settingsChanged()
		a.refreshLargeFileSettings()
	})
	const label = "Large file search"
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinHeight(36)).Children(func() {
		revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
		cacheInfoBadge(label, "Files over 8 MiB use a separate read-only block index within the repository budget.")
		ui.Spacer()
		recordedInput(selectField(choice, labels)).Label(tr(label)).Style(s.Width(130))
	})
}

func (a *app) refreshLargeFileSettings() {
	if a.code.searchIndex.live != nil || a.code.searchIndex.busy {
		a.resetCodeSearchIndex()
		a.ensureCodeSearchIndex()
		if a.code.searchSubmitted != "" {
			a.beginCodeSearch()
		}
	}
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
	a.refreshLargeFileSettings()
	// A repository that was over the old budget may fit this one: look again.
	if state := &a.code.searchIndex; state.status == flit.StatusUnavailable {
		state.status = flit.StatusMissing
		state.requested = false
		a.ensureCodeSearchIndex()
	}
}

// cacheInfoBadge is the round (i) beside a title. The explanation shows when the
// pointer rests on it, and stays on screen when it is clicked, so that it can be
// read at leisure and on a touch screen.
func cacheInfoBadge(label, description string) { infoBadge(label, tr(description)) }

// infoBadge is cacheInfoBadge for paragraphs that are translated already.
func infoBadge(label string, paragraphs ...string) {
	shown := new(bool)
	open := bind(shown)
	badge := ui.Box().Role(ui.RoleButton).Label(trf("%s information", tr(label))).Tooltip(strings.Join(paragraphs, "\n\n")).
		Style(s.Width(20), s.Height(20), cornerRadius(10), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(s.Palette.Accent.Alpha(0.08)), s.Hover(s.Background(s.Palette.Accent.Alpha(0.2))))
	badge.HasPopup(ui.PopupDialog).Expanded(open).OnClick(handler(func() { open.Set(!open.Peek()) }))
	badge.Children(func() {
		ui.Icon(infoIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
	})
	ui.Popover(badge, open, func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr(label)).Style(tipCardStyle(), s.Width(300), s.Gap(6)).Children(func() {
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
			for _, text := range paragraphs {
				ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		})
	})
}

// tipCardStyle is the look of the explanations: a raised card with a hairline
// border and a soft shadow, not a bare dark box.
func tipCardStyle() s.Attr {
	return s.Of(s.Padding(10, 12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.Text), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.28)}))
}

func (a *app) appearanceSettings() {
	settingsSection(func() {
		settingsGroup(themeIcon, "Appearance", "Color, language, and your Home screen")
		settingRow("Language", "Language of the interface", a.languageSelect)
		settingRow("Theme", "Palettes for the whole window", func() {
			a.themeSelectButton()
			iconTextButton("Customize", "Build your own theme with a color picker", themeIcon, false, a.openThemeEditor)
		})
		settingRow("Accent color", "Buttons and highlights", a.accentPicker)
		settingRow("Working color", "The progress line, spinner and text of running work", a.workingColorPicker)
		hasImage := live(func() bool { return a.settings.HomeBackgroundPath != "" })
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
		ui.Show(live(func() bool { return hasImage() || knownBackdrop(a.settings.BackdropEffect) }), func() {
			opacity("Panel opacity", "How solid the panels are over the effect, and those of Home over the image too", "Panel opacity",
				"Adjust the panels' opacity", 0, &a.settings.HomePanelOpacity,
				func() float64 { return normalizeHomePanelOpacity(a.settings.HomePanelOpacity) })
		})
		ui.Divider()
		settingRow("Background effect", "An animated scene behind the window", a.backdropSelect)
		a.customEffectNote()
		ui.Show(live(func() bool { return knownBackdrop(a.settings.BackdropEffect) }), func() {
			settingRow("Effect in light themes", "The effects are made for dark themes", func() {
				settingsSwitch("Show in light themes", "Off hides the effect while the theme is light",
					bindFunc(func() bool { return a.settings.BackdropInLight }, func(on bool) {
						a.settings.BackdropInLight = on
						a.settingsChanged()
					}))
			})
			ui.Show(live(func() bool { return a.settings.BackdropInLight }), func() {
				day := func() float64 { return a.backdropTune().day(a.settings.BackdropEffect) }
				settingRow("Strength in light themes", "100% shows the effect in full, less lets the light page through", func() {
					ui.Text(live(func() string { return fmt.Sprintf("%.0f%%", day()*100) })).
						Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
					recordedInput(ui.Slider(bindFunc(day, func(v float64) {
						a.tuneBackdrop(func(tune *backdropTune) { tune.Day = &v })
					}), minDay, maxDay)).Step(0.05).Label(tr("Strength in light themes")).Style(s.Width(180))
				})
			})
			settingRow("Animate when unfocused", "Keep the effect moving while you work in another window", func() {
				settingsSwitch("Keep moving", "Off saves power: the effect pauses until you come back",
					bindFunc(func() bool { return !a.settings.BackdropRests }, func(on bool) {
						a.settings.BackdropRests = !on
						a.settingsChanged()
					}))
			})
		})
		a.sceneSettings()
		ui.Show(live(func() bool { return a.settings.BackdropEffect == "stars" }), func() {
			settingRow("Star motion", "Drift across the window, or come toward you as you fly on through space", func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					motion := func(name string, flies bool) {
						settingsOptionButton(tr(name), func() bool { return a.settings.StarFlight == flies }).Label(tr("Star motion") + ": " + tr(name)).
							OnClick(handler(func() {
								a.settings.StarFlight = flies
								a.settingsChanged()
							}))
					}
					motion("Drift", false)
					motion("Fly forward", true)
				})
			})
			settingRow("Star speed", "How fast the stars move and twinkle", func() {
				ui.Text(live(func() string { return fmt.Sprintf("%.2f×", normalizeStarSpeed(a.settings.StarSpeed)) })).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return normalizeStarSpeed(a.settings.StarSpeed) }, func(v float64) {
					a.settings.StarSpeed = v
					a.settingsChanged()
				}), minStarSpeed, maxStarSpeed)).Step(0.25).Label(tr("Star speed")).Style(s.Width(180))
			})
			ui.Show(live(func() bool { return !a.settings.StarFlight }), func() {
				settingRow("Star direction", "Which way the stars drift", func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
						for _, way := range starDirections {
							directionButton(way, func() bool { return starDirectionFor(a.settings.StarDirection).id == way.id }, func() {
								a.settings.StarDirection = way.id
								a.settingsChanged()
							})
						}
					})
				})
			})
		})
		ui.Show(live(func() bool { return a.settings.BackdropEffect == "rain" }), func() {
			settingRow("Rain direction", "Which way the wind blows the rain", func() {
				ui.Text(live(func() string { return rainAngleText(normalizeRainAngle(a.settings.RainAngle)) })).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return normalizeRainAngle(a.settings.RainAngle) }, func(v float64) {
					a.settings.RainAngle = &v
					a.settingsChanged()
				}), -maxRainAngle, maxRainAngle)).Step(1).Label(tr("Rain direction")).Style(s.Width(180))
			})
			settingRow("Lightning", "A soft light far off in the clouds now and then", func() {
				settingsSwitch("Show lightning", "Leave it off if flickering light bothers you",
					bindFunc(func() bool { return a.settings.RainLightning }, func(on bool) {
						a.settings.RainLightning = on
						a.settingsChanged()
					}))
			})
			settingRow("Rain speed", "How fast the drops fall", func() {
				ui.Text(live(func() string {
					return fmt.Sprintf("%.2f×", normalizeRain(a.settings.RainSpeed, minRainSpeed, maxRainSpeed))
				})).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return normalizeRain(a.settings.RainSpeed, minRainSpeed, maxRainSpeed) }, func(v float64) {
					a.settings.RainSpeed = v
					a.settingsChanged()
				}), minRainSpeed, maxRainSpeed)).Step(0.25).Label(tr("Rain speed")).Style(s.Width(180))
			})
			settingRow("Rain amount", "From a few drops up to a downpour", func() {
				ui.Text(live(func() string {
					return fmt.Sprintf("%.2f×", normalizeRainAmount(a.settings.RainAmount))
				})).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return normalizeRainAmount(a.settings.RainAmount) }, func(v float64) {
					a.settings.RainAmount = v
					a.settingsChanged()
				}), minRainAmount, maxRainAmount)).Step(0.25).Label(tr("Rain amount")).Style(s.Width(180))
			})
			settingRow("Rain bounce", "How high the drops splash", func() {
				ui.Text(live(func() string {
					return fmt.Sprintf("%.2f×", normalizeRainBounce(a.settings.RainBounce))
				})).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return normalizeRainBounce(a.settings.RainBounce) }, func(v float64) {
					a.settings.RainBounce = v
					a.settingsChanged()
				}), minRainBounce, maxRainBounce)).Step(0.25).Label(tr("Rain bounce")).Style(s.Width(180))
			})
			a.rippleSlider("Ripple size", "How far the rings spread", &a.settings.RippleSize, normalizeRipple, maxRipple)
			a.rippleSlider("Ripple height", "How open the rings look", &a.settings.RippleHeight, normalizeRipple, maxRipple)
			a.rippleSlider("Ripple brightness", "How clearly the rings show", &a.settings.RippleBrightness, normalizeRipple, maxRipple)
			a.rippleSlider("Ripple depth", "How far the rings sink into the floor", &a.settings.RippleDepth, normalizeRippleDepth, maxRippleDepth)
			settingRow("Ripple rings", "How many rings follow one another", func() {
				ui.Text(live(func() string { return strconv.Itoa(normalizeRippleRings(a.settings.RippleRings)) })).
					Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return float64(normalizeRippleRings(a.settings.RippleRings)) }, func(v float64) {
					a.settings.RippleRings = int(math.Round(v))
					a.settingsChanged()
				}), 1, maxRippleRings)).Step(1).Label(tr("Ripple rings")).Style(s.Width(180))
			})
		})
		ui.Divider()
		settingRow("Home background", "Images behind the repository picker. Up to three are kept; click one to show it.", func() {
			a.homeImageTiles()
		})
		ui.Show(live(func() bool { return hasImage() && !a.settings.HomeBackgroundDisabled }), func() {
			settingRow("Home image in tabs", "The Home image behind open repositories too", func() {
				settingsSwitch("Show in open repositories", "Off keeps the image to Home",
					bindFunc(func() bool { return a.settings.HomeBackgroundInTabs }, func(on bool) {
						a.settings.HomeBackgroundInTabs = on
						a.settingsChanged()
					}))
			})
		})
		ui.Show(hasImage, func() {
			opacity("Background opacity", "How strongly the Home image shows", "Home image opacity",
				"Adjust the Home image's opacity", 0.05, &a.settings.HomeBackgroundOpacity,
				func() float64 { return a.settings.HomeBackgroundOpacity })
		})
	})
}

// The size of a Home image in Settings.
const homeTileWidth, homeTileHeight float32 = 104, 66

// homeTileFrame is the frame of a tile that can be chosen.
func homeTileFrame(chosen bool) s.Attr {
	border := s.Transparent
	if chosen {
		border = s.Palette.Accent
	}
	return s.Of(s.Width(homeTileWidth), s.Height(homeTileHeight), s.NoShrink(true), s.Padding(2), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(2), s.BorderColor(border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
}

// homeImageTiles are no image and the kept ones, the choice framed, and a place to
// add another while there is room.
func (a *app) homeImageTiles() {
	ui.DynamicOn(live(func() int { return len(homeImages(a.settings)) }), func(count int) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
			if count > 0 {
				a.noHomeImageTile()
			}
			for i := range count {
				a.homeImageTile(i)
			}
			if count < maxHomeImages {
				navButtonBase().Label(tr("Choose image")).Tooltip(tr("Choose a PNG, JPEG, GIF, WebP, or BMP image, up to 10 MiB")).
					Style(s.Width(homeTileWidth), s.Height(homeTileHeight), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
						s.TextColor(s.Palette.TextMuted), settingsCard(0.6, 4), s.BorderStyle(s.Dashed),
						s.Hover(s.TextColor(s.Palette.Accent), s.BorderColor(s.Palette.Accent))).
					Children(func() { ui.Icon(plusIcon).Style(s.FontSize(18)) }).
					OnClick(handler(func() { a.browseHomeBackground("") }))
			}
		})
	})
}

// noHomeImageTile turns the image off, keeping those there are.
func (a *app) noHomeImageTile() {
	ui.DynamicOn(live(func() bool { return a.settings.HomeBackgroundDisabled }), func(off bool) {
		navButtonBase().Label(tr("Show no image")).Tooltip(tr("Turn the Home background off; the kept images stay")).
			Selected(off).Style(homeTileFrame(off)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
				settingsCard(1, 2), s.TextColor(s.Palette.TextMuted)).Children(func() {
				ui.Icon(noneIcon).Style(s.FontSize(16))
				ui.Text(tr("None")).Style(s.FontSize(11), s.SingleLine(true))
			})
		}).OnClick(handler(func() {
			a.settings.HomeBackgroundDisabled = true
			a.saveSettings()
		}))
	})
}

// homeImageTile is one kept image. A click shows it; under the pointer it darkens
// and offers to replace or remove it.
func (a *app) homeImageTile(i int) {
	type tile struct {
		path  string
		image *ui.Bitmap
		// last is the one shown, or that was before the image was turned off.
		last, chosen bool
	}
	ui.DynamicOn(live(func() tile {
		images := homeImages(a.settings)
		if i >= len(images) {
			return tile{}
		}
		c := tile{path: images[i], last: images[i] == a.settings.HomeBackgroundPath}
		c.chosen = c.last && !a.settings.HomeBackgroundDisabled
		// The last one is there already, decoded for Home.
		if c.image = a.settingsUI.homeThumbs[c.path]; c.image == nil && c.last {
			c.image = a.homePicture()
		}
		return c
	}), func(c tile) {
		if c.path == "" {
			return
		}
		inner := themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) })
		// The buttons are over the image's own, not in it: a button cannot hold
		// another. They are in the corner, out of the way of a click to switch.
		ui.Box().Group().Style(s.Width(homeTileWidth), s.Height(homeTileHeight), s.NoShrink(true)).Children(func() {
			button := navButtonBase().Label(trf("Show image %d", i+1)).Tooltip(c.path).Selected(c.chosen).Style(homeTileFrame(c.chosen))
			button.Children(func() {
				if c.image == nil {
					ui.Icon(fileImageIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
					return
				}
				picture := ui.Image(c.image).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), inner)
				if c.last {
					picture.Role(ui.RoleImage).Label(tr("Home background preview"))
				}
			}).OnClick(handler(func() { a.showHomeImage(c.path) }))
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(4), s.Top(4), s.Right(4), s.Bottom(4), inner,
				s.Background(s.Hex("#000000").Alpha(0.45)), s.Opacity(0), s.GroupHover(s.Opacity(1)))
			ui.Row().Style(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Gap(4)).Children(func() {
				action := func(label string, icon *ui.SVG, over s.Color, run func()) {
					navButtonBase().Label(label).Tooltip(label).
						Style(s.Width(24), s.Height(24), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), cornerRadius(6),
							s.TextColor(s.Hex("#ffffff")), s.Background(s.Hex("#000000").Alpha(0.55)), s.Hover(s.Background(over)),
							s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1))).
						Children(func() { ui.Icon(icon).Style(s.FontSize(13)) }).
						OnClick(handler(run))
				}
				action(trf("Replace image %d", i+1), swapIcon, s.Palette.Accent, func() { a.browseHomeBackground(c.path) })
				action(trf("Remove image %d", i+1), trashIcon, s.Palette.Danger, func() { a.removeHomeImage(c.path) })
			})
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

// settingNumber is a row with a number stepper bound to a setting.
func (a *app) settingNumber(label, hint string, value *float64, lo, hi, step float64) {
	settingRow(label, hint, func() {
		recordedInput(ui.NumberInput(bindFunc(func() float64 { return *value }, func(v float64) {
			*value = v
			a.settingsChanged()
		}), lo, hi, step).Element).Label(trf("%s settings", tr(label))).Style(s.Height(settingsControlHeight))
	})
}

// layoutSettings is the page of how panels are shaped and spaced: the surface
// style, and the density of controls and lists.
func (a *app) layoutSettings() {
	number := a.settingNumber
	settingsSection(func() {
		settingsGroup(layoutIcon, "Layout & density", "Shape, spacing and edges of the panels and controls")
		ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
			typographyGroup("Surface", "Rounding, edges and the space between panels", func() {
				number("Corner radius", "Button and panel rounding", &a.settings.Radius, 0, 20, 1)
				surfaceStyle := func(label, hint string, value *string) {
					settingRow(label, hint, func() {
						choice := bindFunc(func() int {
							switch *value {
							case "on":
								return 1
							case "off":
								return 2
							}
							return 0
						}, func(v int) {
							*value = []string{"", "on", "off"}[v]
							a.settingsChanged()
						})
						recordedInput(ui.Segmented(choice, tr("Theme"), tr("On"), tr("Off")).Element).Label(tr(label))
					})
				}
				surfaceStyle("Square corners", "Sharp corners on every control and panel, whatever the corner radius", &a.settings.SquareCorners)
				surfaceStyle("Raised edges", "A light and a dark edge that make buttons and panels look raised", &a.settings.Bevel)
				surfaceStyle("Button borders", "An outline around every icon button", &a.settings.ButtonBorders)
				surfaceStyle("Panel shadows", "A soft shadow under the panes", &a.settings.Shadows)
				settingRow("Panel gap", "Space between two panels, in pixels", func() {
					// Until it is set, the field shows the gap the theme gives.
					value := bindFunc(func() float64 {
						if a.settings.IslandGap > 0 {
							return float64(a.settings.IslandGap)
						}
						return math.Round(float64(cardGap()))
					}, func(v float64) {
						a.settings.IslandGap = int(math.Round(v))
						a.settingsChanged()
					})
					recordedInput(ui.NumberInput(value, 1, maxIslandGap, 1).Element).Label(trf("%s settings", tr("Panel gap"))).Style(s.Height(settingsControlHeight))
				})
			})
			typographyGroup("Density", "How much room controls and lists take", func() {
				number("Interface spacing", "Padding inside and between controls", &a.settings.Spacing, 2, 10, 1)
				number("List row height", "Height of each row in the Changes and Editor file lists", &a.settings.ListRowHeight, minListRowHeight, maxListRowHeight, 1)
				number("Author picture size", "Size of the author's picture on commits, branches, stashes, pull requests, issues and the user banner", &a.settings.AvatarSize, minAvatarSize, maxAvatarSize, 1)
			})
		})
	})
}

// settingFontWeight is a row with a stepper for how heavy text is.
func (a *app) settingFontWeight(label, hint string, value *int) {
	settingRow(label, hint, func() {
		recordedInput(ui.NumberInput(bindFunc(func() float64 { return float64(*value) }, func(v float64) {
			*value = normalizeFontWeight(int(v), defaultFontWeight)
			a.settingsChanged()
		}), 100, 900, 100).Element).Label(trf("%s settings", tr(label))).Style(s.Height(settingsControlHeight))
	})
}

// settingFont is a row with a search among the installed families.
func (a *app) settingFont(label, hint, name string, value *string) {
	settingRow(label, hint, func() {
		field := ui.Combobox(bindFunc(func() string { return *value }, func(v string) {
			*value = v
			a.settingsChanged()
		}), live(func() []string { return fontChoices(*value) }))
		field.Label(tr(name)).Style(s.Grow(1))
		recordedInput(sunken(field.Element))
	})
}

func (a *app) typographySettings() {
	number, weight, font := a.settingNumber, a.settingFontWeight, a.settingFont
	settingsSection(func() {
		settingsGroup(fontIcon, "Text & fonts", "Fonts and sizes for the interface, code and diffs")
		tab := a.typographyTabSignal()
		recordedInput(ui.Tabs(tab, tr("Interface"), tr("Code buffers"), tr("Diff")).Element).Label(tr("Typography group"))
		ui.TabPanels(tab, func() {
			ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
				typographyGroup("Interface", "Menus, labels, and controls", func() {
					number("Interface font size", "Text size in controls and panes", &a.settings.FontSize, 9, 26, 1)
					font("Interface font", "System is the desktop's font", "Search interface fonts", &a.settings.Font)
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
		settingsGroup(layersIcon, "Repositories", "")
		ui.Column().Style(s.Gap(12), s.Padding(15), settingsCard(0.55, 5)).Children(func() {
			settingRow("Open repositories at most", "How many repositories one window can hold in tabs. Tabs that are not on screen give their memory back and are read again when you return.", func() {
				limit := func() int { return normalizeRepositoryLimit(a.settings.RepositoryLimit) }
				ui.Text(live(func() string { return strconv.Itoa(limit()) })).Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return float64(limit()) }, func(v float64) {
					a.settings.RepositoryLimit = int(math.Round(v))
					a.settingsChanged()
				}), leastRepositoryTabs, mostRepositoryTabs)).Step(5).Label(tr("Open repositories at most")).Style(s.Width(180))
			})
			settingRow("Recent repositories at most", "How many recent repositories are remembered. Pinned ones and those under More always stay. With a lower number, the oldest leave the list the next time you open a repository.", func() {
				limit := func() int { return normalizeRecentLimit(a.settings.RecentLimit) }
				ui.Text(live(func() string { return strconv.Itoa(limit()) })).Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
				recordedInput(ui.Slider(bindFunc(func() float64 { return float64(limit()) }, func(v float64) {
					a.settings.RecentLimit = int(math.Round(v))
					a.settingsChanged()
				}), leastRecentRepositories, mostRecentRepositories)).Step(5).Label(tr("Recent repositories at most")).Style(s.Width(180))
			})
			settingRow("Recent repositories in view", "How many recent repositories Home shows before the list scrolls. Auto shows as many as the window has room for.", func() {
				visible := func() int { return normalizeRecentVisible(a.settings.RecentVisible) }
				ui.Text(live(func() string {
					if visible() == 0 {
						return tr("Auto")
					}
					return strconv.Itoa(visible())
				})).Style(s.TextColor(s.Palette.TextMuted), s.MinWidth(42), s.SingleLine(true))
				recordedInput(ui.Slider(bindFunc(func() float64 { return float64(visible()) }, func(v float64) {
					a.settings.RecentVisible = int(math.Round(v))
					a.settingsChanged()
				}), 0, mostRecentVisible)).Step(1).Label(tr("Recent repositories in view")).Style(s.Width(180))
			})
		})
		ui.Box().Style(s.Height(6))
	})
	group := func(icon *ui.SVG, title string, rows func()) {
		settingsSection(func() {
			settingsGroup(icon, title, "")
			ui.Column().Style(s.Gap(12), s.Padding(15), settingsCard(0.55, 5)).Children(rows)
			ui.Box().Style(s.Height(6))
		})
	}
	group(splitIcon, "Diffs", func() {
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
		settingRow("Words on a change's buttons", "Name the two buttons that appear on a change in the Changes diff", func() {
			choice := bindFunc(func() int { return a.settingsUI.hunkWordingChoice }, func(v int) {
				a.settingsUI.hunkWordingChoice = v
				a.settings.HunkButtonWording = hunkWordingForChoice(v)
				a.settingsChanged()
			})
			recordedInput(ui.Segmented(choice, tr("Stage / Discard"), tr("Keep / Revert")).Element).
				Label(tr("Words on a change's buttons")).
				Tooltip(tr("Keep and Revert, or the Git words Stage and Discard, on the buttons of a change"))
		})
		ui.Divider()
		field("Show diffs side by side", &a.settings.DiffSplit)
		inverted("Show tabs above diffs", "The files you have open, above the diff of Changes, commits and comparisons. Turn it off to give the code more room.", &a.settings.HideDiffTabs)
		preference("Wrap long diff lines", "", func() bool { return a.settings.DiffWrap }, func(on bool) {
			a.settings.DiffWrap, a.settings.DiffWrapConfigured = on, true
		})
		field("Mark moved lines in diffs", &a.settings.ShowMovedLines)
		field("Fold diffs by function", &a.settings.DiffFoldFunctions)
	})
	group(graphIcon, "Commits", func() {
		preference("Open the Graph on every branch", "The Graph shows all branches when it opens, not only the one checked out. History always shows the checked-out branch.",
			func() bool { return a.settings.GraphAllBranches }, func(on bool) {
				a.settings.GraphAllBranches = on
				a.applyGraphDefaultScope()
			})
		inverted("Show commit types as tags", "The type a commit starts with, such as feat: or fix:, becomes a colored tag wherever commits are listed or opened. Turn it off to read commits as they were written.", &a.settings.HideCommitTypeTags)
		inverted("Show line changes beside commits", "Six squares at the end of a commit in the lists, green for added and red for deleted lines. Turn it off and Git no longer counts the lines of each commit on screen, which is less work in a large repository or over SSH.", &a.settings.HideCommitLines)
		preference("Show every file of a commit", "A Files at this commit tab beside a commit's changes, with every file the repository had then. Turn it off to show only the diff.",
			func() bool { return !a.settings.HideCommitTree }, a.showCommitTree)
		ui.Divider()
		a.commitTagRuleSettings()
	})
	group(pushIcon, "Pull, push and fetch", func() {
		// What jj does not use is left out while a jj repository is open.
		ui.Show(liveBool(a.usesGit), func() {
			inverted("Review commits and files before pushing", "Show what a push will send, with its diffs, instead of a plain confirmation", &a.settings.SimplePushConfirm)
			inverted("Confirm before pulling", "Show what a pull will bring in before it runs. Off, a pull runs at once", &a.settings.PullWithoutAsking)
			inverted("Confirm before pushing", "Show a window before a push. Off, a push runs at once; its hooks still run", &a.settings.PushWithoutAsking)
		})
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
		ui.Show(liveBool(a.usesGit), func() {
			field("Prune stale remote-tracking branches on fetch", &a.settings.FetchPrune)
		})
	})
	group(fileIcon, "Files", func() {
		inverted("Highlight changed files and folders", "Color the names of uncommitted files, and the folders that hold them, in the Code file tree", &a.settings.NoHighlightChanges)
		inverted("Fold folders that hold only one folder", "", &a.settings.NoFoldSingleFolders)
		ui.Show(liveBool(a.usesGit), func() {
			field("Ignore untracked files", &a.settings.IgnoreUntracked)
		})
		preference("Show the line ending in the Editor", "Show whether a file's lines end in LF or CRLF in the Editor's header, where it can be converted. The palette's Convert line endings commands work either way.",
			func() bool { return a.settings.ShowLineEndings }, func(on bool) { a.settings.ShowLineEndings = on })
	})
	group(keyboardIcon, "Keyboard", func() {
		a.hotkeysSwitch()
		ui.Divider()
		a.windowShortcutSetting()
	})
	group(homeIcon, "Home and sidebar", func() {
		inverted("Show user banner", "Your Git name and email at the bottom of the workspace sidebar", &a.settings.HideUserBanner)
		inverted("Show email in user banner", "Show your Git email under your name in the user banner", &a.settings.HideUserBannerEmail)
		inverted("Show recent repositories", "Show the recently opened list on Home", &a.settings.HomeRecentHidden)
		inverted("Show email on Home", "Show your Git email beside the Git version at the bottom of Home", &a.settings.HideHomeEmail)
	})
	group(layoutIcon, "Window and system", func() {
		preference("Resume my workspace", "Reopen the repositories that were open when the app starts, and each one on its last page with its filters, selection and scroll position. Pinned tabs are always restored.",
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
		a.loginStartSetting()
		ui.Divider()
		a.desktopNotificationSettings()
		ui.Divider()
		inverted("Keep the computer awake during long work", "A clone, fetch, pull, push, file transfer or bisect test run is not cut short by sleep. The display may still turn off.", &a.settings.KeepAwakeOff)
	})
	group(historyIcon, "Safety and jj", func() {
		a.safetyJournalSetting()
		ui.Divider()
		inverted("Read jj repositories with jj", "", &a.settings.DisableJJ)
		settingsNote(tr("In a colocated jj repository, History shows the jj log and Reflog shows the jj operation log. Git actions that change history or the working copy are turned off. Fetch and tag actions are available. The change applies to repositories that you open after it."), 1).
			Style(s.MaxWidth(480))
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
	recordedInput(selectField(chosen, labels)).Label(tr("Background fetch interval")).
		Tooltip(tr("Choose a preset or enter a custom interval in minutes")).Style(s.Width(170))

	ui.Show(live(func() bool { return a.settingsUI.autoFetchChoice == backgroundFetchCustomChoice }), func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			minutes := bindFunc(func() float64 { return float64(a.settings.AutoFetchInterval) }, func(v float64) {
				a.settings.AutoFetchInterval = int(v)
				a.settings.AutoFetchConfigured = true
				a.settingsChanged()
			})
			recordedInput(ui.NumberInput(minutes, 1, 24*60, 1).Element).Label(tr("Custom fetch interval in minutes")).Style(s.Width(140), s.Height(settingsControlHeight))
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
				name := textInput(bind(&a.settingsUI.customEditorFormName))
				name.Placeholder(tr("Editor name")).Label(tr("Custom editor name")).Style(s.Grow(1)).AutoFocus()
				recordedField(name.Element)
			})
			settingRow("Command line", "Command and arguments", func() {
				input := textInput(bind(&a.settingsUI.customEditorFormCommand))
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
				navPrimaryButton(tr("Add")).Label(tr("Add editor")).OnClick(handler(a.submitCustomEditorForm))
			})
		})
	})
}

// editorPresetButton chooses an editor. One that can be deleted carries its own
// × inside the button: a bare glyph, without a border or a face, so the two read
// as one control.
func (a *app) editorPresetButton(preset editorPreset) {
	chosen := func() bool { return effectiveEditorCommand(a.settings.EditorCommand) == preset.Command }
	removable := preset.Command != builtInEditorCommand
	ui.Row().Children(func() {
		button := settingsOptionButton(tr(preset.Name), chosen)
		button.Tooltip(preset.Command).OnClick(handler(func() {
			a.settings.EditorCommand = preset.Command
			a.settingsChanged()
		}))
		if !removable {
			return
		}
		button.Style(s.Padding(0, 28, 0, 12))
		// Laid over the button's own padding, after it, so it takes its own clicks.
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(5), s.Align(s.Center)).Children(func() {
			remove := navButtonBase().Label(trf("Remove %s", preset.Name)).Tooltip(tr("Remove this editor"))
			remove.Style(s.Padding(3), s.Align(s.Center), s.Justify(s.Center))
			remove.OnClick(handler(func() { a.removeEditorPreset(preset) }))
			remove.Children(func() {
				ui.Icon(closeIcon).Style(s.FontSize(12), restyled(func(t *ui.Theme) s.Attr {
					if chosen() {
						return s.TextColor(t.AccentText)
					}
					return s.TextColor(t.Text)
				}))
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
				input := textInput(bindFunc(func() string { return a.settings.EditorCommand }, func(v string) {
					a.settings.EditorCommand = v
					a.settingsChanged()
				}))
				input.Placeholder(vsCodeEditorCommand).Label(tr("Editor command")).Style(s.Grow(1))
				recordedField(input.Element)
			})
		})
		settingRow("Presets", "Choose the editor buttons' destination", func() {
			ui.For(live(a.allEditorPresets), func(preset editorPreset) string { return preset.Name }, func(preset editorPreset) {
				a.editorPresetButton(preset)
			})
			flatIconButton("Add custom editor", "Add a custom external editor", plusIcon, 14, 4,
				func() bool { return a.settingsUI.customEditorFormOpen }, a.openCustomEditorForm).
				Style(s.Width(settingsControlHeight), s.Height(settingsControlHeight))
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
		a.errorLensSettings()
		ui.Divider()
		a.editorFormatterSettings()
		ui.Divider()
		a.editorSnippetSettings()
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
			recordedInput(sunken(field.Element))
		})
	}
	choice("Line numbers", "Absolute, relative, or hidden", &a.settings.EditorLineNumbers, []string{"on", "relative", "off"})
	settingsSwitch("Show whitespace markers", "Draw dots for indentation spaces and arrows for tabs without selecting them; the choice below says which", bindFunc(
		func() bool {
			return a.settings.EditorWhitespace != "selection" && a.settings.EditorWhitespace != "none"
		},
		func(on bool) {
			switch {
			case !on:
				a.settings.EditorWhitespace = "selection"
			case a.settings.EditorWhitespace == "selection" || a.settings.EditorWhitespace == "none":
				a.settings.EditorWhitespace = "boundary"
			}
			a.settingsChanged()
		}))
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
	a.editorRulerSettings()
	settingsSwitch("Complete words without a language server", "Suggests the words of the open files where no language server completes. Text and Markdown files wait for the completion shortcut.",
		bindFunc(func() bool { return !a.settings.EditorWordCompletionOff }, func(on bool) {
			a.settings.EditorWordCompletionOff = !on
			a.settingsChanged()
		}))
	settingsSwitch("Change a tag's start and end together", "Renames the matching HTML or JSX tag as you type, when the file's language server can.",
		bindFunc(func() bool { return !a.settings.EditorLinkedEditingOff }, func(on bool) {
			a.settings.EditorLinkedEditingOff = !on
			a.settingsChanged()
		}))
	settingsSwitch("Check spelling in Markdown", "Marks misspelled words in the Markdown editor with the system's dictionaries, where the system has them.",
		bindFunc(func() bool { return a.settings.MarkdownSpelling }, func(on bool) {
			a.settings.MarkdownSpelling = on
			a.settingsChanged()
		}))
	settingsSwitch("Load web videos in Markdown", "Loads the videos and sounds a Markdown file has on the web, such as GitHub's, as they come into view. When off, each loads when you press it.",
		bindFunc(func() bool { return !a.settings.MarkdownWebMediaOff }, func(on bool) {
			a.settings.MarkdownWebMediaOff = !on
			a.settingsChanged()
		}))
	a.autoSaveSettings()
	settingsSwitch("Format on save", "Formats a file you save with the shortcut, with its formatter command or language server. Auto-save does not format.",
		bindFunc(func() bool { return a.settings.EditorFormatOnSave }, func(on bool) {
			a.settings.EditorFormatOnSave = on
			a.settingsChanged()
		}))
	settingsSwitch("Organize imports on save", "Sorts the imports of a file you save with the shortcut and removes unused ones, when its language server can.",
		bindFunc(func() bool { return a.settings.EditorOrganizeImportsOnSave }, func(on bool) {
			a.settings.EditorOrganizeImportsOnSave = on
			a.settingsChanged()
		}))
	a.flitSearchSettings()
}

// errorLensSettings is Error Lens's own area: the switch, and a chip for each
// severity, any combination of which can be shown.
func (a *app) errorLensSettings() {
	settingsSection(func() {
		settingsGroup(errorIcon, "Error Lens", "Show diagnostics at the end of their lines")
		settingsSwitch("Error Lens", "Tint the lines that have diagnostics and end them with the message", bindFunc(
			func() bool { return a.settings.EditorErrorLens },
			func(on bool) {
				a.settings.EditorErrorLens = on
				a.settingsChanged()
			}))
		settingsSwitch("Problems in the file explorer", "Color the names of files that have problems and show how many, in the explorer", bindFunc(
			func() bool { return !a.settings.EditorErrorLensHideInExplorer },
			func(on bool) {
				a.settings.EditorErrorLensHideInExplorer = !on
				a.settingsChanged()
			}))
		settingsSwitch("Problems in the status bar", "Show the error, warning and information counts of the open files in the status bar; click them for the list", bindFunc(
			func() bool { return a.settings.EditorErrorLensStatusBar },
			func(on bool) {
				a.settings.EditorErrorLensStatusBar = on
				a.settingsChanged()
			}))
		settingsChoiceCard("Severities", "Choose which diagnostics Error Lens shows", func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
				for _, item := range []struct {
					label, key string
					icon       *ui.SVG
					tone       func(*ui.Theme) s.Color
				}{
					{"Errors", "error", errorIcon, func(t *ui.Theme) s.Color { return t.Danger }},
					{"Warnings", "warning", warningIcon, func(t *ui.Theme) s.Color { return t.Warning }},
					{"Information", "info", infoIcon, func(t *ui.Theme) s.Color { return t.Accent }},
					{"Hints", "hint", hintIcon, func(t *ui.Theme) s.Color { return t.TextMuted }},
				} {
					shown := func() bool { return errorLensHas(a.settings.EditorErrorLensSeverities, item.key) }
					chip := settingsToneChip(trf("Show %s", tr(item.label)), tr("Click to toggle"), item.tone, shown)
					chip.Children(func() {
						ui.Icon(item.icon).Style(s.FontSize(14))
						ui.Text(tr(item.label)).Style(s.SingleLine(true))
					})
					chip.OnClick(handler(func() {
						a.settings.EditorErrorLensSeverities = errorLensToggle(a.settings.EditorErrorLensSeverities, item.key, !shown())
						a.settingsChanged()
					}))
				}
			})
		})
	})
}

// autoSaveSettings is the switch for saving changed files by themselves, and
// the pause in typing, in seconds, after which they are saved.
func (a *app) autoSaveSettings() {
	on := func() bool { return a.settings.AutoSaveDelay > 0 }
	settingsSwitch("Auto-save", "Saves a changed file by itself after a pause in typing. Turn it off to save only with the shortcut.",
		bindFunc(on, func(enabled bool) {
			if enabled {
				a.settings.AutoSaveDelay = defaultAutoSaveDelay
			} else {
				a.settings.AutoSaveDelay = 0
			}
			a.settings.AutoSaveConfigured = true
			a.settingsChanged()
		}))
	ui.Show(live(on), func() {
		settingRow("Auto-save delay", "Seconds without typing before the file is saved", func() {
			seconds := bindFunc(func() float64 { return float64(a.settings.AutoSaveDelay) }, func(v float64) {
				a.settings.AutoSaveDelay = min(max(int(v), 1), maxAutoSaveDelay)
				a.settingsChanged()
			})
			recordedInput(ui.NumberInput(seconds, 1, maxAutoSaveDelay, 1).Element).Label(tr("Auto-save delay in seconds")).Style(s.Width(120), s.Height(settingsControlHeight))
			ui.Text(tr("sec")).Style(s.TextColor(s.Palette.TextMuted))
		})
	})
}

// flitSearchSettings names the search engine. There is no switch: search
// always uses it.
func (a *app) flitSearchSettings() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		revealSetting(ui.Text(tr("Code search engine")).Style(s.FontWeight(s.Bold), smallText(-1)), "Code search engine")
		cacheInfoBadge("Flit", flitDescription)
	})
	settingsNote(tr("Flit indexes each local repository in the background. Code search needs the index; it is built when you open the editor."), 1).Style(s.MaxWidth(480))
}

// flitDescription explains the engine's name in its info badge.
const flitDescription = "Flit is lazygitGo's own ultra-fast code index and search engine, built in-house."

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
		return flit.NormalizeExcludedDirectories([]string{a.settingsUI.searchExcludedDirectoryDraft})
	}
	add := func() {
		name := draft()
		if len(name) == 0 {
			return
		}
		a.settings.SearchExcludedDirectories = flit.NormalizeExcludedDirectories(
			append(a.settings.SearchExcludedDirectories, name[0]))
		a.settingsUI.searchExcludedDirectoryDraft = ""
		a.searchExclusionsChanged()
	}
	settingRow("Excluded folder", "A folder name matches at any depth; a path such as docs/archive matches one folder", func() {
		input := textInput(bind(&a.settingsUI.searchExcludedDirectoryDraft))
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
			a.settings.SearchExcludedDirectories = flit.DefaultExcludedDirectories()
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

// settingsToneChip is a choice chip with a colour of its own: tinted a little
// when it is not chosen, so each choice is told apart at a glance, and strongly
// when it is.
func settingsToneChip(label, tooltip string, tone func(*ui.Theme) s.Color, shown func() bool) ui.Element {
	chip := navButtonBase().Role(ui.RoleCheckBox).Checked(liveBool(shown)).Label(label).Tooltip(tooltip)
	chip.Style(s.Height(28), s.Padding(3, 8), s.Gap(6), s.Align(s.Center), s.BorderWidth(1),
		restyled(func(t *ui.Theme) s.Attr {
			c := tone(t)
			if shown() {
				return s.Of(s.Radius(t.Radius), s.Background(c.Alpha(0.24)), s.BorderColor(c.Alpha(0.7)),
					s.TextColor(c), s.Hover(s.Background(c.Alpha(0.32))))
			}
			return s.Of(s.Radius(t.Radius), s.Background(c.Alpha(0.07)), s.BorderColor(c.Alpha(0.25)),
				s.TextColor(c.Alpha(0.75)), s.Hover(s.Background(c.Alpha(0.16))))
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

// settingsEntries frames the entries of a setting that holds any number of
// them. With none, it says that there may be several.
func settingsEntries(count int, empty string, row func(index int)) {
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(5)).Children(func() {
		if count == 0 {
			ui.Text(tr(empty)).Style(s.Padding(10, 12), smallText(1), s.TextColor(s.Palette.TextMuted))
			return
		}
		for index := range count {
			line := ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8, 6, 12))
			if index > 0 {
				line.Style(s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border))
			}
			line.Children(func() { row(index) })
		}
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
		settingsGroup(appIcon, "Repository start", "Choose the first page for newly opened repositories")
		a.startSectionSelect()
		ui.Divider()
		ui.Show(liveBool(a.usesGit), a.gitLFSSettings)
		ui.Divider()
		a.jjSettings()
		ui.Divider()
		a.containerSettings()
	})
}

// gitLFSSettings lets the user say where git-lfs is when the app, started
// outside a shell, cannot find it on PATH. Every git command started after the
// edit uses it, so no restart is needed.
func (a *app) gitLFSSettings() {
	settingsGroup(commitIcon, "Git LFS", "Where git finds git-lfs when it is not on the app's PATH")
	settingRow("git-lfs path", "Executable or its folder; empty uses PATH", func() {
		input := textInput(bindFunc(func() string { return a.settings.GitLFSPath }, func(v string) {
			a.settings.GitLFSPath = strings.TrimSpace(v)
			a.settingsChanged()
			// A half-typed path is not usable yet; reload when it is, or when
			// it is cleared.
			if _, err := repository.CheckGitLFSPath(a.settings.GitLFSPath); err == nil || a.settings.GitLFSPath == "" {
				a.gitToolsChanged()
			} else {
				_ = repository.SetGitLFSPath(a.settings.GitLFSPath)
			}
		}))
		// Empty follows PATH, so what is found there shows in the empty field.
		input.Placeholder(live(func() string {
			if path, err := exec.LookPath("git-lfs"); err == nil {
				return path
			}
			return tr("Not found")
		})).Label(tr("git-lfs path")).Style(s.Grow(1))
		recordedField(input.Element)
		ui.Show(live(func() bool { return a.session != nil }), func() {
			settingsOptionButton(tr("Manage Git LFS"), func() bool { return false }).OnClick(handler(a.openLFS))
		})
	})
	// Only trouble needs a line of its own.
	problem := func() string {
		entry := strings.TrimSpace(a.settings.GitLFSPath)
		if entry != "" {
			if _, err := repository.CheckGitLFSPath(entry); err != nil {
				return tr("Cannot be used") + ": " + entry + " " + err.Error()
			}
			return ""
		}
		if _, err := exec.LookPath("git-lfs"); err != nil {
			return tr("git-lfs was not found. Merges and checkouts of LFS files will fail until a path is set.")
		}
		return ""
	}
	ui.Show(live(func() bool { return problem() != "" }), func() {
		ui.Text(live(problem)).Style(s.TextColor(s.Palette.Warning), smallText(1), s.MaxWidth(560))
	}, nil)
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
	settingRow("Start page", "The first page of a repository with no saved place to return to", func() {
		recordedInput(selectField(choice, live(labels))).Label(tr("Start page")).Style(s.Grow(1))
	})
}

// thankedProjects are the open source projects lazygitGo is made with, and what
// part of it each one has.
var thankedProjects = [...]struct{ name, url, part string }{
	{"MyGo", "https://github.com/egoist/mygo", "The interface is built with it"},
	{"Lazygit", "https://github.com/jesseduffield/lazygit", "Runs some of the Git operations, such as staging, rebasing and stashing"},
	{"Ghostty", "https://github.com/ghostty-org/ghostty", "MyGo's terminal component uses its libghostty"},
	{"herdr", "https://github.com/herdrdev/herdr", "Its design inspired the terminals, and its rules recognize coding agents"},
}

func (a *app) aboutSettings() {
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
	settingRow("Diagnostics", "Crash logs stay on this computer. The app never uploads them.\nExport saves one text file where you choose. You can read, edit or delete it, and nobody gets it unless you send it yourself.\nPasswords and tokens the app recognizes and your home folder's path are taken out. Error messages can still name files, branches and servers, so read it before you share it.", func() {
		iconTextButton("Export diagnostics", "Export diagnostics", exportIcon, false, a.exportDiagnostics)
	})
	settingRow("Great thanks to", "", func() {
		ui.Column().Style(s.Gap(8), s.MinWidth(0), s.Shrink(1)).Children(func() {
			for _, project := range thankedProjects {
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.Row().Style(s.Width(64), s.Shrink(0)).Children(func() {
						ui.Link(project.name, "").OnClick(handler(func() {
							if a.openExternalURL != nil {
								a.openExternalURL(project.url)
								return
							}
							window.OpenURL(project.url)
						}))
					})
					ui.Text(tr(project.part)).Style(s.MinWidth(0), s.Shrink(1), s.TextColor(s.Palette.TextMuted))
				})
			}
		})
	})
	settingRow("Open source licenses", "The work of others in lazygitGo, with its licenses", func() {
		iconTextButton("View licenses", "View licenses", fileDocIcon, false, a.openLicenses)
	})
	settingRow("Feedback", "", func() {
		iconTextButton("Report a problem on GitHub", "Report a problem on GitHub", githubIcon, false, func() { a.reportProblem("", "") })
	})
}

// sectionDrag is a section on its way to another place in the list it is of.
type sectionDrag struct{ list, id string }

// sectionChip shows or hides a section in a list, and is dragged to another
// place in it. tip is what it says of itself, and move puts another before it.
func sectionChip(list string, section int, name string, shown func() bool, tip func() string, move func(id string), toggle func()) {
	id := workspaceSectionIDs[section]
	over := ui.NewSignal(false)
	chip := settingsChoiceChip(trf("Show %s", tr(name)),
		tr("Click to toggle; drag to reorder"), shown).Drag(sectionDrag{list, id})
	chip.Tooltip(live(tip))
	chip.Style(restyled(func(t *ui.Theme) s.Attr {
		if over.Get() {
			return s.Of(s.Background(t.Accent.Alpha(0.3)), s.BorderWidth(2), s.BorderColor(t.Accent))
		}
		return s.Attr{}
	}))
	chip.OnDragOver(safeEvent2(func(dragged sectionDrag, on bool) { over.Set(on && dragged.list == list && dragged.id != id) }))
	chip.OnDrop(safeEvent2(func(dragged sectionDrag, _ ui.Point) {
		over.Set(false)
		if dragged.list == list && dragged.id != id {
			move(dragged.id)
		}
	}))
	chip.Children(func() {
		ui.Icon(sectionIcons[section]).Style(s.FontSize(14))
		ui.Text(tr(name)).Style(s.SingleLine(true))
	})
	chip.OnClick(handler(toggle))
}

// workspaceSectionChips toggles sidebar pages directly, keeping their state
// visible while users choose which pages to keep.
func (a *app) workspaceSectionChips() {
	ui.For(live(func() []int {
		// History is a mode of the Graph page, not a page of its own.
		return slices.DeleteFunc(a.orderedSections(), func(section int) bool {
			return section == sectionHistory || a.jjMode() && jjUnsupportedSection(section)
		})
	}), func(section int) string { return workspaceSectionIDs[section] }, func(section int) {
		id := workspaceSectionIDs[section]
		shown := func() bool {
			if section == sectionIssues {
				// Shown is the user's wish here, not what this repository has.
				return slices.Contains(a.settings.VisibleSections, id) && !a.issuesHiddenHere()
			}
			return a.sectionVisible(section)
		}
		last := func() bool { return shown() && len(a.visibleSections()) == 1 }
		sectionChip("sidebar", section, workspaceSections[section], shown, func() string {
			if a.jjMode() && jjUnsupportedSection(section) {
				return tr("The open jj repository has no equivalent of this page")
			}
			if last() {
				return tr("The workspace keeps at least one section")
			}
			return tr("Click to toggle; drag to reorder")
		}, func(dragged string) {
			if a.moveWorkspaceSection(dragged, id) {
				a.settingsChanged()
			}
		}, func() {
			if last() {
				return
			}
			show := !shown()
			if show && section == sectionIssues && a.issuesHiddenHere() {
				a.hideIssuesOf(hostingBindingKey(a.remoteWebRepositoryKey()), false)
			}
			a.setSectionVisible(section, show)
			a.settingsChanged()
		})
	})
}

// cardTabChips arranges the tabs of the card beside the terminals. It is about
// every repository, whatever the one that is open has.
func (a *app) cardTabChips() {
	ui.For(live(func() []int { return a.settings.cardTabs() }), func(section int) string { return workspaceSectionIDs[section] }, func(section int) {
		shown := func() bool { return !a.settings.cardTabHidden(section) }
		last := func() bool { return shown() && len(a.settings.CardTabsHidden) >= len(cardSections)-1 }
		sectionChip("card", section, workspaceSections[section], shown, func() string {
			if last() {
				return tr("The panel keeps at least one tab")
			}
			return tr("Click to toggle; drag to reorder")
		}, func(dragged string) {
			a.settings.moveCardTab(dragged, workspaceSectionIDs[section])
			a.settingsChanged()
		}, func() {
			if last() {
				return
			}
			a.settings.showCardTab(section, !shown())
			a.settingsChanged()
			a.leaveHiddenCardTab()
		})
	})
}

// sectionCountChips toggles the count beside each sidebar tab that has one.
func (a *app) sectionCountChips() {
	for _, section := range countableSections {
		if a.jjMode() && jjUnsupportedSection(section) {
			continue
		}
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
	recordedInput(selectField(chosen, names)).Style(s.Grow(1))
}

// rippleSlider sets one multiplier of the ripples' look.
func (a *app) rippleSlider(label, hint string, value *float64, normalize func(float64) float64, hi float64) {
	settingRow(label, hint, func() {
		ui.Text(live(func() string { return fmt.Sprintf("%.2f×", normalize(*value)) })).
			Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
		recordedInput(ui.Slider(bindFunc(func() float64 { return normalize(*value) }, func(v float64) {
			*value = v
			a.settingsChanged()
		}), minRipple, hi)).Step(0.05).Label(tr(label)).Style(s.Width(180))
	})
}

// directionButton chooses one way for an effect to go.
func directionButton(way starDirection, chosen func() bool, choose func()) {
	face := way.arrow
	if way.random {
		face = tr(way.name)
	}
	settingsOptionButton(face, chosen).Label(tr(way.name)).Tooltip(tr(way.name)).OnClick(handler(choose))
}

// backdropTune is what the user chose for the effect on show.
func (a *app) backdropTune() backdropTune {
	return a.settings.BackdropTunes[a.settings.BackdropEffect]
}

// tuneBackdrop changes that.
func (a *app) tuneBackdrop(set func(tune *backdropTune)) {
	next := a.backdropTune()
	set(&next)
	// The settings on their way to the disk may still hold the old map.
	tunes := maps.Clone(a.settings.BackdropTunes)
	if tunes == nil {
		tunes = map[string]backdropTune{}
	}
	tunes[a.settings.BackdropEffect] = next
	a.settings.BackdropTunes = tunes
	a.settingsChanged()
}

// sceneSettings are the controls of the backdropScenes, which each scene keeps
// a choice of its own for.
func (a *app) sceneSettings() {
	tune, change := a.backdropTune, a.tuneBackdrop
	slider := func(title, about string, least, most, step float64, text func(v float64) string, get func() float64, set func(tune *backdropTune, v float64)) {
		settingRow(title, about, func() {
			ui.Text(live(func() string { return text(get()) })).Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
			recordedInput(ui.Slider(bindFunc(get, func(v float64) {
				change(func(tune *backdropTune) { set(tune, v) })
			}), least, most)).Step(step).Label(tr(title)).Style(s.Width(180))
		})
	}
	times := func(v float64) string { return fmt.Sprintf("%.2f×", v) }
	scene := func() *backdropScene { return sceneFor(a.settings.BackdropEffect) }
	ui.Show(live(func() bool { return scene() != nil && scene().windy }), func() {
		slider("Wind direction", "Which way the wind blows what falls", -maxRainAngle, maxRainAngle, 1, rainAngleText,
			func() float64 {
				if scene() == nil {
					return 0
				}
				return tune().wind(scene())
			},
			func(tune *backdropTune, v float64) { tune.Wind = &v })
	})
	ui.Show(live(func() bool { return scene() != nil && scene().treed }), func() {
		slider("Wind strength", "How hard the wind blows at the tree and what falls from it, 0 for a still day", 0, maxBlow, 0.05, times,
			func() float64 { return tune().blow() }, func(tune *backdropTune, v float64) { tune.Blow = &v })
	})
	ui.Show(live(func() bool { return scene() != nil && scene().viewed }), func() {
		settingRow("Viewpoint", "Straight ahead, or up into the tree as it all falls toward you", func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				view := func(name string, below bool) {
					settingsOptionButton(tr(name), func() bool { return tune().Below == below }).Label(tr("Viewpoint") + ": " + tr(name)).
						OnClick(handler(func() { change(func(tune *backdropTune) { tune.Below = below }) }))
				}
				view("Level", false)
				view("From below", true)
			})
		})
	})
	// Seen from below, leaves and petals fall past the user and not to the ground.
	ui.Show(live(func() bool { return scene() != nil && scene().settles && (!scene().viewed || !tune().Below) }), func() {
		slider("Time on the ground", "How long what has fallen stays before it fades", 0, maxLie, 5,
			func(v float64) string { return fmt.Sprintf("%.0fs", v) },
			func() float64 { return tune().lie() }, func(tune *backdropTune, v float64) { tune.Lie = &v })
	})
	ui.Show(live(func() bool { return scene() != nil && scene().gathers }), func() {
		slider("Snow depth", "How high the snow piles up, 0 for none", 0, maxDeep, 5,
			func(v float64) string { return fmt.Sprintf("%.0f", v) },
			func() float64 { return tune().deep() }, func(tune *backdropTune, v float64) { tune.Deep = &v })
	})
	ui.Show(live(func() bool { return scene() != nil && scene().fished }), func() {
		slider("Boats on the water", "How many there are, 0 for none; from two on, one is a ferry", inkBoatsLeast, inkBoatsMost, 1,
			func(v float64) string { return fmt.Sprintf("%.0f", v) },
			func() float64 { return float64(tune().boats()) },
			func(tune *backdropTune, v float64) {
				count := int(math.Round(v))
				tune.Boats = &count
			})
	})
	ui.Show(live(func() bool { return scene() != nil && scene().treed }), func() {
		settingRow("Tree position", "Which side of the window the tree stands on", func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				side := func(name string, left bool) {
					settingsOptionButton(tr(name), func() bool { return tune().Left == left }).Label(tr("Tree position") + ": " + tr(name)).
						OnClick(handler(func() { change(func(tune *backdropTune) { tune.Left = left }) }))
				}
				side("Left", true)
				side("Right", false)
			})
		})
	})
	ui.Show(live(func() bool { return scene() != nil && scene().rises }), func() {
		settingRow("Lantern direction", "Which way the lanterns rise. A change is for those that set out from then on.", func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Wrap(true)).Children(func() {
				for _, id := range lanternWays {
					directionButton(starDirectionFor(id), func() bool { return lanternWay(tune().Way) == id },
						func() { change(func(tune *backdropTune) { tune.Way = id }) })
				}
			})
		})
	})
	ui.Show(live(func() bool { return scene() != nil && scene().shows }), func() {
		settingRow("Fireworks display", "A festival with a finale, or an endless random sky", func() {
			names := []string{tr("Festival"), tr("Random")}
			recordedInput(selectField(bindFunc(func() string {
				if tune().Random {
					return names[1]
				}
				return names[0]
			}, func(name string) {
				change(func(tune *backdropTune) { tune.Random = name == names[1] })
			}), names)).Label(tr("Fireworks display")).Style(s.Width(180))
		})
		settingsSwitch("Riverside", "Seen across a river that mirrors them, with lanterns on the far shore", bindFunc(func() bool { return tune().River },
			func(on bool) { change(func(tune *backdropTune) { tune.River = on }) }))
	})
	ui.Show(live(func() bool { return scene() != nil }), func() {
		slider("Effect speed", "How fast the scene moves", minTune, maxTune, 0.25, times,
			func() float64 { return tune().speed() }, func(tune *backdropTune, v float64) { tune.Speed = v })
		ui.Show(live(func() bool { return a.settings.BackdropEffect == "snow" }), func() {
			slider(snowAmountLabel, snowAmountHint, minTune, maxSnow, 0.25, times,
				func() float64 { return tune().snowAmount() }, func(tune *backdropTune, v float64) { tune.Amount = v })
		})
		// There is no more or less of a sky.
		ui.Show(live(func() bool { return a.settings.BackdropEffect != skyEffect && a.settings.BackdropEffect != "snow" }), func() {
			slider("Effect amount", "How much of it there is at once", minTune, maxTune, 0.25, times,
				func() float64 { return tune().amount() }, func(tune *backdropTune, v float64) { tune.Amount = v })
		})
	})
}

// colorChoice is a setting that takes a color of the accent row, a custom one,
// or none for the color the theme has.
type colorChoice struct {
	value *string
	// theme is the color in use without a choice, themeTip says whose it is.
	theme    func(t *ui.Theme) s.Color
	themeTip string
	// custom names the color well and customTip explains it.
	custom, customTip string
	// prefix tells the theme's swatch of one row from that of another.
	prefix string
	// presets lays the colors of accentNames out too.
	presets bool
	// noTheme leaves out the way back to the theme's color.
	noTheme bool
	// changed runs after a choice instead of saving the settings.
	changed func()
}

func (a *app) accentPicker() {
	a.colorPicker(colorChoice{
		value: &a.settings.Accent,
		theme: func(t *ui.Theme) s.Color {
			return previewTheme(appSettings{Theme: a.settings.Theme}, t.Dark).Accent
		},
		themeTip: "Keep the palette's own accent",
		custom:   "Custom accent color", customTip: "Choose a custom accent color",
		presets: true,
	})
}

// workingColorPicker keeps to one line: a second row of the accent's swatches
// under the first reads as the same setting twice.
func (a *app) workingColorPicker() {
	a.colorPicker(colorChoice{
		value:    &a.settings.WorkingColor,
		theme:    func(t *ui.Theme) s.Color { return t.Accent },
		themeTip: "Follow the accent color",
		custom:   "Custom working color", customTip: "Choose a custom working color",
		prefix: "Working color",
	})
	workingColorTest()
}

// label is the accessible name of a swatch.
func (c colorChoice) label(name string) string {
	if c.prefix == "" {
		return tr(name)
	}
	return tr(c.prefix) + ": " + tr(name)
}

// colorPicker starts with the theme's color, then the colors that can
// replace it and a well for any other. One wrapping row lets the dialog's width choose the line breaks.
// Each swatch carries a check when it is the one in use, so the row answers
// without a name to read.
func (a *app) colorPicker(choice colorChoice) {
	window := ui.Current()
	ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Wrap(true)).Children(func() {
		if !choice.noTheme {
			a.themeColorSwatch(choice)
		}
		if choice.presets {
			for _, name := range accentNames {
				a.colorSwatch(choice, name)
			}
		}
		color := bindFunc(func() s.Color {
			if chosen, ok := accentColor(*choice.value); ok {
				return chosen
			}
			return choice.theme(window.Theme())
		}, func(picked s.Color) {
			*choice.value = formatCustomAccent(picked)
			a.colorChosen(choice)
		})
		recordedInput(ui.ColorWell(color)).Label(tr(choice.custom)).Tooltip(tr(choice.customTip))
	})
}

func (a *app) colorChosen(choice colorChoice) {
	if choice.changed != nil {
		choice.changed()
		return
	}
	a.settingsChanged()
}

// themeColorSwatch is the way back to the theme's color: a dot of that
// color on the surface, since it is a rule rather than a color of our own.
func (a *app) themeColorSwatch(choice colorChoice) {
	chosen := func() bool { return *choice.value == "" }
	button := navButtonBase().Label(choice.label("Theme color")).Tooltip(tr(choice.themeTip)).Checked(liveBool(chosen))
	button.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)), restyled(func(t *ui.Theme) s.Attr {
			if chosen() {
				return s.Of(s.Radius(chromeRadius(t.Radius+4)), s.BorderWidth(2), s.BorderColor(t.Text))
			}
			return s.Of(s.Radius(chromeRadius(t.Radius+4)), s.BorderWidth(1), s.BorderColor(t.Border))
		}))
	button.OnClick(handler(func() {
		*choice.value = ""
		a.colorChosen(choice)
	}))
	button.Children(func() {
		ui.Box().Style(s.Width(11), s.Height(11), cornerRadius(6), restyled(func(t *ui.Theme) s.Attr {
			return s.Background(choice.theme(t))
		}))
	})
}

// colorSwatch is one color of the row: the one in use once it is chosen,
// with a check on it and a ring under the pointer.
func (a *app) colorSwatch(choice colorChoice, name string) {
	color := accentChoices[name]
	chosen := func() bool { return *choice.value == name }
	button := navButtonBase().Label(choice.label(name)).Tooltip(tr(name)).Checked(liveBool(chosen))
	button.Style(s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center), s.Background(color),
		restyled(func(t *ui.Theme) s.Attr {
			if chosen() {
				return s.Of(s.Radius(chromeRadius(t.Radius+4)), s.BorderWidth(2), s.BorderColor(t.Text))
			}
			return s.Of(s.Radius(chromeRadius(t.Radius+4)), s.Hover(s.BorderWidth(2), s.BorderColor(t.Text.Alpha(0.5))))
		}))
	button.OnClick(handler(func() {
		*choice.value = name
		a.colorChosen(choice)
	}))
	button.Children(func() {
		ui.Show(liveBool(chosen), func() {
			ui.Icon(commitIcon).Style(s.FontSize(14), s.TextColor(accentText(color)))
		})
	})
}

func (a *app) confirmResetSettingsToDefaults() {
	if a.languageServerLifecycleBusy() {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Reset settings to defaults",
		message:      tr("Reset every setting to its default?"),
		detail:       tr("Custom themes, custom commands and SSH profiles are removed. Repository files and Git history are not changed."),
		confirmLabel: "Reset",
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
	seen := a.settings.NewsSeen
	a.settings = defaultSettings()
	a.settings.NewsSeen = seen
	a.settingsUI.conflictActionStyleChoice = conflictActionStyleChoice(a.settings.ConflictActionStyle)
	a.settingsUI.hunkWordingChoice = hunkWordingChoice(a.settings.HunkButtonWording)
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
	button.PopoverMenuButton(safeEvent(a.themeMenuItems))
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

// usesGit reports whether a setting about Git applies: it does not while a jj
// repository is open, where jj runs the history and the pushes.
func (a *app) usesGit() bool { return !a.jjMode() }
