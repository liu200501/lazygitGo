package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// terminalSettings is the page with every option of the terminals.
func (a *app) terminalSettings() {
	settings := &a.settings
	choice := func(label, tooltip string, get func() bool, set func(bool)) {
		settingsSwitch(label, tooltip, bindFunc(get, func(on bool) {
			set(on)
			a.settingsChanged()
		}))
	}
	on := func(field *bool) func() bool { return func() bool { return *field } }
	off := func(field *bool) func() bool { return func() bool { return !*field } }
	settingsSection(func() {
		settingsGroup(terminalIcon, "Terminal", "Default layout for new terminal docks")
		settingRow("Default terminal position", "Where new terminal docks open", func() {
			for _, dock := range terminalDockChoices {
				chosen := func() bool { return normalizeTerminalDock(settings.TerminalDock) == dock }
				settingsOptionButton(terminalDockName(dock), chosen).
					Label(tr("Default terminal position") + ": " + terminalDockName(dock)).
					OnClick(handler(func() {
						// A Settings default must not unexpectedly relocate an existing
						// dock. Freeze that tab's current edge before saving the default.
						if len(a.term.sessions) > 0 && a.term.dock == "" {
							a.term.dock = a.terminalDock()
						}
						settings.TerminalDock = dock
						a.settingsChanged()
					}))
			}
		})
		choice("Terminal follows the app theme", "Use the colors of the app theme instead of the dark terminal",
			on(&settings.TerminalFollowTheme), func(v bool) { settings.TerminalFollowTheme = v })
		ui.Divider()
		settingsGroup(copyIcon, "Copy and paste", "What the mouse does in a terminal")
		choice("Copy on select", "Selecting text in a terminal copies it to the clipboard",
			on(&settings.TerminalCopyOnSelect), func(v bool) { settings.TerminalCopyOnSelect = v })
		choice("Copy or paste with a right click", "A right click copies the selection, or pastes when nothing is selected, instead of opening the menu",
			on(&settings.TerminalRightClickPaste), func(v bool) { settings.TerminalRightClickPaste = v })
		ui.Divider()
		settingsGroup(historyIcon, "Keep and restore", "What happens to terminals when a repository or lazygitGo closes")
		if termhost.Supported {
			choice("Keep terminals running in the background",
				"New local terminals go on when you close their repository's tab, and when lazygitGo quits or updates. Open the repository again to return to them.",
				on(&settings.KeepTerminals), func(v bool) {
					settings.KeepTerminals = v
					a.prepareKeeper()
				})
		}
		choice("Restore terminals that have ended",
			"When you open a repository again, also after the computer restarted, its terminal tabs, splits, names and folders come back with new shells. What ran in them does not.",
			on(&settings.RestoreTerminals), func(v bool) {
				settings.RestoreTerminals = v
				a.saveKeptTerminals()
			})
		ui.Show(live(on(&settings.RestoreTerminals)), func() {
			choice("Resume Claude Code and Codex", "A restored terminal in which one of them ran takes the same conversation up again",
				off(&settings.ResumeAgentsOff), func(v bool) { settings.ResumeAgentsOff = !v })
		})
		if termhost.Supported {
			ui.Row().Style(s.Gap(8)).Children(func() {
				navButton(tr("End all background terminals")).OnClick(handler(a.requestEndKeptTerminals))
			})
		}
		ui.Divider()
		settingsGroup(sparkIcon, "Terminal notifications", "Told in the system's notifications while you are not looking at the terminal. A click goes to it.")
		ui.Show(liveBool(func() bool { return settings.DesktopNotificationsOff }), func() {
			settingsNote(tr("System notifications are off. Turn them on in Behavior."), 1).Style(s.TextColor(s.Palette.Warning))
		})
		choice("When an agent needs you", "A coding agent asks a question or for permission",
			off(&settings.NotifyAgentWaitingOff), func(v bool) { settings.NotifyAgentWaitingOff = !v })
		choice("When an agent is done", "A coding agent has finished its work",
			off(&settings.NotifyAgentDoneOff), func(v bool) { settings.NotifyAgentDoneOff = !v })
		choice("When a long command finishes", "A command in a local terminal that took over 10 seconds has ended while you were in another app",
			off(&settings.NotifyTerminalCommandsOff), func(v bool) { settings.NotifyTerminalCommandsOff = !v })
		choice("When a program in a terminal asks to", "Notifications that programs send, also over SSH",
			off(&settings.NotifyTerminalProgramsOff), func(v bool) { settings.NotifyTerminalProgramsOff = !v })
	})
}
