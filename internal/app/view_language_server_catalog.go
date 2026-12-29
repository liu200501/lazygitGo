package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

func (a *app) languageServerCatalog() {
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		revealSetting(ui.Text(tr("Language Server Catalog")).Style(s.FontWeight(s.Bold), smallText(-1), s.Grow(1)), "Language servers")
		flatIconButton("Add custom language server", "Add a custom language server", plusIcon, 15, 4, nil,
			func() { a.openCustomLanguageServerForm("") })
	})
	ui.Text(tr("Search, download, update, and configure language servers managed by lazygitGo.")).
		Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxWidth(560))
	if a.location.IsRemote() {
		// Asks the host what it has, for the rows below.
		a.followLanguageServerHost()
		ui.Text(tr("The open workspace is on another machine: its language servers run there and are downloaded to it.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.MaxWidth(560))
	}
	search := searchField(bind(&a.lsp.catalogQuery))
	search.Placeholder(tr("Search by language, server, or command"))
	recordedField(search.Element).Label(tr("Search language servers")).Style(s.MaxWidth(560))
	// The search field stays while the catalog scrolls in the rest of the page.
	ui.ScrollView().Label(tr("Language server results")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		for _, category := range []struct{ id, label string }{{"core", "CORE — Daily development"}, {"optional", "OPTIONAL — Enable per project"}, {"custom", "CUSTOM — User defined"}} {
			profiles := live(func() []languageServerProfile {
				out := make([]languageServerProfile, 0)
				for _, profile := range languageServerProfilesWithSettings(a.settings.LanguageServers) {
					if profile.Category == category.id && languageServerCatalogMatches(profile, a.lsp.catalogQuery) {
						out = append(out, profile)
					}
				}
				a.sortLanguageServerCatalogProfiles(out)
				return out
			})
			ui.Show(func() bool { return len(profiles()) > 0 }, func() {
				ui.Text(tr(category.label)).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Margin(8, 0, 2))
				ui.For(profiles, a.languageServerCatalogRowKey, func(profile languageServerProfile) {
					a.languageServerCatalogRow(profile)
				})
			})
		}
	})
}

// languageServerCatalogRowKey is all a catalog row shows, so the row is made
// again as any of it changes.
func (a *app) languageServerCatalogRowKey(profile languageServerProfile) string {
	return fmt.Sprint(profile, a.languageServerCatalogProfileEnabled(profile), a.lsp.installing[profile.ID],
		a.lsp.uninstalling[profile.ID], a.ownedManagedLanguageServer(profile.ID), a.lsp.catalogSelected == profile.ID,
		a.lsp.drafts[profile.ID] != nil, a.remoteLanguageServerProgram(profile.ID), a.canInstallLanguageServer(profile.ID))
}

func (a *app) toggleLanguageServerProfile(profile languageServerProfile, enabled bool) {
	if a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
		return
	}
	a.invalidateLanguageServerTest()
	if enabled && !profile.Custom && !a.languageServerExecutableAvailable(profile) {
		// Expanded checkboxes are bound to their draft and have already changed
		// by the time they reach this shared guard. Roll those bindings back too.
		if profile.ID == goLanguageServerID {
			a.lsp.goEnabled = false
		} else if draft := a.lsp.drafts[profile.ID]; draft != nil {
			draft.Enabled = false
		}
		a.notify("warning", tr("Download required"), trf("Download %s first, or configure an installed executable.", profile.Name))
		return
	}
	if profile.ID == goLanguageServerID {
		a.lsp.goEnabled = enabled
		a.storeGoLanguageServerDraft()
		return
	}
	draft := a.lsp.drafts[profile.ID]
	if draft == nil {
		return
	}
	draft.Enabled = enabled
	a.storeAdditionalLanguageServerDraft(profile.ID)
}

// customLanguageServerModal floats the add and edit form over Settings. A press
// outside does not close it: the form is long, and would lose what was typed.
func (a *app) customLanguageServerModal() {
	modalOverlay(func() bool { return a.settingsUI.open && a.lsp.customForm.Open }, func() {
		title := customLanguageServerTitle(a.lsp.customForm.ID)
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeCustomLanguageServerForm))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title))
			panel.Style(s.Width(620), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Overflow(s.Scroll),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.Children(a.customLanguageServerEditor)
		})
	})
}

