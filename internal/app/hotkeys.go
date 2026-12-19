package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hotkeysSwitch renders the stacked preferences used by Settings. The stored
// flags stay inverted for compatibility with existing settings files.
func (a *app) hotkeysSwitch() {
	enabled := bindFunc(func() bool { return !a.settings.DisableShortcuts }, func(on bool) {
		a.settings.DisableShortcuts = !on
		a.settingsChanged()
		if a.settings.DisableShortcuts {
			a.notify("info", "Keyboard shortcuts disabled", tr("The header icons keep every action reachable."))
		} else {
			a.notify("success", "Keyboard shortcuts enabled", tr("Press ? to show keyboard shortcuts."))
		}
	})
	notifications := bindFunc(func() bool { return !a.settings.DisableShortcutToasts }, func(on bool) {
		a.settings.DisableShortcutToasts = !on
		a.settings.ShortcutToastsConfigured = true
		a.settingsChanged()
	})
	ui.Column().Style(s.Gap(12)).Children(func() {
		settingsSwitch("Enable keyboard shortcuts", "Enable keyboard shortcuts", enabled)
		settingsSwitch("Shortcut notifications",
			"Show shortcut acknowledgements while keeping Command Log and operation notifications visible.", notifications)
	})
}
