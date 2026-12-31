package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
		a.shellSetting()
		a.startFolderSetting()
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
		choice("Fade the splits you are not in", "In a tab with splits, the terminals without the keyboard are paler",
			on(&settings.TerminalFadeSplits), func(v bool) { settings.TerminalFadeSplits = v })
		choice("Keep the folder panel open between workspaces", "When you choose another workspace, the panel stays open and shows its folder. Otherwise each workspace remembers whether its panel was open. A pinned panel always stays.",
			on(&settings.CardStaysOpen), func(v bool) { settings.CardStaysOpen = v })
		choice("CPU and memory in the folder panel", "Shows what lazygitGo uses at the bottom of the panel beside the terminals",
			off(&settings.CardUsageHidden), func(v bool) { settings.CardUsageHidden = !v })
		settingsChoiceCard("Tabs of the folder panel", "Click to toggle; drag to reorder", func() {
			ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(a.cardTabChips)
		})
		settingRow("Terminal transparency", "How much of the background image or effect shows through the terminals. Choose one in Appearance. The Terminals page then shows the Home image by itself; open repositories do only with that turned on there.", func() {
			ui.Text(live(func() string { return fmt.Sprintf("%.0f%%", settings.TerminalTransparency*100) })).
				Style(s.TextColor(s.Palette.TextMuted), s.Width(42))
			recordedInput(ui.Slider(bindFunc(func() float64 { return settings.TerminalTransparency }, func(v float64) {
				settings.TerminalTransparency = v
				a.settingsChanged()
			}), 0, 1)).Step(0.05).Label(tr("Terminal transparency")).Style(s.Width(180))
		})
		choice("Notify when something is copied", "Says so in the app when something was copied, in a terminal or anywhere else",
			off(&settings.CopyToastsOff), func(v bool) { settings.CopyToastsOff = !v })
		ui.Divider()
		a.terminalKeySettings()
		a.optionKeySetting()
		ui.Divider()
		settingsGroup(sparkIcon, "Agents", "Coding agents that run in these terminals show up here.")
		settingRow("Other coding agents", "Programs to list as agents besides those lazygitGo knows, by name, with commas between them", func() {
			textInput(bindFunc(func() string { return settings.AgentPrograms }, func(v string) {
				settings.AgentPrograms = v
				a.settingsChanged()
			})).Placeholder(tr("Program names")).Label(tr("Other coding agents")).Style(s.Width(260))
		})
		ui.Divider()
		settingsGroup(sparkIcon, "Sounds", "Heard also when system notifications are off")
		choice("Play sounds", "When an agent needs you, or finishes while you are not looking at its terminal",
			off(&settings.AgentSoundsOff), func(v bool) { settings.AgentSoundsOff = !v })
		ui.Show(live(off(&settings.AgentSoundsOff)), func() {
			choice("Also while you look at the terminal", "An agent that finishes is heard even when its terminal is in front of you",
				on(&settings.AgentSoundsWatched), func(v bool) { settings.AgentSoundsWatched = v })
		})
		for _, sound := range [...]struct {
			label string
			news  agentNews
		}{{"An agent needs you", newsWaiting}, {"An agent finished", newsDone}} {
			a.agentSoundSetting(sound.label, sound.news)
		}
		ui.Divider()
		settingsGroup(terminalIcon, "Terminal notifications", "Told in the system's notifications while you are not looking at the terminal. A click goes to it.")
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
