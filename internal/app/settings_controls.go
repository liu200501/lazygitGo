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
	setResourceReadoutVisible(a.statusActionVisible("resource-usage"))
	refreshTrayMenu()
	a.applyTerminalSettings()
	a.changed()
}

// soughtSetting is the label of the setting a search result was chosen for,
// until the page builds it and scrolls to it. soughtSection is the heading to
// scroll to for one the page shows only at times, such as a form's field.
var soughtSetting, soughtSection string

// settingsSections names the heading above each option that may be absent, or
// that has no label of its own to find.
var settingsSections = map[string]string{
	"Customize theme": "Theme", "Background opacity": "Home background",
	"Background fetch interval": "Background fetch",
	"Editor command":            "Presets", "Add editor": "Presets",
	"Manage repositories": "Cache", "Refresh cache size": "Cache", "Clear cache": "Cache",
	"Zoekt search indexes": "Cache", "Cached avatars": "Cache",
	"Apply": "Network", "Clear": "Network",
	"Name": "Custom commands", "Command": "Custom commands", "Shortcut": "Custom commands",
	"Profile name": "SSH profiles", "Host": "SSH profiles", "Username": "SSH profiles", "Port": "SSH profiles",
	"Authentication": "SSH profiles", "Private key": "SSH profiles", "Key passphrase": "SSH profiles",
	"Password": "SSH profiles", "Default remote folder": "SSH profiles",
	"Updates": "Version",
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

// settingRow is one labelled control, with its label and hint on the left and
// the control on the right.
func settingRow(label, hint string, control func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.MinHeight(48)).Children(func() {
		ui.Column().Style(s.Gap(3), s.Width(154)).Children(func() {
			revealSetting(ui.Text(tr(label)).Style(s.FontWeight(s.Bold)), label)
			if hint != "" {
				ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
			}
		})
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(control)
	})
}
