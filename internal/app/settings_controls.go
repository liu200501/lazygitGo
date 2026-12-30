package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsChanged stores a change and shows it with the new theme or metrics.
func (a *app) settingsChanged() {
	a.saveSettings()
	currentLanguage = normalizeLanguage(a.settings.Language)
	quitOnClose = a.settings.QuitOnClose
	applyResourceReadout(a.settings)
	setWorkingColor(a.settings)
	setBackdrop(a.settings)
	a.syncWindowPicture()
	refreshTrayMenu()
	a.applyTerminalSettings()
	a.syncWindowShortcut()
	a.changed()
}

// soughtSetting is the label of the setting a search result was chosen for,
// until the page builds it and scrolls to it. soughtSection is the heading to
// scroll to for one the page shows only at times, such as a form's field.
var soughtSetting, soughtSection string

// settingsSections names the heading above each option that may be absent, or
// that has no label of its own to find.
var settingsSections = map[string]string{
	"Customize theme": "Theme", "Background opacity": "Home background", "Home image in tabs": "Home background", "Effect in light themes": "Background effect", "Animate when unfocused": "Background effect", "Wind direction": "Background effect", "Wind strength": "Background effect", "Time on the ground": "Background effect", "Snow depth": "Background effect", "Boats on the water": "Background effect", "Fireworks display": "Background effect", "Riverside": "Background effect", "Tree position": "Background effect", "Viewpoint": "Background effect", "Effect speed": "Background effect", "Effect amount": "Background effect", "Lightning": "Background effect", "Star motion": "Background effect", "Star speed": "Background effect", "Star direction": "Background effect",
	"Rain direction": "Background effect", "Rain speed": "Background effect", "Rain amount": "Background effect", "Rain bounce": "Background effect",
	"Ripple size": "Background effect", "Ripple height": "Background effect", "Ripple brightness": "Background effect", "Ripple depth": "Background effect", "Ripple rings": "Background effect",
	"Background fetch interval":   "Background fetch",
	"When a long action finishes": "System notifications", "When my review is requested": "System notifications",
	"When the checks of my requests finish": "System notifications", "Send a test notification": "System notifications",
	"Start coding agents again": "Keep and restore", "Start every workspace with the app": "Keep and restore", "Restore the text of terminals": "Keep and restore", "Earlier terminals": "Keep and restore", "Conversations of other agents": "Keep and restore", "Keep terminals running in the background": "Keep and restore",
	"Editor command": "Presets", "Add editor": "Presets",
	"Manage repositories": "Cache", "Refresh cache size": "Cache", "Clear cache": "Cache",
	"Flit search indexes": "Cache", "Cached avatars": "Cache",
	"Apply": "Network", "Clear": "Network",
	"Name": "Custom commands", "Command": "Custom commands", "Shortcut": "Custom commands",
	"Profile name": "SSH profiles", "Host": "SSH profiles", "Username": "SSH profiles", "Port": "SSH profiles",
	"Authentication": "SSH profiles", "Private key": "SSH profiles", "Key passphrase": "SSH profiles",
	"Password": "SSH profiles", "Default remote folder": "SSH profiles",
	"Updates":  "Version",
	"Add hook": "Hooks", "Import hooks": "Hooks", "Reset hooks": "Hooks", "Test hooks": "Hooks",
}

func seekSetting(label string) {
	soughtSetting, soughtSection = label, settingsSections[label]
}

// revealSetting scrolls to row when it is the setting looked for, or its
// heading. The setting, built after its heading, has the last word.
func revealSetting(row ui.Element, label string) {
	switch label {
	case "":
		return
	case soughtSetting:
		soughtSetting, soughtSection = "", ""
	case soughtSection:
		soughtSection = ""
	default:
		return
	}
	row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
}

// settingsSwitchControl is a switch with its label beside it. value is a signal
// (bind, or bindFunc to run the preference's own work on the user's change).
func settingsSwitchControl(label, tooltip string, value *ui.Signal[bool]) {
	if tooltip == "" {
		tooltip = label
	}
	revealSetting(recordedInput(ui.Switch(value, "")).Label(tr(label)).Tooltip(tr(tooltip)), label)
	ui.Text(tr(label)).Style(s.SingleLine(true), smallText(1)).OnClick(handler(func() {
		value.Set(!value.Peek())
	}))
}

// settingsSwitch keeps every boolean preference in the same compact form: the
// switch itself first, then its readable label.
func settingsSwitch(label, tooltip string, value *ui.Signal[bool]) {
	ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
		settingsSwitchControl(label, tooltip, value)
	})
}

// settingRow is one labelled control, with its label on the left and the control
// on the right. Its explanation is in an info badge beside the label, so the page
// stays compact.
func settingRow(label, hint string, control func()) {
	settingRowOf(42, label, hint, control)
}

// settingRowInfo is settingRow for a form, where the rows are closer.
func settingRowInfo(label, hint string, control func()) {
	settingRowOf(34, label, hint, control)
}

func settingRowOf(height float32, label, hint string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(height)).Children(func() {
		ui.Row().Style(s.Width(154), s.NoShrink(true), s.Align(s.Center), s.Gap(6)).Children(func() {
			revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold), s.Shrink(1), s.MinWidth(0)), label)
			if hint != "" {
				ui.Box().Style(s.NoShrink(true)).Children(func() { cacheInfoBadge(label, hint) })
			}
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}
