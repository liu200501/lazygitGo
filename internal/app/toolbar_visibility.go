package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// toolbarAction describes one optional global action. IDs are persisted;
// labels follow the button's existing translation.
type toolbarAction struct {
	id    string
	label string
}

var headerToolbarActions = []toolbarAction{
	{id: "palette", label: "Command Palette"},
	{id: "fetch", label: "Fetch"},
	{id: "pull", label: "Pull"},
	{id: "push", label: "Push"},
	{id: "refresh", label: "Refresh"},
	{id: "editor", label: "Open in editor"},
	{id: "theme", label: "Theme"},
	{id: "settings", label: "Settings"},
}

var statusToolbarActions = []toolbarAction{
	{id: "problems", label: "Problems"},
	{id: "language-servers", label: "Language servers"},
	{id: "terminal", label: "Toggle terminal"},
	{id: "activity", label: "Activity & recovery"},
	{id: "pull-requests", label: "Git setup"},
	{id: "keyboard-shortcuts", label: "Keyboard shortcuts"},
	{id: "docs", label: "Documentation"},
	{id: "command-log", label: "Command log"},
	{id: "resource-usage", label: "CPU and memory usage"},
}

// normalizeHiddenToolbarActions drops unknown IDs and duplicates. Nil, like
// empty, hides nothing.
func normalizeHiddenToolbarActions(hidden []string, actions []toolbarAction) []string {
	if len(hidden) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(hidden))
	for _, action := range actions {
		if slices.Contains(hidden, action.id) {
			normalized = append(normalized, action.id)
		}
	}
	return normalized
}

func toolbarActionVisible(hidden []string, id string) bool {
	return !slices.Contains(hidden, id)
}

func (a *app) headerActionVisible(id string) bool {
	return toolbarActionVisible(a.settings.HiddenHeaderActions, id)
}

func (a *app) statusActionVisible(id string) bool {
	return toolbarActionVisible(a.settings.HiddenStatusActions, id)
}

// statusActionHere says the status bar has a place for the action. In the card
// beside the terminals it leaves out what is around it, the terminals, what sets
// up the app and what opens a tab; the CPU and memory have a setting of their own there.
func (a *app) statusActionHere(id string) bool {
	return a.onCard == nil || !slices.Contains([]string{"terminal", "resource-usage", "activity", "pull-requests", "keyboard-shortcuts"}, id)
}

func (a *app) anyHeaderActionVisible(ids ...string) bool {
	for _, id := range ids {
		if a.headerActionVisible(id) {
			return true
		}
	}
	return false
}

// setToolbarActionVisible updates one independent choice without imposing a
// minimum number of visible buttons.
func setToolbarActionVisible(hidden []string, actions []toolbarAction, id string, visible bool) []string {
	if visible {
		hidden = slices.DeleteFunc(slices.Clone(hidden), func(candidate string) bool { return candidate == id })
	} else if !slices.Contains(hidden, id) {
		hidden = append(slices.Clone(hidden), id)
	}
	return normalizeHiddenToolbarActions(hidden, actions)
}

// statusBarMenu is the status bar's right-click menu: one check item per
// optional button, like an editor's status bar, so a button is shown or hidden
// where it is. It edits the same list as Settings.
func (a *app) statusBarMenu(m *ui.Menu) {
	if a.onCard != nil {
		a.cardUsageItem(m)
	}
	for _, action := range statusToolbarActions {
		if !a.statusActionHere(action.id) {
			continue
		}
		visible := toolbarActionVisible(a.settings.HiddenStatusActions, action.id)
		m.Item(tr(action.label)).Checked(visible).OnClick(a.on(func() {
			a.settings.HiddenStatusActions = setToolbarActionVisible(a.settings.HiddenStatusActions, statusToolbarActions, action.id, !visible)
			a.settingsChanged()
		}))
	}
	if len(a.settings.HiddenStatusActions) > 0 {
		m.Separator()
		m.Item(tr("Show all status bar buttons")).OnClick(a.on(func() {
			a.settings.HiddenStatusActions = nil
			a.settingsChanged()
		}))
	}
}
