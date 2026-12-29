package app

import (
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCustomThemeNameLength = 40

// uniqueCustomThemeName finds a name no saved theme uses yet.
func (a *app) uniqueCustomThemeName(base string) string {
	taken := func(name string) bool { return a.themeNameProblem(name, -1) != "" }
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if name := fmt.Sprintf("%s %d", base, n); !taken(name) {
			return name
		}
	}
}

// openThemeEditor edits the active custom theme, or starts a new one from the
// palette on screen when the active theme is a built-in. A new theme is only
// saved by its first edit, so opening the editor never leaves one behind.
func (a *app) openThemeEditor() {
	if i := customThemeIndex(a.settings.CustomThemes, a.settings.Theme); i >= 0 {
		a.editCustomTheme(i)
		a.settingsUI.themeEditorPrevious = ""
	} else {
		a.startNewCustomTheme()
	}
	a.settingsUI.themeEditorMode = themeEditorVisual
	a.settingsUI.themeEditorOpen = true
}

func (a *app) editCustomTheme(index int) {
	a.settingsUI.themeEditorJSON = themeJSONDraft{}
	a.settingsUI.themeEditorIndex = index
	a.settingsUI.themeEditorName = a.settings.CustomThemes[index].Name
	a.settingsUI.themeEditorNameErr = ""
	a.settingsUI.themeEditorCreated = false
	a.settingsUI.themeEditorRenaming = false
}

// startNewCustomTheme prepares an unsaved theme; the first editor frame seeds
// its colors from what is on screen.
func (a *app) startNewCustomTheme() {
	a.settingsUI.themeEditorJSON = themeJSONDraft{}
	a.settingsUI.themeEditorPrevious = a.settings.Theme
	name := a.uniqueCustomThemeName(tr("My theme"))
	a.settingsUI.themeEditorIndex = -1
	a.settingsUI.themeEditorDraft = namedCustomTheme{Name: name}
	a.settingsUI.themeEditorName = name
	a.settingsUI.themeEditorNameErr = ""
	a.settingsUI.themeEditorCreated = false
	a.settingsUI.themeEditorRenaming = false
}

func (a *app) closeThemeEditor() {
	// Theme creation and renaming have explicit actions. Closing only closes;
	// it never turns a draft name into a theme or applies an unfinished rename.
	a.settingsUI.themeEditorOpen = false
	a.saveSettings()
}

// editedTheme is the theme the editor changes: a saved one, or the unsaved draft.
func (a *app) editedTheme() *namedCustomTheme {
	if i := a.settingsUI.themeEditorIndex; i >= 0 && i < len(a.settings.CustomThemes) {
		return &a.settings.CustomThemes[i]
	}
	return &a.settingsUI.themeEditorDraft
}

// useCustomTheme saves the edited theme if it is still a draft and makes it
// the window's theme. A separately chosen accent would paint over the custom
// accent, so it is cleared.
func (a *app) useCustomTheme() {
	state := &a.settingsUI
	if state.themeEditorIndex < 0 {
		name := strings.TrimSpace(state.themeEditorName)
		if problem := a.themeNameProblem(name, -1); problem != "" {
			state.themeEditorNameErr = problem
			return
		}
		state.themeEditorDraft.Name = name
		state.themeEditorName = name
		a.settings.CustomThemes = append(a.settings.CustomThemes, state.themeEditorDraft)
		state.themeEditorIndex = len(a.settings.CustomThemes) - 1
		state.themeEditorCreated = true
		a.notify("success", "Saved custom theme", a.editedTheme().Name)
	}
	state.themeEditorNameErr = ""
	a.settings.Theme = customThemeValue(a.editedTheme().Name)
	a.settings.Accent = ""
	a.settingsChanged()
}

// themeNameProblem says why name cannot name the theme at index (-1 for a
// theme not saved yet), or "" when it can. Names are compared without regard
// to case, and the built-in theme names are reserved.
func (a *app) themeNameProblem(name string, index int) string {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > maxCustomThemeNameLength {
		return trf("Use 1 to %d characters.", maxCustomThemeNameLength)
	}
	for builtin := range themeChoices {
		if strings.EqualFold(builtin, name) {
			return tr("This name is already used by a built-in theme.")
		}
	}
	for i, other := range a.settings.CustomThemes {
		if i != index && strings.EqualFold(other.Name, name) {
			return tr("Another custom theme already has this name.")
		}
	}
	return ""
}

