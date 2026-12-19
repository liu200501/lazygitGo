package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

import ()

// themeEditorNewThemeButton appears only for a saved theme. While a draft is
// unsaved its Create/Cancel actions own the row, with no second Add button.
func (a *app) themeEditorNewThemeButton() {
	ui.Show(live(func() bool { return a.settingsUI.themeEditorIndex >= 0 }), func() {
		flatIconButton("New theme", "Start another custom theme from the colors on screen",
			plusIcon, 15, 5, nil, a.beginNewCustomTheme)
	})
}

// selectThemeEditorName loads a saved theme for editing. In Visual mode it
// also becomes the active theme; JSON mode keeps its preview independent.
func (a *app) selectThemeEditorName(name string) {
	state := &a.settingsUI
	for index, saved := range a.settings.CustomThemes {
		if !strings.EqualFold(name, saved.Name) {
			continue
		}
		state.themeEditorName = saved.Name
		state.themeEditorNameErr = ""
		if index == state.themeEditorIndex {
			return
		}
		a.editCustomTheme(index)
		a.seedThemeJSON()
		if state.themeEditorMode == themeEditorVisual {
			a.settings.Theme = customThemeValue(saved.Name)
			a.settings.Accent = ""
			a.settingsChanged()
		}
		return
	}
}

// beginNewCustomTheme starts a separate draft from the palette on screen and
// puts its name field first, rather than overloading the saved-theme selector.
func (a *app) beginNewCustomTheme() {
	a.startNewCustomTheme()
	state := &a.settingsUI
	state.themeEditorDraft.customThemeSetting = a.customThemeFrom(a.settings.Theme, a.screenTheme())
	a.seedThemeJSON()
	state.themeEditorNameFocus.request()
}

// saveThemeEditorName applies the name form's single explicit action.
func (a *app) saveThemeEditorName() {
	if a.settingsUI.themeEditorIndex >= 0 {
		a.renameSelectedTheme()
		return
	}
	a.createCustomTheme()
}

func (a *app) createCustomTheme() {
	state := &a.settingsUI
	if len(state.themeEditorDraft.Colors) == 0 {
		state.themeEditorDraft.customThemeSetting = a.customThemeFrom(a.settings.Theme, a.screenTheme())
	}
	a.useCustomTheme()
	if state.themeEditorIndex >= 0 {
		a.seedThemeJSON()
	}
}

func (a *app) renameSelectedTheme() {
	state := &a.settingsUI
	name := strings.TrimSpace(state.themeEditorName)
	if problem := a.themeNameProblem(name, state.themeEditorIndex); problem != "" {
		state.themeEditorNameErr = problem
		return
	}
	theme := a.editedTheme()
	if a.settings.Theme == customThemeValue(theme.Name) {
		a.settings.Theme = customThemeValue(name)
	}
	theme.Name = name
	state.themeEditorName = name
	state.themeEditorNameErr = ""
	state.themeEditorRenaming = false
	a.seedThemeJSON()
	a.settingsChanged()
}

// cancelThemeEditorName discards an unfinished rename or draft. Cancelling a
// new draft returns to the previous saved theme, or the first saved theme, so
// theme switching stays inside the dialog.
func (a *app) cancelThemeEditorName() {
	state := &a.settingsUI
	state.themeEditorNameErr = ""
	if state.themeEditorIndex >= 0 {
		state.themeEditorName = a.editedTheme().Name
		state.themeEditorRenaming = false
		return
	}
	index := customThemeIndex(a.settings.CustomThemes, state.themeEditorPrevious)
	if index < 0 && len(a.settings.CustomThemes) > 0 {
		index = 0
	}
	if index >= 0 {
		a.editCustomTheme(index)
		a.seedThemeJSON()
		if state.themeEditorMode == themeEditorVisual {
			a.settings.Theme = customThemeValue(a.editedTheme().Name)
			a.settings.Accent = ""
			a.settingsChanged()
		}
		return
	}
	state.themeEditorOpen = false
	state.themeEditorJSON = themeJSONDraft{}
}

// themeEditorNamePicker is either a saved-theme selector and its actions, or
// a name form for a new theme / rename. It never infers navigation from typing.
func (a *app) themeEditorNamePicker() {
	state := &a.settingsUI
	type shape struct {
		picking, saved, jsonMode bool
		names, current           string
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.DynamicOn(live(func() shape {
			now := shape{
				picking:  state.themeEditorIndex >= 0 && !state.themeEditorRenaming,
				saved:    state.themeEditorIndex >= 0,
				jsonMode: state.themeEditorMode == themeEditorJSONMode,
			}
			if now.picking {
				now.current = a.editedTheme().Name
				for _, saved := range a.settings.CustomThemes {
					now.names += saved.Name + "\n"
				}
			}
			return now
		}), func(now shape) {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
				if now.picking {
					a.themeEditorSavedPicker()
				} else {
					a.themeEditorNameForm(now.saved)
				}
				if now.jsonMode {
					a.themeEditorNewThemeButton()
				}
			})
		})
	})
	ui.Show(live(func() bool { return state.themeEditorIndex < 0 }), func() {
		ui.Text(tr("Save or reset the current new theme before adding another.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
	ui.Show(live(func() bool { return state.themeEditorNameErr != "" }), func() {
		ui.Text(live(func() string { return state.themeEditorNameErr })).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
}

func (a *app) themeEditorSavedPicker() {
	state := &a.settingsUI
	names := make([]string, len(a.settings.CustomThemes))
	for index, saved := range a.settings.CustomThemes {
		names[index] = saved.Name
	}
	chosen := bindFunc(func() string { return a.editedTheme().Name }, func(name string) {
		state.themeEditorName = name
		a.selectThemeEditorName(name)
	})
	recordedInput(ui.Select(chosen, names)).Label(tr("Custom theme")).Tooltip(tr("Switch to another saved theme")).Style(s.Grow(1))
	flatIconButton("Rename theme", "Rename theme", editIcon, 15, 5, nil, func() {
		state.themeEditorRenaming = true
		state.themeEditorName = a.editedTheme().Name
		state.themeEditorNameErr = ""
		state.themeEditorNameFocus.request()
	})
	flatIconButton("Delete this custom theme", "Delete this custom theme", trashIcon, 15, 5, nil, func() {
		a.confirmDeleteCustomTheme(a.editedTheme().Name)
	})
}

func (a *app) themeEditorNameForm(rename bool) {
	state := &a.settingsUI
	input := ui.TextInput(bind(&state.themeEditorName)).Placeholder(tr("Theme name")).
		OnChange(handler(func() { state.themeEditorNameErr = "" })).OnSubmit(handler(a.saveThemeEditorName))
	field := recordedField(input.Element).Label(tr("Theme name")).Style(s.Grow(1), s.MinWidth(0))
	focusOnRequest(field, &state.themeEditorNameFocus)
	action := "Create theme"
	if rename {
		action = "Rename theme"
	}
	primaryIconButton(action, action, commitIcon, nil, a.saveThemeEditorName)
	flatIconButton("Cancel", "Cancel", closeIcon, 15, 5, nil, a.cancelThemeEditorName)
}