func customLanguageServerTitle(id string) string {
	if id != "" {
		return "Edit custom language server"
	}
	return "Add custom language server"
}

func (a *app) customLanguageServerEditor() {
	form := &a.lsp.customForm
	field := func(value *string, label, hint, placeholder string) ui.Element {
		var element ui.Element
		settingRow(label, hint, func() {
			input := textInput(bind(value))
			input.Placeholder(placeholder)
			element = recordedField(input.Element).Label(tr(label)).Style(s.Grow(1))
		})
		return element
	}
	area := func(value *string, label, placeholder string) {
		settingRow(label, "", func() {
			input := textArea(bind(value))
			input.Placeholder(placeholder)
			input.Lines(2, 4).Style(s.MinHeight(0), s.Grow(1))
			input.Label(tr(label))
		})
	}
	// The modal around it is the card: no second border here.
	ui.Column().Style(s.Gap(10), s.Padding(15), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(tr(customLanguageServerTitle(form.ID))).Style(s.FontWeight(s.Bold), s.Grow(1))
			iconButton("Close", "Escape", closeIcon, nil, a.closeCustomLanguageServerForm)
		})
		field(&form.Name, "Custom server name", "", "ty").AutoFocus()
		field(&form.Description, "Custom server description", "", tr("Python type checking, navigation, and completion"))
		field(&form.Path, "Custom server executables", "Comma-separated executables, tried in order", "ty, /path/to/ty")
		area(&form.Arguments, "Custom server arguments", "server")
		area(&form.Probe, "Custom server version probe", "--version")
		area(&form.Extensions, "Custom server file extensions", ".py=python, .pyi=python")
		field(&form.DownloadURL, "Custom server download URL", "", "https://pypi.org/project/ty/")
		recordedInput(ui.Checkbox(bind(&form.Enabled), tr("Enable custom language server"))).Label(tr("Enable custom language server"))
		fieldProblem(func() string { return form.Error })
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeCustomLanguageServerForm))
			navPrimaryButton(tr("Save")).Label(tr("Save custom language server")).
				OnClick(handler(a.saveCustomLanguageServer))
		})
	})
}

func (a *app) languageServerCatalogProfileEnabled(profile languageServerProfile) bool {
	if profile.ID == goLanguageServerID {
		return a.lsp.goEnabled
	}
	draft := a.lsp.drafts[profile.ID]
	return draft != nil && draft.Enabled
}

func (a *app) sortLanguageServerCatalogProfiles(profiles []languageServerProfile) {
	slices.SortStableFunc(profiles, func(left, right languageServerProfile) int {
		leftEnabled := a.languageServerCatalogProfileEnabled(left)
		rightEnabled := a.languageServerCatalogProfileEnabled(right)
		if leftEnabled != rightEnabled {
			if leftEnabled {
				return -1
			}
			return 1
		}
		if order := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); order != 0 {
			return order
		}
		return strings.Compare(left.ID, right.ID)
	})
}

func languageServerCatalogMatches(profile languageServerProfile, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	values := []string{profile.ID, profile.Name, profile.Program, profile.Description}
	for extension, language := range profile.Extensions {
		values = append(values, extension, language)
	}
	for filename, language := range profile.Filenames {
		values = append(values, filename, language)
	}
	return slices.ContainsFunc(values, func(value string) bool { return strings.Contains(strings.ToLower(value), query) })
}