// removeCustomTheme deletes a saved theme, returning the window to the theme
// it replaced (or the default) when that theme was in use.
func (a *app) removeCustomTheme(index int, fallback string) {
	if index < 0 || index >= len(a.settings.CustomThemes) {
		return
	}
	value := customThemeValue(a.settings.CustomThemes[index].Name)
	a.settings.CustomThemes = slices.Delete(a.settings.CustomThemes, index, index+1)
	if a.settings.Theme == value {
		a.settings.Theme = fallback
	}
	if customThemeIndex(a.settings.CustomThemes, a.settings.Theme) < 0 {
		if _, builtin := themeChoices[a.settings.Theme]; !builtin {
			a.settings.Theme = defaultTheme
		}
	}
}

// confirmDeleteCustomTheme asks before deleting the saved theme called name,
// from the theme menu or the editor. The window returns to the theme the
// editor replaced, or to the default, when the deleted theme was in use.
func (a *app) confirmDeleteCustomTheme(name string) {
	if customThemeIndex(a.settings.CustomThemes, customThemeValue(name)) < 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete custom theme",
		message:      trf("Delete the custom theme “%s”?", name),
		detail:       tr("The colors you chose are removed. Built-in themes are not affected."),
		confirmLabel: "Delete",
		destructive:  true,
		run: func() {
			index := customThemeIndex(a.settings.CustomThemes, customThemeValue(name))
			if index < 0 {
				return
			}
			fallback := a.settingsUI.themeEditorPrevious
			if fallback == "" {
				fallback = defaultTheme
			}
			a.removeCustomTheme(index, fallback)
			a.notify("success", "Deleted custom theme", name)
			// The editor's index may now point at another theme.
			a.settingsUI.themeEditorOpen = false
			a.settingsChanged()
		},
	})
}

func (a *app) themeEditorModal() {
	modalOverlay(func() bool { return a.settingsUI.themeEditorOpen }, func() {
		if draft := &a.settingsUI.themeEditorDraft; a.settingsUI.themeEditorIndex < 0 && len(draft.Colors) == 0 {
			draft.customThemeSetting = a.customThemeFrom(a.settings.Theme, a.screenTheme())
		}
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeThemeEditor))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Customize theme"))
			panel.Style(s.Width(940), s.Height(660), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(16),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(func() {
				a.themeEditorHeader()
				mode := bindFunc(func() int { return a.settingsUI.themeEditorMode }, func(mode int) {
					a.settingsUI.themeEditorMode = mode
					if mode == themeEditorJSONMode {
						a.seedThemeJSON()
					}
				})
				recordedInput(ui.Segmented(mode, tr("Visual"), tr("JSON")).Element).Label(tr("Theme editing mode")).
					Style(s.AlignSelf(s.Start))
				ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(18)).Children(func() {
					ui.Show(live(func() bool { return a.settingsUI.themeEditorMode == themeEditorJSONMode }),
						a.themeEditorJSONView, func() {
							ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Height(s.Fill)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 10, 8, 2), s.NoShrink(true)).Children(func() {
									a.themeEditorBase()
									a.themeEditorFields()
								})
							})
						})
					ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
					a.themeEditorPreview()
				})
				ui.Divider()
				a.themeEditorFooter()
			})
		})
	})
}

// screenTheme is the palette the window is drawn with, for a new theme to
// start from.
func (a *app) screenTheme() *ui.Theme {
	if a.keyWindow != nil {
		return ui.Untrack(a.keyWindow.Theme)
	}
	return themeForSettings(a.settings, false)
}

