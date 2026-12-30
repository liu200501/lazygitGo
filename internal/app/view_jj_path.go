package app

import (
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// jjSettings lets the user say where jj is when the app cannot find it. It is
// for this machine: an SSH host or a container uses its own.
func (a *app) jjSettings() {
	settingsGroup(commitIcon, "Jujutsu", "Where jj is when the app cannot find it")
	settingRow("jj path", "Executable or its folder; empty looks for it", func() {
		input := textInput(bindFunc(func() string { return a.settings.JJPath }, func(v string) {
			a.settings.JJPath = strings.TrimSpace(v)
			a.jjPathEdited = true
			repository.SetJJPath(a.settings.JJPath)
			a.settingsChanged()
		}))
		// Empty follows what is found, so that is what the empty field shows.
		input.Placeholder(live(func() string {
			if path, ok := repository.DetectJJ(); ok {
				return path
			}
			return tr("Not found")
		})).Label(tr("jj path")).Style(s.Grow(1))
		recordedField(input.Element)
	})
	// Only a path that cannot be used needs saying.
	problem := func() string {
		entry := a.settings.JJPath
		if entry == "" {
			return ""
		}
		_, err := repository.CheckJJPath(entry)
		switch {
		case err == nil:
			return ""
		case errors.Is(err, repository.ErrJJPathEmptyFolder):
			return trf("This folder does not contain %s", "jj")
		case errors.Is(err, repository.ErrJJPathNotExecutable):
			return tr("The file is not executable")
		}
		return tr("Not found") + ": " + entry
	}
	ui.Show(live(func() bool { return problem() != "" }), func() {
		ui.Text(live(problem)).Style(s.TextColor(s.Palette.Warning), smallText(1), s.MaxWidth(560))
	}, nil)
}

// reopenAfterJJPath opens the repository again if it was read without jj and
// the settings just changed where jj is: jj is only looked for on opening.
func (a *app) reopenAfterJJPath() {
	edited := a.jjPathEdited
	a.jjPathEdited = false
	if edited && a.session != nil && len(a.snapshot.Warnings) > 0 {
		a.beginOpenWithPolicy(openAllowPlainEditor)
	}
}

// jjPathUIState is the dialog where the user says where jj is.
type jjPathUIState struct {
	open  bool
	value string
}

func (a *app) openJJPath() {
	a.jjPathDialog = jjPathUIState{open: true, value: a.settings.JJPath}
}

// jjPathStatus says what the typed entry would do: the program it names, or
// what is found when it is empty.
func jjPathStatus(entry string) (text string, ok bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		if path, found := repository.DetectJJ(); found {
			return path, true
		}
		return tr("Not found"), false
	}
	path, err := repository.CheckJJPath(entry)
	switch {
	case err == nil:
		return path, true
	case errors.Is(err, repository.ErrJJPathEmptyFolder):
		return trf("This folder does not contain %s", "jj"), false
	case errors.Is(err, repository.ErrJJPathNotExecutable):
		return tr("The file is not executable"), false
	}
	return tr("Not found"), false
}

func (a *app) saveJJPath() {
	state := &a.jjPathDialog
	entry := strings.TrimSpace(state.value)
	if entry != "" {
		if _, err := repository.CheckJJPath(entry); err != nil {
			return
		}
	}
	a.settings.JJPath = entry
	repository.SetJJPath(entry)
	a.saveSettings()
	state.open = false
	a.jjPathEdited = true
	a.reopenAfterJJPath()
	a.notifyTranslated("success", "jj path saved", "jj commands on this computer now use it.")
}

func (a *app) jjPathModal() {
	state := &a.jjPathDialog
	a.repositoryFormModal(&state.open, 600, "jj path", "", folderIcon, func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			input := textInput(bind(&state.value)).Placeholder(tr("Executable or its folder; empty looks for it")).OnSubmit(handler(a.saveJJPath))
			recordedField(input.Element).Label(tr("jj path")).AutoFocus()
			ui.DynamicOn(live(func() string {
				text, ok := jjPathStatus(state.value)
				if ok {
					return "+" + text
				}
				return "-" + text
			}), func(key string) {
				text, ok := key[1:], key[0] == '+'
				icon, color := commandSuccessIcon, s.Palette.Success
				if !ok {
					icon, color = closeIcon, s.Palette.Danger
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(icon).Style(s.FontSize(12), s.TextColor(color))
					ui.Text(text).Tooltip(text).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			cacheInfoBadge("jj path", "Enter the jj executable or the folder that holds it. Leave it empty to let the app find it. SSH workspaces and containers use their own jj.")
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { state.open = false }))
			navPrimaryButton(tr("Save")).OnClick(handler(a.saveJJPath))
		})
	})
}