func (a *app) languageServerCatalogRow(profile languageServerProfile) {
	muted := s.TextColor(s.Palette.TextMuted)
	enabled := a.languageServerCatalogProfileEnabled(profile)
	installing := a.lsp.installing[profile.ID]
	uninstalling := a.lsp.uninstalling[profile.ID]
	busy := installing || uninstalling
	owned := a.ownedManagedLanguageServer(profile.ID)
	selected := a.lsp.catalogSelected == profile.ID
	off := func(disabled bool) func() bool { return func() bool { return disabled } }
	ui.Column().Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		s.Padding(10), s.Gap(8), s.Margin(0, 0, 10, 0), s.MaxWidth(600)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(profile.Name).Style(s.FontWeight(s.Bold))
					status, color := tr("Not configured"), muted
					if uninstalling {
						status, color = tr("Removing…"), s.TextColor(s.Palette.Warning)
					} else if installing {
						status, color = tr("Installing…"), s.TextColor(s.Palette.Warning)
					} else if enabled {
						status, color = tr("Enabled"), s.TextColor(s.Palette.Success)
						if !profile.Custom && !a.languageServerExecutableAvailable(profile) {
							// Switched on, but nothing to run: removed, or never downloaded.
							status, color = tr("Enabled")+" · "+tr("Download required"), s.TextColor(s.Palette.Warning)
						}
					}
					ui.Text(status).Style(color, smallText(1))
					if version := a.installedLanguageServerVersion(profile.ID); version != "" {
						ui.Text(version).Style(muted, smallText(1))
					}
				})
				ui.Text(languageServerProfileDescription(profile)).Style(muted, smallText(1))
				source := languageServerDownloadURLs[profile.ID]
				if profile.Custom {
					source = profile.DownloadURL
				}
				if source != "" {
					label := strings.TrimPrefix(strings.TrimPrefix(source, "https://"), "www.")
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(tr("Download source:")).Style(muted, smallText(2))
						recordedInput(ui.Link(label, source)).Style(smallText(2)).
							Label(tr("Open download source") + ": " + profile.Name).Tooltip(source)
					})
				}
				ui.Text(strings.TrimSpace(profile.Program+" "+strings.Join(profile.Arguments, " "))).
					Style(s.Font("monospace"), smallText(2), muted)
			})
			if uninstalling {
				ui.Spinner().Label(trf("Removing %s", profile.Name))
			} else if installing {
				ui.Spinner().Label(trf("Installing %s", profile.Name))
			}
			toggleLabel, toggleIcon := trf("Enable %s", profile.Name), switchIcon
			if enabled {
				toggleLabel, toggleIcon = trf("Disable %s", profile.Name), switchOnIcon
			}
			if system := a.languageServerSystemPath(profile); system != "" {
				// Running a copy that is not lazygitGo's: say where it is.
				ui.Text(tr("system")).Style(smallText(2), s.TextColor(s.Palette.TextMuted), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border), cornerRadius(8), s.Padding(1, 8)).
					Tooltip(trf("Using the system %s: %s", profile.Name, system))
			}
			flatToggleIconButton(toggleLabel, toggleLabel, toggleIcon, 16, 4, func() bool { return enabled }, func() {
				a.toggleLanguageServerProfile(profile, !enabled)
			})
			if !profile.Custom && a.canInstallLanguageServer(profile.ID) {
				installLabel, installIcon := "Download", downloadIcon
				if enabled && a.languageServerExecutableAvailable(profile) {
					installLabel, installIcon = "Update", updateIcon
				}
				flatIconButton(installLabel+" "+profile.Name, installLabel+" "+profile.Name, installIcon, 14, 6,
					off(busy), func() { a.installLanguageServer(profile.ID) })
			}
			removeLabel := trf("Remove managed %s", profile.Name)
			flatIconButton(removeLabel, removeLabel, trashIcon, 14, 6,
				off(busy || !owned), func() { a.removeManagedLanguageServer(profile.ID) })
			flatIconButton("Configure "+profile.Name, "Configure "+profile.Name, settingsIcon, 14, 6,
				off(busy), func() {
					if a.lsp.catalogSelected == profile.ID {
						a.lsp.catalogSelected = ""
					} else {
						a.lsp.catalogSelected = profile.ID
						a.loadLanguageServerVersions(profile.ID)
					}
				})
		})
		if selected {
			a.languageServerCatalogConfiguration(profile)
		}
	})
}