func (a *app) themeEditorHeader() {
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.12)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) })).Children(func() {
			ui.Icon(themeIcon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr("Customize theme")).Style(s.FontSize(21), s.FontWeight(s.Bold))
			ui.Text(live(func() string {
				if a.settingsUI.themeEditorMode == themeEditorJSONMode {
					return tr("Apply JSON to preview it. Save theme to use it in the window.")
				}
				return tr("Pick any color. Every change applies to the whole window and is saved automatically.")
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		iconButton("Close theme editor", "Escape", closeIcon, nil, a.closeThemeEditor)
	})
}

// themeEditorBase groups theme selection, creation and palette actions. The
// selector is for saved themes only; entering text never switches a theme.
func (a *app) themeEditorBase() {
	islandCard(ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(14))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("Your themes")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Each custom theme is saved under its own name")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			})
			a.themeEditorNewThemeButton()
		})
		ui.Divider()
		a.themeEditorNamePicker()
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Colors")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
			window := ui.Current()
			copyFrom := navButton("").Label(tr("Copy colors from a built-in theme")).
				Tooltip(tr("Replace your colors with a built-in palette"))
			copyFrom.Style(s.Gap(6))
			copyFrom.Children(func() {
				ui.Icon(themeIcon).Style(s.FontSize(14))
				ui.Text(tr("Copy from"))
			})
			copyFrom.PopoverMenuButton(safeEvent(func(m *ui.Menu) {
				light, dark := themeNamesByBrightness()
				for _, group := range []struct {
					label string
					names []string
				}{{"Light themes", light}, {"Dark themes", dark}} {
					m.Submenu(tr(group.label), func(sub *ui.Menu) {
						for _, name := range group.names {
							sub.Item(name).OnClick(handler(func() {
								source := previewTheme(appSettings{Theme: name}, ui.Untrack(window.Theme).Dark)
								a.editedTheme().customThemeSetting = a.customThemeFrom(name, source)
								a.useCustomTheme()
							}))
						}
					})
				}
			}))
			keepStopArrows(copyFrom)
		})
	})
}

func (a *app) themeEditorFields() {
	var groups []string
	rows := map[string][]int{}
	for i, field := range themeColorFields {
		if len(rows[field.group]) == 0 {
			groups = append(groups, field.group)
		}
		rows[field.group] = append(rows[field.group], i)
	}
	for _, group := range groups {
		settingsChoiceCard(group, "", func() {
			for _, i := range rows[group] {
				a.themeEditorRow(i)
			}
		})
	}
	settingsChoiceCard("Code syntax", "Colors of the code editor and diffs", func() {
		for i := range syntaxFields {
			a.themeEditorSyntaxRow(i)
		}
	})
	settingsChoiceCard("Terminal colors", "Text, background and the 16 colors that programs in terminals use", func() {
		ui.Show(live(func() bool { return !a.settings.TerminalFollowTheme }), func() {
			ui.Text(tr("Please turn on “Terminal follows the app theme” in the Terminal settings to use these colors.")).
				Style(s.TextColor(s.Palette.Warning), smallText(1))
		})
		for i := range terminalColorFields {
			a.themeEditorTerminalRow(i)
		}
	})
	ui.Text(tr("Shades marked Auto follow the colors above them until you set them yourself.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1))
}

// themeEditorRow is one color: its name, its hex value, the color well that
// opens the picker, and the way back to Auto for a derived shade.
func (a *app) themeEditorRow(index int) {
	field := themeColorFields[index]
	current := func() s.Color {
		color := themeFieldColor(buildCustomTheme(a.editedTheme().customThemeSetting), field.key)
		return s.RGB(color.R, color.G, color.B)
	}
	set := func() bool { _, ok := a.editedTheme().Colors[field.key]; return ok }
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MinHeight(44)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr(field.label)).Style(s.FontWeight(s.Bold))
			ui.Text(tr(field.hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Show(live(func() bool { return field.derived && !set() }), func() { pillBadge(tr("Auto")) })
		hex := live(func() string { return formatCustomAccent(current()) })
		ui.Text(hex).Selectable().Style(s.TextColor(s.Palette.TextMuted))
		services := currentServices()
		flatIconButton("Copy color", "Copy the hex value", copyIcon, 14, 5, nil,
			func() { a.notifyCopied(services, "color", formatCustomAccent(current())) })
		picked := bindFunc(current, func(color s.Color) {
			edited := a.editedTheme()
			if edited.Colors == nil {
				edited.Colors = map[string]string{}
			}
			edited.Colors[field.key] = formatCustomAccent(s.RGB(color.R, color.G, color.B))
			a.useCustomTheme()
		})
		recordedInput(ui.ColorWell(picked)).Label(trf("%s color", tr(field.label))).Tooltip(tr("Choose a color"))
		ui.Show(live(func() bool { return field.derived && set() }), func() {
			flatIconButton("Auto", "Follow the colors above again", revertIcon, 15, 6, nil, func() {
				delete(a.editedTheme().Colors, field.key)
				a.useCustomTheme()
			})
		})
	})
}

// themeEditorSyntaxRow is one code color, with the base's own shown until the
// user sets one.
func (a *app) themeEditorSyntaxRow(index int) {
	field := syntaxFields[index]
	a.themeEditorAutoRow(field.key, field.label, field.hint, func() s.Color {
		setting := a.editedTheme().customThemeSetting
		page := buildCustomTheme(setting)
		color, _ := parseCustomAccent(effectiveSyntaxColors(customSyntax(setting), page)[field.key])
		return s.RGB(color.R, color.G, color.B)
	}, func() *map[string]string { return &a.editedTheme().Syntax })
}

// themeEditorTerminalRow is one color of the terminals, with the one that goes
// with the theme shown until the user sets one.
func (a *app) themeEditorTerminalRow(index int) {
	field := terminalColorFields[index]
	a.themeEditorAutoRow(field.key, field.label, field.hint, func() s.Color {
		return terminalFieldColor(customTerminalScheme(a.editedTheme().customThemeSetting), field)
	}, func() *map[string]string { return &a.editedTheme().Terminal })
}

// themeEditorAutoRow is a color that is Auto until the user sets it, which
// writes it into the theme's colors under key.
func (a *app) themeEditorAutoRow(key, label, hint string, current func() s.Color, colors func() *map[string]string) {
	set := func() bool { _, ok := (*colors())[key]; return ok }
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MinHeight(44)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(tr(label)).Style(s.FontWeight(s.Bold))
			ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
		ui.Show(live(func() bool { return !set() }), func() { pillBadge(tr("Auto")) })
		ui.Text(live(func() string { return formatCustomAccent(current()) })).Selectable().Style(s.TextColor(s.Palette.TextMuted))
		services := currentServices()
		flatIconButton("Copy color", "Copy the hex value", copyIcon, 14, 5, nil,
			func() { a.notifyCopied(services, "color", formatCustomAccent(current())) })
		picked := bindFunc(current, func(color s.Color) {
			into := colors()
			if *into == nil {
				*into = map[string]string{}
			}
			(*into)[key] = formatCustomAccent(s.RGB(color.R, color.G, color.B))
			a.useCustomTheme()
		})
		recordedInput(ui.ColorWell(picked)).Label(trf("%s color", tr(label))).Tooltip(tr("Choose a color"))
		ui.Show(live(set), func() {
			flatIconButton("Auto", "Follow the colors above again", revertIcon, 15, 6, nil, func() {
				delete(*colors(), key)
				a.useCustomTheme()
			})
		})
	})
}

