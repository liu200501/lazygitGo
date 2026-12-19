package app

import (
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hostingToolPathsUIState is the dialog where the user says where gh and glab
// are, for when the app cannot find them on its own.
type hostingToolPathsUIState struct {
	open  bool
	value string
	// checkedFor is the value the entries and resolved paths were computed
	// for, so the file system is read once per edit rather than every frame.
	checkedFor string
	checked    bool
	parseErr   error
	entries    []hostingToolPathEntry
	resolved   [2]string // gh, glab: where each would run from; "" when not found
}

type hostingToolPathEntry struct {
	path  string
	found []string
	err   error
}

// applyHostingToolPaths gives the hosting CLI lookup the saved locations.
func applyHostingToolPaths(settings appSettings) {
	paths, _ := repository.ParseHostingToolPaths(settings.HostingToolPaths)
	repository.SetHostingToolPaths(paths)
}

func (a *app) openHostingToolPaths() {
	a.hostingToolPaths = hostingToolPathsUIState{open: true, value: a.settings.HostingToolPaths}
}

// refreshHostingToolPathChecks re-reads the entries after an edit.
func (a *app) refreshHostingToolPathChecks() {
	state := &a.hostingToolPaths
	if state.checked && state.checkedFor == state.value {
		return
	}
	state.checked, state.checkedFor = true, state.value
	paths, err := repository.ParseHostingToolPaths(state.value)
	state.parseErr = err
	state.entries = state.entries[:0]
	for _, path := range paths {
		found, err := repository.CheckHostingToolPath(path)
		state.entries = append(state.entries, hostingToolPathEntry{path: path, found: found, err: err})
	}
	for index, program := range []string{"gh", "glab"} {
		state.resolved[index], _ = repository.ResolveHostingProgramWith(program, paths)
	}
}

// hostingToolPathProblem is the translated reason an entry cannot be used.
func hostingToolPathProblem(err error) string {
	switch {
	case errors.Is(err, repository.ErrToolPathMissing):
		return tr("Not found")
	case errors.Is(err, repository.ErrToolPathEmptyFolder):
		return tr("This folder contains neither gh nor glab")
	case errors.Is(err, repository.ErrToolPathWrongName):
		return tr("The file is not named gh or glab")
	case errors.Is(err, repository.ErrToolPathNotExecutable):
		return tr("The file is not executable")
	}
	return tr("Cannot be used")
}

func (a *app) saveHostingToolPaths() {
	state := &a.hostingToolPaths
	state.checked = false // check what is on disk now
	a.refreshHostingToolPathChecks()
	if state.parseErr != nil {
		return
	}
	for _, entry := range state.entries {
		if entry.err != nil {
			return
		}
	}
	a.settings.HostingToolPaths = strings.TrimSpace(state.value)
	applyHostingToolPaths(a.settings)
	a.saveSettings()
	state.open = false
	a.notifyTranslated("success", "gh and glab paths saved", "Pull requests are reloading with the new paths.")
	a.notifyHostingAccessChanged()
	a.reloadChangeRequestsAfterAccessChange()
}

func (a *app) hostingToolPathsModal() {
	state := &a.hostingToolPaths
	a.repositoryFormModal(&state.open, 600, "gh and glab paths", "", folderIcon, func() {
		a.refreshHostingToolPathChecks()
		// The checks follow what is typed.
		ui.Watch(uiRevision().Get, func(_, _ int) { a.refreshHostingToolPathChecks() })
		ui.Column().Style(s.Gap(8)).Children(func() {
			input := ui.TextInput(bind(&state.value)).Placeholder(tr(`"/opt/Git Tools/gh", /usr/local/bin/glab`))
			recordedField(input.Element).Label(tr("gh and glab paths")).AutoFocus()
			ui.DynamicOn(live(func() string {
				var key strings.Builder
				fmt.Fprint(&key, state.parseErr != nil, state.resolved)
				for _, entry := range state.entries {
					fmt.Fprint(&key, "|", entry.path, entry.err, entry.found)
				}
				return key.String()
			}), func(string) { a.hostingToolPathChecks() })
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			cacheInfoBadge("gh and glab paths", "Enter executable or folder paths separated by commas. Use double quotes around paths containing commas. SSH workspaces use gh and glab on the remote machine.")
			ui.Spacer()
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(func() { state.open = false }))
			navPrimaryButton(tr("Save and reload")).OnClick(handler(a.saveHostingToolPaths))
		})
	})
}

func (a *app) hostingToolPathChecks() {
	state := &a.hostingToolPaths
	if state.parseErr != nil {
		ui.Text(tr("Wrap each quoted path in a pair of double quotes.")).Style(smallText(1), s.TextColor(s.Palette.Danger))
	}
	for _, entry := range state.entries {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			if entry.err != nil {
				ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				ui.Text(entry.path+" · "+hostingToolPathProblem(entry.err)).Tooltip(entry.path).
					Style(smallText(1), s.TextColor(s.Palette.Danger), s.SingleLine(true))
				return
			}
			ui.Icon(commandSuccessIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Success))
			ui.Text(entry.path+" · "+strings.Join(entry.found, ", ")).Tooltip(entry.path).
				Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	}
	for index, program := range []string{"gh", "glab"} {
		where := state.resolved[index]
		if where == "" {
			ui.Text(program+": "+tr("not found")).Style(smallText(1), s.TextColor(s.Palette.Warning))
			continue
		}
		ui.Row().Children(func() {
			a.monoChip(program+": "+where, s.Palette.Success).Tooltip(where).Style(s.MinHeight(18))
		})
	}
}
