package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The prefix is a key after which the next one is a command, as in tmux and
// herdr. It is off unless the user chooses one, as the shell loses that key.

type terminalPrefixChoice struct {
	id, label string
	key       boundKey
}

var terminalPrefixes = []terminalPrefixChoice{
	{"ctrl+b", "Ctrl+B", boundKey{ui.Ctrl, ui.KeyB}},
	{"ctrl+a", "Ctrl+A", boundKey{ui.Ctrl, ui.KeyA}},
	{"ctrl+space", "Ctrl+Space", boundKey{ui.Ctrl, ui.KeySpace}},
}

type prefixState int

const (
	prefixIdle prefixState = iota
	prefixWaits
	// prefixResizes has the letters move the divider until another key.
	prefixResizes
	prefixHelps
)

// prefixCommand is a command after the prefix. The first of its keys is the one
// shown, by name, and the one the user can change (terminal_prefix_keys.go). shell names one that the window does.
type prefixCommand struct {
	id          string
	keys        []boundKey
	name, label string
	run         func(a *app)
	shell       string
}

func plain(key ui.Key) boundKey   { return boundKey{0, key} }
func shifted(key ui.Key) boundKey { return boundKey{ui.Shift, key} }

var splitWays = []struct {
	key, arrow ui.Key
	way        splitDirection
}{{ui.KeyH, ui.KeyLeft, splitLeft}, {ui.KeyJ, ui.KeyDown, splitDown}, {ui.KeyK, ui.KeyUp, splitUp}, {ui.KeyL, ui.KeyRight, splitRight}}

func prefixCommands() []prefixCommand {
	return []prefixCommand{
		{"tab-new", []boundKey{plain(ui.KeyC)}, "c", "New terminal tab", (*app).newTerminalTab, ""},
		{"tab-next", []boundKey{plain(ui.KeyN)}, "n", "Go to the next terminal tab", func(a *app) { a.cycleTerminalTab(1) }, ""},
		{"tab-previous", []boundKey{plain(ui.KeyP)}, "p", "Go to the previous terminal tab", func(a *app) { a.cycleTerminalTab(-1) }, ""},
		{"tab-rename", []boundKey{shifted(ui.KeyT), plain(ui.KeyComma)}, "T", "Rename tab", func(a *app) { a.openTerminalGroupRename(a.activeTerminalGroup()) }, ""},
		{"tab-close", []boundKey{shifted(ui.KeyX), shifted(ui.Key7)}, "X", "Close terminal tab", (*app).closeTerminalTabByKey, ""},
		{"split-right", []boundKey{plain(ui.KeyV), shifted(ui.Key5)}, "v", "Split terminal right", (*app).splitTerminalRight, ""},
		{"split-below", []boundKey{plain(ui.KeyMinus), shifted(ui.KeyQuote)}, "-", "Split terminal below", (*app).splitTerminalBelow, ""},
		{"zoom", []boundKey{plain(ui.KeyZ)}, "z", "Maximize terminal", func(a *app) { a.toggleTerminalZoom(a.activeTerminal().id) }, ""},
		{"close", []boundKey{plain(ui.KeyX)}, "x", "Close terminal", (*app).closeTerminalByKey, ""},
		{"resize", []boundKey{plain(ui.KeyR)}, "r", "Resize the split with h j k l", func(a *app) {
			if a.terminalIsSplit() {
				a.term.prefix = prefixResizes
			}
		}, ""},
		{"copy-mode", []boundKey{plain(ui.KeyBracketLeft)}, "[", "Copy mode", func(a *app) { a.startCopyMode(a.activeTerminal().id) }, ""},
		{"goto", []boundKey{plain(ui.KeyG), plain(ui.KeyW)}, "g", "Go to a terminal or agent", nil, "goto"},
		{"workspace-new", []boundKey{shifted(ui.KeyN)}, "N", "New workspace", nil, "workspace-new"},
		{"workspace-rename", []boundKey{shifted(ui.KeyW)}, "W", "Rename workspace", nil, "workspace-rename"},
		{"workspace-close", []boundKey{shifted(ui.KeyD)}, "D", "Close workspace", nil, "workspace-close"},
	}
}

func (a *app) terminalPrefix() (boundKey, bool) {
	for _, choice := range terminalPrefixes {
		if choice.id == a.settings.TerminalPrefix && !a.settings.DisableShortcuts {
			return choice.key, true
		}
	}
	return boundKey{}, false
}

