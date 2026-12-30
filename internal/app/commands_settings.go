package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// commandsSettings is the settings page for user-defined shell commands.
// Commands run from the repository root with the user's shell; the listed
// placeholders expand to the current selection.
func (a *app) commandsSettings() {
	rounded := func(add float32) s.Attr {
		return themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + add)) })
	}
	muted := s.TextColor(s.Palette.TextMuted)
	settingsSection(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				settingsGroup(commandIcon, "Custom commands", "Your own keys for shell commands in this repository")
			})
			flatToggleIconButton("Examples", "Show or hide ready-made commands to add", commandIcon, 15, 5,
				func() bool { return a.settingsUI.customCommandExamplesOpen }, func() {
					a.settingsUI.customCommandExamplesOpen = !a.settingsUI.customCommandExamplesOpen
					redraw()
				})
			flatIconButton("Add command", "Add a custom command", plusIcon, 15, 5,
				func() bool { return a.settingsUI.customCommandFormOpen }, func() { a.openCustomCommandForm(-1) })
		})

		// Placeholders are small chips; what they stand for is in each tooltip.
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			ui.Text(tr("Placeholders")).Style(muted, smallText(1))
			for _, placeholder := range customCommandPlaceholderHelp() {
				ui.Text("{{"+placeholder.name+"}}").Tooltip(placeholder.help).Style(smallText(2), s.TextColor(s.Palette.Accent),
					s.SingleLine(true), s.Padding(1, 8), cornerRadius(999), s.Background(s.Palette.Accent.Alpha(0.12)))
			}
		})

		a.customCommandExamplesPanel()
		ui.Show(live(func() bool { return len(a.settings.CustomCommands) == 0 }), func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(28), s.Align(s.Center), s.Background(s.Palette.Surface.Alpha(0.4)),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded(4)).Children(func() {
				ui.Icon(commandIcon).Style(s.FontSize(24), muted)
				ui.Text(tr("No commands yet")).Style(s.FontWeight(s.Bold))
				ui.Text(tr("Run a command from the palette with !, then save it, or add one here.")).
					Style(muted, smallText(1), s.TextAlign(s.Center), s.MaxWidth(380))
				ui.Row().Style(s.Gap(8)).Children(func() {
					iconTextButton("Add command", "Add a custom command", plusIcon, false, func() { a.openCustomCommandForm(-1) })
					iconTextButton("From examples", "Choose from ready-made commands", commandIcon, false, func() {
						a.settingsUI.customCommandExamplesOpen = !a.settingsUI.customCommandExamplesOpen
						redraw()
					})
				})
			})
		})
		ui.DynamicOn(live(func() string { return fmt.Sprintf("%+v", a.settings.CustomCommands) }), func(string) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for i, command := range a.settings.CustomCommands {
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Padding(9, 12),
						s.Background(s.Palette.Surface.Alpha(0.5)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), rounded(2)).Children(func() {
						ui.Column().Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
								ui.Text(command.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
								if key := customCommandDisplayKey(command.Key); key != "" {
									ui.Text(key).Style(smallText(2), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Padding(0, 7), cornerRadius(4),
										s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.NoShrink(true))
								}
								for _, label := range customCommandContextLabels(command) {
									ui.Text(label).Style(smallText(2), muted, s.SingleLine(true), s.Padding(0, 7), cornerRadius(999),
										s.Background(s.Palette.TextMuted.Alpha(0.12)), s.NoShrink(true))
								}
							})
							ui.Text(command.Command).Tooltip(command.Command).Style(muted, smallText(1), s.SingleLine(true))
						})
						flatIconButton("Edit command", "Edit this command", editIcon, 14, 5, nil, func() {
							a.openCustomCommandForm(i)
						})
						flatIconButton("Remove command", "Remove this command", trashIcon, 14, 5, nil, func() {
							a.settings.CustomCommands = slices.Delete(slices.Clone(a.settings.CustomCommands), i, i+1)
							a.settingsChanged()
						})
					})
				}
			})
		})
		ui.Text(tr("Commands run in the repository root with your shell, never through a remote. Press : anywhere for a one-off command; its output goes to the command log (Ctrl+L).")).
			Style(muted, smallText(2), s.MaxWidth(620))
	})
}

// customCommandPlaceholderHelp is what each placeholder stands for; every
// value is shell-quoted when it is put into a command.
func customCommandPlaceholderHelp() []struct{ name, help string } {
	return []struct{ name, help string }{
		{"branch", tr("The current branch")},
		{"commit", tr("The selected commit, else HEAD")},
		{"file", tr("The selected changed file")},
		{"tag", tr("The selected tag")},
		{"stash", tr("The selected stash")},
		{"remote", tr("The selected remote")},
		{"root", tr("The repository root")},
	}
}

