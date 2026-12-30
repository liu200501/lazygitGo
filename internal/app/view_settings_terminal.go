package app

import (
	"fmt"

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
		ui.Divider()
		settingsGroup(fontIcon, "Terminal text", "Only for terminals, apart from the interface and code")
		a.settingNumber("Terminal font size", "Text size in terminals. Ctrl+= and Ctrl+- change it for one terminal", &settings.TerminalFontSize, 6, 40, 1)
		a.settingFont("Terminal font", "JetBrains Mono comes with the app, and so do the icons that a font lacks", "Search terminal fonts", &settings.TerminalFont)
		a.settingFontWeight("Terminal font weight", "Thickness of the text, 400 is regular", &settings.TerminalFontWeight)
		a.settingNumber("Terminal line spacing", "Row height as a multiple of the font's own. Above 1, lines drawn by programs may show gaps", &settings.TerminalLineHeight, 1, 2.5, 0.1)
		ui.Divider()
		settingsGroup(copyIcon, "Copy and paste", "What the mouse does in a terminal")
		choice("Copy on select", "Selecting text in a terminal copies it to the clipboard",
			on(&settings.TerminalCopyOnSelect), func(v bool) { settings.TerminalCopyOnSelect = v })
		choice("Copy or paste with a right click", "A right click copies the selection, or pastes when nothing is selected, instead of opening the menu",
			on(&settings.TerminalRightClickPaste), func(v bool) { settings.TerminalRightClickPaste = v })
		choice("Notify when something is copied", "Says so in the app when something was copied, in a terminal or anywhere else",
			off(&settings.CopyToastsOff), func(v bool) { settings.CopyToastsOff = !v })
		ui.Divider()
		a.terminalKeySettings()
		a.optionKeySetting()
		ui.Divider()
		settingsGroup(historyIcon, "Keep and restore", "What happens to terminals when a repository or lazygitGo closes")
		if termhost.Supported {
			choice("Keep terminals running in the background",
				"New terminals go on when you close their repository's tab, and when lazygitGo quits or updates. Open the repository again to return to them. On an SSH host or in a container this needs Python 3 there, and they also outlast a lost connection.",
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
		choice("Start every workspace with the app", "The terminals of all workspaces start when lazygitGo opens. Turned off, only the workspace you have open starts, and each other one when you choose it. Terminals kept running in the background go on either way.",
			off(&settings.OpenSpaceOnly), func(v bool) { settings.OpenSpaceOnly = !v })
		ui.Show(live(on(&settings.RestoreTerminals)), func() {
			choice("Start coding agents again", "An agent that ran in a restored terminal is started again. Claude Code, Codex, OpenCode, Pi and Grok go on with the same conversation, and others once you install the hook below.",
				off(&settings.ResumeAgentsOff), func(v bool) { settings.ResumeAgentsOff = !v })
			if termhost.Supported {
				settingRow("Conversations of other agents", "Lets Copilot, Cursor, Droid, Qwen Code and others go on with their conversation too, and tells apart two OpenCode or Pi in one folder", func() {
					navButton(tr("Settings")).Label(tr("Settings") + ": " + tr("Conversations of other agents")).OnClick(handler(func() {
						a.settingsUI.integrations.read()
						a.settingsUI.integrations.open = true
					}))
				})
				choice("Restore the text of terminals", "After the computer restarted, a restored terminal begins with what the old one showed. The text is saved in files on this computer, passwords and keys on screen included.",
					on(&settings.TerminalHistory), func(v bool) {
						settings.TerminalHistory = v
						if err := a.terminalStore().KeepHistory(v); err != nil {
							a.notify("error", "Setting not applied", safeError(err))
						}
					})
			}
			settingRow("Earlier terminals", "Copies of your tabs, splits and workspaces, for when some were closed by mistake", func() {
				navButton(tr("Show")).Label(tr("Show earlier terminals")).OnClick(handler(func() { a.settingsUI.terminalBackupsOpen = true }))
			})
		})
		if termhost.Supported {
			ui.Row().Style(s.Gap(8)).Children(func() {
				navButton(tr("End all background terminals")).OnClick(handler(a.requestEndKeptTerminals))
			})
		}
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