// terminalModeKey takes a key for copy mode, or for the prefix and what follows
// it. What it leaves goes to the terminal's shortcuts and the shell.
func (a *app) terminalModeKey(id uint64, mods ui.Modifiers, key ui.Key) bool {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return false
	}
	pressed := boundKey{mods, key}
	prefix, on := a.terminalPrefix()
	state := a.term.prefix
	if !on {
		state = prefixIdle
	}
	if state == prefixIdle {
		if on && pressed == prefix {
			a.term.prefix = prefixWaits
			redraw()
			return true
		}
		if session.copying == nil {
			return false
		}
		// What is no key of its own may be a shortcut, but never the shell's.
		return a.copyModeKey(session, mods, key) || a.terminalTakesKey(mods, key) || session.copying != nil
	}
	if key == ui.KeyUnknown {
		return true // Shift alone, on its way to a capital
	}
	defer redraw()
	if index, _ := a.terminalSessionByID(id); index != a.term.active {
		a.term.active = index
	}
	for _, way := range splitWays {
		if key != way.key && key != way.arrow {
			continue
		}
		switch {
		case state == prefixResizes && mods == 0:
			a.resizeSplit(way.way)
			return true
		case mods == 0:
			a.term.prefix = prefixIdle
			a.focusSplit(way.way)
			return true
		case mods == ui.Shift:
			a.term.prefix = prefixIdle
			if a.terminalIsSplit() {
				if other := a.term.layout.beside(id, way.way); other != 0 {
					a.swapSplitWith(other)
				}
			}
			return true
		}
	}
	a.term.prefix = prefixIdle
	if state == prefixResizes {
		return true
	}
	if pressed == prefix {
		return false // twice is once for the shell
	}
	if pressed == shifted(ui.KeySlash) {
		a.term.prefix = prefixHelps
		return true
	}
	if mods == 0 && key >= ui.Key1 && key <= ui.Key9 {
		if groups := a.terminalGroups(); int(key-ui.Key1) < len(groups) {
			a.selectTerminalGroup(groups[key-ui.Key1])
			a.showTerminalSession(a.activeTerminal().id)
		}
		return true
	}
	if command, ok := a.prefixCommandFor(pressed); !ok {
		return true
	} else if command.run != nil {
		command.run(a)
	} else if a.terminalPrefixDoes != nil {
		a.terminalPrefixDoes(command.shell)
	}
	return true
}

// prefixDoes is what follows the prefix and is the window's to do.
func (s *shell) prefixDoes(name string) {
	list := &s.terminals
	key := list.shownKey()
	onPage := s.activeTab().isTerminals()
	switch name {
	case "goto":
		s.openTerminalPicker()
	case "workspace-new":
		s.showTerminals()
		s.newTerminalSpace()
	case "workspace-rename":
		if onPage && list.entry(key).free {
			list.renameSpace(key)
		}
	case "workspace-close":
		if space := list.space(key); onPage && space != nil && !space.first() {
			s.requestCloseSpace(key)
		}
	}
}

// prefixBadge says that the prefix waits for a key, or lists the keys.
func (a *app) prefixBadge(id uint64) {
	ui.DynamicOn(live(func() prefixState {
		if active := a.activeTerminal(); active == nil || active.id != id {
			return prefixIdle
		}
		return a.term.prefix
	}), func(state prefixState) {
		text := func(value string) { ui.Text(value).Style(smallText(1), s.SingleLine(true)) }
		switch state {
		case prefixWaits:
			terminalModeBadge().Children(func() { text(tr("Waiting for a key · ? lists them")) })
		case prefixResizes:
			terminalModeBadge().Children(func() { text(tr("Resize with h j k l · Esc ends")) })
		case prefixHelps:
			// Over the window: a split may be too low for the list.
			ui.Overlay(func() {
				terminalModeBadge().Style(s.Right(18), s.Bottom(48)).Label(tr("Prefix key")).Children(func() {
					row := func(key, label string) {
						ui.Row().Style(s.Gap(10)).Children(func() {
							ui.Text(key).Style(smallText(1), s.Width(64), s.TextColor(s.Palette.Accent), s.SingleLine(true))
							text(tr(label))
						})
					}
					for _, fixed := range prefixFixed[:3] {
						row(fixed.keys, fixed.label)
					}
					bound := a.prefixKeys()
					for _, command := range prefixCommands() {
						if ref := command.ref(); len(bound[ref.id]) > 0 {
							row(keyDefinitionChord(ref, bound[ref.id][0]), command.label)
						}
					}
				})
			})
		}
	})
}

func (a *app) terminalPrefixSetting() {
	settingRow("Prefix key", "Press it, then one more key, as in tmux: c opens a tab, v and - split, h j k l move, [ is copy mode, ? lists all. The shell no longer gets the prefix unless you press it twice.", func() {
		choose := func(id, label string) {
			settingsOptionButton(label, func() bool { return a.settings.TerminalPrefix == id }).Label(tr("Prefix key") + ": " + label).
				OnClick(handler(func() {
					a.settings.TerminalPrefix = id
					a.settingsChanged()
				}))
		}
		choose("", tr("Off"))
		for _, choice := range terminalPrefixes {
			choose(choice.id, choice.label)
		}
		ui.Show(live(func() bool { return a.settings.TerminalPrefix != "" }), func() {
			ui.Spacer()
			navButton(tr("Customize")).Label(tr("Customize keys after the prefix")).
				OnClick(handler(func() { a.settingsUI.prefixKeysOpen = true }))
		})
	})
}

// copyModeByKey starts copy mode in the terminal in front.
func (a *app) copyModeByKey() {
	if active := a.activeTerminal(); active != nil {
		a.startCopyMode(active.id)
		a.focusPane(fmt.Sprintf("terminal-%d", active.id))
	}
}