// customCommandContextLabels names where a command is active, nothing for the
// usual "everywhere".
func customCommandContextLabels(command customCommandSetting) []string {
	var labels []string
	for _, id := range command.Contexts {
		if id == "everywhere" {
			return nil
		}
		for _, context := range customCommandContexts {
			if context.id == id {
				labels = append(labels, tr(context.name))
			}
		}
	}
	return labels
}

func keyCapsule(key string) {
	ui.Row().Style(s.Height(22), s.Width(54), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), cornerRadius(4)).Children(func() {
		ui.Text(key).Style(smallText(2), s.TextColor(s.Palette.Text))
	})
}

func (a *app) openCustomCommandForm(index int) {
	a.settingsUI.customCommandFormEdit = index
	a.settingsUI.customCommandFormError = ""
	if index < 0 || index >= len(a.settings.CustomCommands) {
		a.settingsUI.customCommandFormEdit = -1
		a.settingsUI.customCommandFormName = ""
		a.settingsUI.customCommandFormCommand = ""
		a.settingsUI.customCommandFormKey = ""
		a.settingsUI.customCommandFormConfirm = false
		a.settingsUI.customCommandFormContexts = []string{"everywhere"}
	} else {
		command := a.settings.CustomCommands[index]
		a.settingsUI.customCommandFormName = command.Name
		a.settingsUI.customCommandFormCommand = command.Command
		a.settingsUI.customCommandFormKey = command.Key
		a.settingsUI.customCommandFormConfirm = command.Confirm
		a.settingsUI.customCommandFormContexts = append([]string{}, command.Contexts...)
	}
	a.settingsUI.customCommandFormOpen = true
}

func (a *app) closeCustomCommandForm() {
	a.settingsUI.closeCustomCommandForm()
}

func (a *app) customCommandFormContextChecked(id string) bool {
	for _, contextID := range a.settingsUI.customCommandFormContexts {
		if contextID == id {
			return true
		}
	}
	return false
}

func (a *app) toggleCustomCommandFormContext(id string, on bool) {
	if id == "everywhere" {
		if on {
			a.settingsUI.customCommandFormContexts = []string{"everywhere"}
			return
		}
		a.settingsUI.customCommandFormContexts = nil
		return
	}
	contexts := make([]string, 0, len(a.settingsUI.customCommandFormContexts)+1)
	for _, contextID := range a.settingsUI.customCommandFormContexts {
		if contextID != "everywhere" && contextID != id {
			contexts = append(contexts, contextID)
		}
	}
	if on {
		contexts = append(contexts, id)
	}
	if len(contexts) == 0 {
		contexts = []string{"everywhere"}
	}
	a.settingsUI.customCommandFormContexts = contexts
}

func (a *app) submitCustomCommandForm() {
	name := strings.TrimSpace(a.settingsUI.customCommandFormName)
	command := strings.TrimSpace(a.settingsUI.customCommandFormCommand)
	key := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormKey))
	if command == "" {
		a.settingsUI.customCommandFormError = tr("Enter the command to run.")
		return
	}
	if key != "" {
		if _, _, ok := parseCustomCommandKey(key); !ok {
			a.settingsUI.customCommandFormError = tr("That shortcut is not recognized. Use keys like ctrl+g, shift+f2, or f9.")
			return
		}
	}
	if name == "" {
		name = firstLine(command)
	}
	for index, other := range a.settings.CustomCommands {
		if index != a.settingsUI.customCommandFormEdit && strings.EqualFold(strings.TrimSpace(other.Name), name) {
			a.settingsUI.customCommandFormError = trf("A command named “%s” already exists. Choose another name.", other.Name)
			return
		}
	}
	contexts := a.settingsUI.customCommandFormContexts
	if len(contexts) == 0 {
		contexts = []string{"everywhere"}
	}
	draft := customCommandSetting{Name: name, Command: command, Key: key, Contexts: contexts, Confirm: a.settingsUI.customCommandFormConfirm}
	if a.settingsUI.customCommandFormEdit >= 0 && a.settingsUI.customCommandFormEdit < len(a.settings.CustomCommands) {
		a.settings.CustomCommands[a.settingsUI.customCommandFormEdit] = draft
	} else {
		a.settings.CustomCommands = append(a.settings.CustomCommands, draft)
	}
	a.settings.CustomCommands = normalizeCustomCommands(a.settings.CustomCommands)
	a.closeCustomCommandForm()
	a.settingsChanged()
}

