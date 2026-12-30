package app

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hostingToolPathsUIState is the dialog where the user says where gh or glab is,
// for when the app cannot find it on its own.
type hostingToolPathsUIState struct {
	open    bool
	program string // gh or glab
	value   string
	// checkedFor is the value the rest was read for, so the file system is read
	// once per edit rather than every frame.
	checkedFor string
	checked    bool
	where      string // what would run; "" when not found
	err        error  // why the entry cannot be used
}

// applyHostingToolPaths gives the hosting CLI lookup the saved locations.
func applyHostingToolPaths(settings appSettings) {
	paths, _ := repository.ParseHostingToolPaths(settings.HostingToolPaths)
	repository.SetHostingToolPaths(paths)
}

// hostingToolEntry is the user's own path of gh or glab, "" for none.
func (a *app) hostingToolEntry(program string) string {
	paths, _ := repository.ParseHostingToolPaths(a.settings.HostingToolPaths)
	return repository.HostingToolEntry(program, paths)
}

func (a *app) openHostingToolPath(program string) {
	a.hostingToolPaths = hostingToolPathsUIState{open: true, program: program, value: a.hostingToolEntry(program)}
}

// hostingToolPathEntry is what was typed. A path copied in the file manager of
// Windows comes in quotes.
func (a *app) hostingToolPathEntry() string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(a.hostingToolPaths.value), `"`))
}

// refreshHostingToolPathCheck looks at the entry again after an edit.
func (a *app) refreshHostingToolPathCheck() {
	state := &a.hostingToolPaths
	if state.program == "" || state.checked && state.checkedFor == state.value {
		return
	}
	state.checked, state.checkedFor = true, state.value
	entry := a.hostingToolPathEntry()
	if entry == "" {
		state.err = nil
		state.where, _ = repository.ResolveHostingProgramWith(state.program, nil)
		return
	}
	state.where, state.err = repository.CheckHostingToolPath(state.program, entry)
}

// hostingToolPathProblem is the translated reason an entry cannot be used.
func hostingToolPathProblem(program string, err error) string {
	switch {
	case errors.Is(err, repository.ErrToolPathMissing):
		return tr("Not found")
	case errors.Is(err, repository.ErrToolPathEmptyFolder):
		return trf("This folder does not contain %s", program)
	case errors.Is(err, repository.ErrToolPathWrongName):
		return trf("The file is not named %s", program)
	case errors.Is(err, repository.ErrToolPathNotExecutable):
		return tr("The file is not executable")
	}
	return tr("Cannot be used")
}

func (a *app) saveHostingToolPath() {
	state := &a.hostingToolPaths
	state.checked = false // check what is on disk now
	a.refreshHostingToolPathCheck()
	if state.err != nil {
		return
	}
	a.settings.HostingToolPaths = repository.ReplaceHostingToolEntry(state.program, a.hostingToolPathEntry(), a.settings.HostingToolPaths)
	applyHostingToolPaths(a.settings)
	a.saveSettings()
	state.open = false
	a.notifyTranslated("success", trf("%s path saved", state.program), "Pull requests are reloading with the new paths.")
	a.notifyHostingAccessChanged()
	a.reloadChangeRequestsAfterAccessChange()
}

func (a *app) browseHostingTool() {
	program := a.hostingToolPaths.program
	options := mygo.OpenDialogOptions{Parent: a.window, Title: trf("Choose the folder %s is in", program), ButtonLabel: tr("Choose folder"), Directory: true}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			state := &a.hostingToolPaths
			if !state.open || state.program != program || err == nil && len(paths) == 0 {
				return false
			}
			if err != nil {
				a.notifyTranslated("error", "Cannot be used", safeError(err))
				return true
			}
			state.value = paths[0]
			return true
		})
	}()
}

func (a *app) hostingToolPathsModal() {
	state := &a.hostingToolPaths
	ui.DynamicOn(live(func() string { return state.program }), func(program string) {
		title := trf("%s path", program)
		a.repositoryFormModal(&state.open, 600, title, "", folderIcon, func() {
			a.refreshHostingToolPathCheck()
			// The check follows what is typed.
			ui.Watch(uiRevision().Get, func(_, _ int) { a.refreshHostingToolPathCheck() })
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					input := textInput(bind(&state.value)).Placeholder("/usr/local/bin/" + program).OnSubmit(handler(a.saveHostingToolPath))
					recordedField(input.Element).Label(title).AutoFocus().Style(s.Grow(1), s.MinWidth(80))
					iconButton("Choose folder", trf("Choose the folder %s is in", program), folderIcon, nil, a.browseHostingTool)
				})
				type look struct{ where, problem string }
				ui.DynamicOn(live(func() look {
					l := look{where: state.where}
					if state.err != nil {
						l.problem = hostingToolPathProblem(program, state.err)
					} else if l.where == "" {
						l.problem = tr("Not found")
					}
					return l
				}), func(l look) {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						if l.problem != "" {
							ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
							ui.Text(l.problem).Style(smallText(1), s.TextColor(s.Palette.Danger))
							return
						}
						ui.Icon(commandSuccessIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
						ui.Text(l.where).Tooltip(l.where).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				})
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				cacheInfoBadge(title, "Enter the program or the folder it is in. Leave it empty to use the one the app finds. A repository on an SSH server uses the tool there, unless Git setup says otherwise.")
				ui.Spacer()
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { state.open = false }))
				navPrimaryButton(tr("Save and reload")).OnClick(handler(a.saveHostingToolPath))
			})
		})
	})
}