// themeEditorPreview is a small sample of the window drawn with the palette
// being edited, so a color can be judged without closing the dialog.
func (a *app) themeEditorPreview() {
	palette := func() customThemeSetting {
		if preview := a.settingsUI.themeEditorJSON.preview; a.settingsUI.themeEditorMode == themeEditorJSONMode && preview != nil {
			return preview.customThemeSetting
		}
		return a.editedTheme().customThemeSetting
	}
	ui.DynamicOn(live(func() string { return fmt.Sprint(palette()) }), func(string) {
		t := buildCustomTheme(palette())
		ui.Column().Style(s.Width(290), s.Height(s.Fill), s.NoShrink(true), s.Gap(10), s.Padding(14), s.Background(t.Background),
			s.BorderWidth(1), s.BorderColor(t.Border), themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius + 6) })).Children(func() {
			ui.Text(tr("Preview")).Style(s.FontWeight(s.Bold), s.TextColor(t.TextMuted), smallText(2))
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border),
				themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius + 4) })).Children(func() {
				ui.Text(tr("Commit message")).Style(s.FontWeight(s.Bold), s.TextColor(t.Text))
				ui.Text(tr("Muted text")).Style(s.TextColor(t.TextMuted), smallText(1))
				ui.Row().Style(s.Gap(6)).Children(func() {
					primary := tr("Primary")
					if currentLanguage != defaultLanguage {
						primary = tr("Primary theme button")
					}
					previewPill(primary, t.Accent, t.AccentText, t.Accent)
					previewPill(tr("Hover"), t.AccentHover, t.AccentText, t.AccentHover)
					previewPill(tr("Pressed"), t.AccentPressed, t.AccentText, t.AccentPressed)
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				previewRow(tr("Selected row"), t.Selection, t.Text)
				previewRow(tr("Surface hover"), t.SurfaceHover, t.Text)
				previewRow(tr("Surface pressed"), t.SurfacePressed, t.Text)
				previewRow(tr("Plain row"), t.Background, t.TextMuted)
			})
			ui.Row().Style(s.Gap(6)).Children(func() {
				previewPill("+12", t.Success.Alpha(0.18), t.Success, t.Success)
				// The letter is Git's own status mark, the one the Changes list shows.
				previewPill(changeStatusLetter(changeRow{file: repository.File{Status: " M"}}), t.Warning.Alpha(0.18), t.Warning, t.Warning)
				previewPill("−4", t.Danger.Alpha(0.18), t.Danger, t.Danger)
			})
			themeEditorTerminalSample(customTerminalScheme(palette()), t.Border)
		})
	})
}