func (a *app) languageServerCatalogConfiguration(profile languageServerProfile) {
	if a.lsp.installing[profile.ID] || a.lsp.uninstalling[profile.ID] {
		return
	}
	if profile.Custom {
		ui.Row().Style(s.Gap(8)).Children(func() {
			iconTextButtonState("Edit custom definition", "Edit custom definition", editIcon, false, nil, func() {
				a.openCustomLanguageServerForm(profile.ID)
			})
			iconTextButtonState("Remove custom server", "Remove custom server", trashIcon, false, nil, func() {
				a.removeCustomLanguageServer(profile.ID)
			})
		})
	}
	isGo := profile.ID == goLanguageServerID
	var enabled *bool
	var path, arguments, formatter *string
	var checkLabel, checkName, pathHint, argumentsHint, formatterHint string
	var store, test func()
	if isGo {
		enabled, path, arguments, formatter = &a.lsp.goEnabled, &a.lsp.goPath, &a.lsp.goArgs, &a.lsp.goFormatterCommand
		checkLabel, checkName = tr("Enable gopls"), tr("Enable Go (gopls)")
		pathHint, argumentsHint, formatterHint = "gopls, /path/to/gopls", "-remote=auto", tr("gofmt")
		store, test = a.storeGoLanguageServerDraft, a.testGoLanguageServer
	} else {
		draft := a.lsp.drafts[profile.ID]
		if draft == nil {
			return
		}
		enabled, path, arguments, formatter = &draft.Enabled, &draft.Path, &draft.Arguments, &draft.Formatter
		checkLabel = trf("Enable %s", profile.Name)
		checkName = checkLabel
		pathHint = profile.Program + ", /path/to/" + profile.Program
		argumentsHint = strings.Join(profile.Arguments, "\n")
		formatterHint = tr("prettier --stdin-filepath {{file}}")
		store = func() { a.storeAdditionalLanguageServerDraft(profile.ID) }
		test = func() { a.testLanguageServerProfile(profile.ID) }
	}
	checked := bindFunc(func() bool { return *enabled }, func(on bool) {
		*enabled = on
		a.toggleLanguageServerProfile(profile, on)
	})
	recordedInput(ui.Checkbox(checked, checkLabel)).Label(checkName)
	a.languageServerVersionField(profile)
	field := func(value *string, label, hint, tooltip string) {
		input := textInput(bind(value))
		input.Placeholder(hint)
		input.OnChange(handler(store))
		recordedField(input.Element).Label(trf(label, profile.Name)).Tooltip(tooltip)
	}
	// Say which executable runs, so a copy found on PATH is not a mystery.
	if where := a.languageServerResolvedPath(profile, *path); where != "" {
		pathHint = where
	}
	field(path, "%s executable path", pathHint, tr("Comma-separated executables, tried in order"))
	if where := a.languageServerResolvedPath(profile, *path); where != "" {
		ui.Text(trf("Using %s", where)).Style(smallText(1), s.TextColor(s.Palette.TextMuted)).Tooltip(where)
	} else {
		ui.Text(tr("No executable found")).Style(smallText(1), s.TextColor(s.Palette.Warning))
	}
	area := textArea(bind(arguments))
	area.Placeholder(argumentsHint)
	area.Lines(2, 5)
	area.OnChange(handler(store))
	area.Label(trf("%s arguments", profile.Name))
	field(formatter, "%s formatter command", formatterHint, tr("Formatter reads source from stdin and writes formatted source to stdout; {{file}} is the current path."))
	if draft := a.lsp.drafts[profile.ID]; !isGo && draft != nil && pythonLanguageServer(profile.ID) {
		field(&draft.Environment, "%s virtual environment", tr(".venv, /path/to/venv"),
			tr("Folder of the virtual environment the server runs in; the workspace's .venv is used when empty"))
	}
	testing := live(func() bool { return a.lsp.testBusy && a.lsp.testID == profile.ID })
	testLabel := trf("Test %s", profile.Name)
	iconTextButtonState(testLabel, testLabel, terminalIcon, false, testing, test)
	if isGo {
		ui.Show(testing, func() { ui.Spinner().Label(tr("Testing language server")) })
	}
	type result struct {
		text string
		ok   bool
	}
	ui.DynamicOn(live(func() result {
		if a.lsp.testID != profile.ID {
			return result{}
		}
		return result{a.lsp.testResult, a.lsp.testOK}
	}), func(current result) {
		if current.text == "" {
			return
		}
		color := s.TextColor(s.Palette.Danger)
		if current.ok {
			color = s.TextColor(s.Palette.Success)
		}
		ui.Text(current.text).Style(color, smallText(1))
	})
}