// customCommandModal floats the add and edit form over Settings.
func (a *app) customCommandModal() {
	modalOverlay(func() bool { return a.settingsUI.open && a.settingsUI.customCommandFormOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("settings/custom-command-close", "Escape", tr("Close the command form")), a.closeCustomCommandForm)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Custom command"))
			panel.Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Overflow(s.Scroll),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(a.closeCustomCommandForm))
			panel.Children(a.customCommandForm)
		})
	})
}

func (a *app) customCommandForm() {
	state := &a.settingsUI
	editing := func() bool { return state.customCommandFormEdit >= 0 }
	// The modal around it is the card: no second border here.
	ui.Column().Style(s.Gap(10), s.Padding(15), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string {
				if editing() {
					return tr("Edit command")
				}
				return tr("Add command")
			})).Style(s.FontWeight(s.Bold), s.Grow(1))
			iconButton("Close command form", "Close without saving", closeIcon, nil, a.closeCustomCommandForm)
		})
		field := func(row, hint, placeholder string, value *string) (input *ui.TextInputElement) {
			settingRow(row, hint, func() {
				input = textInput(bind(value)).Placeholder(tr(placeholder)).OnSubmit(handler(a.submitCustomCommandForm))
				recordedField(input.Element).Label(tr(row)).Style(s.Grow(1))
			})
			return input
		}
		field("Name", "Shown in the commands menu and the shortcut list", "Deploy preview", &state.customCommandFormName)
		ui.DynamicOn(live(func() string { return strings.Join(a.customCommandFormConflicts(), "\n") }), func(string) {
			for _, warning := range a.customCommandFormConflicts() {
				ui.Text(warning).Style(s.TextColor(s.Palette.Warning), smallText(1), s.MaxWidth(560))
			}
		})
		field("Command", "Run with your shell in the repository root", "git push origin HEAD:refs/for/main",
			&state.customCommandFormCommand).Element.AutoFocus()
		field("Shortcut", "Optional. A key like ctrl+g, shift+f2 or f9", "ctrl+g", &state.customCommandFormKey)
		settingsSwitch("Ask before running", "Show the command and wait for your answer, for one that changes or sends something", bind(&state.customCommandFormConfirm))
		ui.Text(tr("Active in")).Style(s.FontWeight(s.Bold))
		// The same chips as the sidebar's page choices, Everywhere first.
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for _, context := range customCommandContexts {
				checked := func() bool { trackUI(); return a.customCommandFormContextChecked(context.id) }
				chip := settingsChoiceChip(tr(context.name), tr("Click to toggle"), checked)
				chip.OnClick(handler(func() { a.toggleCustomCommandFormContext(context.id, !a.customCommandFormContextChecked(context.id)) }))
				chip.Children(func() {
					ui.Icon(customCommandContextIcon(context.id)).Style(s.FontSize(14))
					ui.Text(tr(context.name)).Style(s.SingleLine(true))
				})
			}
		})
		ui.Show(live(func() bool { return state.customCommandFormError != "" }), func() {
			ui.Text(live(func() string { return state.customCommandFormError })).Style(s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCustomCommandForm))
			ui.DynamicOn(live(editing), func(editing bool) {
				label := "Add command"
				if editing {
					label = "Save command"
				}
				navPrimaryButton(tr(label)).OnClick(handler(a.submitCustomCommandForm))
			})
		})
	})
}

// customCommandFormConflicts lists what the command being edited clashes with:
// another command of the same name, one with the same shortcut, or the very
// same command line saved under another name.
func (a *app) customCommandFormConflicts() []string {
	name := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormName))
	command := strings.TrimSpace(a.settingsUI.customCommandFormCommand)
	key := strings.ToLower(strings.TrimSpace(a.settingsUI.customCommandFormKey))
	var warnings []string
	for index, other := range a.settings.CustomCommands {
		if index == a.settingsUI.customCommandFormEdit {
			continue
		}
		switch {
		case name != "" && strings.ToLower(strings.TrimSpace(other.Name)) == name:
			warnings = append(warnings, trf("A command named “%s” already exists. Choose another name.", other.Name))
		case key != "" && strings.ToLower(strings.TrimSpace(other.Key)) == key:
			warnings = append(warnings, trf("The shortcut %s is already used by “%s”.", key, other.Name))
		case command != "" && strings.TrimSpace(other.Command) == command:
			warnings = append(warnings, trf("The same command is already saved as “%s”.", other.Name))
		}
	}
	return warnings
}

// customCommandContextIcon is the icon of a place a command can be active in:
// the page's own icon, as the sidebar shows it.
func customCommandContextIcon(id string) *ui.SVG {
	switch id {
	case "everywhere":
		return appIcon
	case "diff":
		return diffUnifiedIcon
	}
	if section := slices.Index(workspaceSectionIDs, id); section >= 0 {
		return sectionIcons[section]
	}
	return appIcon
}