// themeEditorTerminalSample draws a prompt, a list of files and the 16 colors.
func themeEditorTerminalSample(th *terminal.Theme, border s.Color) {
	word := func(text string, color s.Color) {
		ui.Text(text).Style(s.Font(defaultTerminalFont), s.TextColor(color), smallText(1), s.SingleLine(true))
	}
	ui.Column().Label(tr("Terminal colors")).Style(s.Width(s.Fill), s.Gap(4), s.Padding(8), s.Background(th.Background), s.BorderWidth(1), s.BorderColor(border),
		themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius + 2) })).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			word("~/project", th.Palette[6])
			word("main", th.Palette[3])
			word("ls", th.Foreground)
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			word("docs/", th.Palette[4])
			word("run.sh", th.Palette[2])
			word("go.mod", th.Foreground)
		})
		for half := range 2 {
			ui.Row().Style(s.Gap(4)).Children(func() {
				for _, color := range th.Palette[half*8 : half*8+8] {
					ui.Box().Style(s.Grow(1), s.Height(10), cornerRadius(2), s.Background(color))
				}
			})
		}
	})
}

// themeEditorCodeSample draws a few words of code in the palette's code colors.
func (a *app) themeEditorCodeSample(t *ui.Theme, setting customThemeSetting) {
	colors := effectiveSyntaxColors(customSyntax(setting), t)
	word := func(key, text string) {
		color, _ := parseCustomAccent(colors[key])
		ui.Text(text).Style(s.Font("monospace"), s.TextColor(s.RGB(color.R, color.G, color.B)), smallText(1))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8), s.Background(t.Background), s.BorderWidth(1), s.BorderColor(t.Border),
		themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius + 2) })).Children(func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			word("keyword", "func")
			word("function", "greet")
			word("operator", "(")
			word("variable", "name")
			word("type", "string")
			word("operator", ")")
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			word("keyword", "return")
			word("string", `"hi"`)
			word("operator", "+")
			word("number", "42")
		})
		word("comment", "// say hello")
	})
}

func previewPill(label string, fill, text, border s.Color) {
	ui.Box().Style(s.Padding(3, 9), s.Background(fill), s.BorderWidth(1), s.BorderColor(border.Alpha(0.5)),
		themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius) })).Children(func() {
		ui.Text(label).Style(s.TextColor(text), smallText(1), s.SingleLine(true))
	})
}

func previewRow(label string, fill, text s.Color) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(6, 10), s.Background(fill),
		themed(func(frame *ui.Theme) s.Attr { return s.Radius(frame.Radius) })).Children(func() {
		ui.Text(label).Style(s.TextColor(text), s.SingleLine(true))
	})
}

func (a *app) themeEditorFooter() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		type undo struct {
			shown    bool
			previous string
		}
		ui.DynamicOn(live(func() undo {
			previous := a.settingsUI.themeEditorPrevious
			return undo{a.settingsUI.themeEditorMode == themeEditorVisual && a.settingsUI.themeEditorCreated && previous != "", previous}
		}), func(now undo) {
			if now.shown {
				flatIconButton("Discard and go back", trf("Remove this theme and switch back to %s", now.previous), backIcon, 17, 8, nil, func() {
					a.removeCustomTheme(a.settingsUI.themeEditorIndex, now.previous)
					a.settingsChanged()
					a.closeThemeEditor()
				})
			}
		})
		ui.Text(tr("Your custom themes are remembered the next time you open the app")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
		navPrimaryButton(tr("Done")).OnClick(handler(a.closeThemeEditor))
	})
}
