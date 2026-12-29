package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The splits of a terminal tab by the keyboard: moving to the one beside,
// resizing, and changing places.

type splitDirection uint8

const (
	splitLeft splitDirection = iota
	splitRight
	splitUp
	splitDown
)

// splitResizeStep is how much of a split one key press moves its divider.
const splitResizeStep = 5

type splitRect struct {
	leaf                     *terminalLayoutNode
	left, top, right, bottom float32
}

// rects lays the shells out in a square of 1 by 1.
func (n *terminalLayoutNode) rects(left, top, right, bottom float32) []splitRect {
	switch {
	case n == nil:
		return nil
	case n.sessionID != 0:
		return []splitRect{{n, left, top, right, bottom}}
	case n.first == nil:
		return n.second.rects(left, top, right, bottom)
	case n.second == nil:
		return n.first.rects(left, top, right, bottom)
	}
	percent := n.percent
	if percent <= 0 || percent >= 100 {
		percent = 50
	}
	if n.below {
		at := top + (bottom-top)*percent/100
		return append(n.first.rects(left, top, right, at), n.second.rects(left, at, right, bottom)...)
	}
	at := left + (right-left)*percent/100
	return append(n.first.rects(left, top, at, bottom), n.second.rects(at, top, right, bottom)...)
}

// beside is the shell next to one in a direction, 0 for none: of those that
// touch its side, the one level with its middle or else nearest to that.
func (n *terminalLayoutNode) beside(id uint64, way splitDirection) uint64 {
	all := n.rects(0, 0, 1, 1)
	i := slices.IndexFunc(all, func(r splitRect) bool { return r.leaf.sessionID == id })
	if i < 0 {
		return 0
	}
	from := all[i]
	const slack = 0.0005
	best, bestOff := uint64(0), float32(2)
	for _, to := range all {
		if to.leaf == from.leaf {
			continue
		}
		var gap, low, high, middle float32
		switch way {
		case splitLeft:
			gap = from.left - to.right
		case splitRight:
			gap = to.left - from.right
		case splitUp:
			gap = from.top - to.bottom
		case splitDown:
			gap = to.top - from.bottom
		}
		if way == splitLeft || way == splitRight {
			low, high, middle = to.top, to.bottom, (from.top+from.bottom)/2
		} else {
			low, high, middle = to.left, to.right, (from.left+from.right)/2
		}
		if gap < -slack || gap > slack {
			continue
		}
		if off := max(low-middle, middle-high, 0); off < bestOff {
			best, bestOff = to.leaf.sessionID, off
		}
	}
	return best
}

func (n *terminalLayoutNode) holds(id uint64) bool {
	return n != nil && (n.sessionID == id && id != 0 || n.first.holds(id) || n.second.holds(id))
}

// divider is the nearest split around a shell that a direction moves.
func (n *terminalLayoutNode) divider(id uint64, below bool) *terminalLayoutNode {
	if n == nil || n.sessionID != 0 {
		return nil
	}
	for _, part := range [...]*terminalLayoutNode{n.first, n.second} {
		if part.holds(id) {
			if inner := part.divider(id, below); inner != nil {
				return inner
			}
		}
	}
	if n.below == below && n.first != nil && n.second != nil && n.holds(id) {
		return n
	}
	return nil
}

// terminalIsSplit says the tab in front has more than one shell.
func (a *app) terminalIsSplit() bool {
	return a.terminalVisible() && a.term.layout != nil && a.term.layout.sessionID == 0 && a.activeTerminal() != nil
}

func (a *app) focusSplit(way splitDirection) {
	if !a.terminalIsSplit() {
		return
	}
	if id := a.term.layout.beside(a.activeTerminal().id, way); id != 0 {
		a.showTerminalSession(id)
	}
}

func (a *app) resizeSplit(way splitDirection) {
	if !a.terminalIsSplit() {
		return
	}
	a.resizePane(a.activeTerminal().id, way, splitResizeStep)
}

// resizePane moves the divider next to a shell, and says whether there is one.
func (a *app) resizePane(id uint64, way splitDirection, step float32) bool {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return false
	}
	a.storeTerminalLayout()
	divider := a.term.layouts[session.groupID].divider(id, way == splitUp || way == splitDown)
	if divider == nil {
		return false
	}
	if way == splitLeft || way == splitUp {
		step = -step
	}
	divider.percent = min(max(divider.percent+step, 10), 90)
	a.saveKeptTerminals()
	return true
}

// swapSplit changes the places of the shell in front and the one after it, or
// before it with a negative delta. The keyboard stays with the shell.
func (a *app) swapSplit(delta int) {
	if !a.terminalIsSplit() {
		return
	}
	leaves := a.term.layout.rects(0, 0, 1, 1)
	id := a.activeTerminal().id
	i := slices.IndexFunc(leaves, func(r splitRect) bool { return r.leaf.sessionID == id })
	if i < 0 || len(leaves) < 2 {
		return
	}
	a.swapSplitWith(leaves[(i+delta+len(leaves))%len(leaves)].leaf.sessionID)
}

// swapSplitWith changes the places of the shell in front and another of its tab.
func (a *app) swapSplitWith(with uint64) {
	if !a.terminalIsSplit() {
		return
	}
	id := a.activeTerminal().id
	var one, other *terminalLayoutNode
	for _, r := range a.term.layout.rects(0, 0, 1, 1) {
		switch r.leaf.sessionID {
		case id:
			one = r.leaf
		case with:
			other = r.leaf
		}
	}
	first, _ := a.terminalSessionByID(id)
	second, _ := a.terminalSessionByID(with)
	if one == nil || other == nil || first < 0 || second < 0 {
		return
	}
	one.sessionID, other.sessionID = with, id
	a.term.sessions[first], a.term.sessions[second] = a.term.sessions[second], a.term.sessions[first]
	a.term.active = second
	a.storeTerminalLayout()
	a.saveKeptTerminals()
	a.focusPane(fmt.Sprintf("terminal-%d", id))
}

// splitKeys binds them while the tab in front is split; a lone shell keeps
// these keys for its programs.
func (a *app) splitKeys(bind keyBinder) {
	if a.settings.DisableShortcuts || !a.terminalIsSplit() {
		return
	}
	for way, name := range [...]string{"left", "right", "up", "down"} {
		way := splitDirection(way)
		a.onGlobalKey(bind, "global/terminal-focus-"+name, func() { a.focusSplit(way) })
		a.onGlobalKey(bind, "global/terminal-resize-"+name, func() { a.resizeSplit(way) })
		a.onGlobalKey(bind, "global/terminal-swap-"+name, func() {
			if other := a.term.layout.beside(a.activeTerminal().id, way); other != 0 {
				a.swapSplitWith(other)
			}
		})
	}
	a.onGlobalKey(bind, "global/terminal-zoom", func() { a.toggleTerminalZoom(a.activeTerminal().id) })
}

// terminalTabKeys opens, closes and switches terminals while the keyboard is in
// one, with the keys other terminals have for it.
func (a *app) terminalTabKeys(bind keyBinder) {
	if a.settings.DisableShortcuts || !a.terminalVisible() || a.dialogOpen(false, true) {
		return
	}
	a.onGlobalKey(bind, "global/terminal-new", a.newTerminalTab)
	a.onGlobalKey(bind, "global/terminal-rename-tab", func() { a.openTerminalGroupRename(a.activeTerminalGroup()) })
	a.onGlobalKey(bind, "global/terminal-close-tab", a.closeTerminalTabByKey)
	a.onGlobalKey(bind, "global/terminal-close", a.closeTerminalByKey)
	a.onGlobalKey(bind, "global/terminal-copy-mode", a.copyModeByKey)
	a.onGlobalKey(bind, "global/terminal-split-right", a.splitTerminalRight)
	a.onGlobalKey(bind, "global/terminal-split-below", a.splitTerminalBelow)
	// A lone tab leaves these to what runs in it.
	if len(a.terminalGroups()) > 1 {
		a.onGlobalKey(bind, "global/terminal-next", func() { a.cycleTerminalTab(1) })
		a.onGlobalKey(bind, "global/terminal-previous", func() { a.cycleTerminalTab(-1) })
	}
	a.terminalTabNumbers(bind)
}

// closeTerminalByKey closes the shell in front; the keyboard goes on to the one
// that takes its place.
func (a *app) closeTerminalByKey() {
	a.requestCloseTerminalThen(a.term.active, func() {
		if next := a.activeTerminal(); next != nil {
			a.showTerminalSession(next.id)
		}
	})
}

// closeTerminalTabByKey closes the tab in front with its splits, after a
// question when it has some.
func (a *app) closeTerminalTabByKey() {
	group := a.activeTerminalGroup()
	if a.terminalGroupSize(group) < 2 {
		a.closeTerminalByKey()
		return
	}
	a.requestCloseTerminalGroup(group)
}

func (a *app) cycleTerminalTab(delta int) {
	groups := a.terminalGroups()
	i := slices.Index(groups, a.activeTerminalGroup())
	if i < 0 || len(groups) < 2 {
		return
	}
	a.selectTerminalGroup(groups[(i+delta+len(groups))%len(groups)])
	a.showTerminalSession(a.activeTerminal().id)
}

// quietKey is a key that only moves around in the terminal. It is pressed over
// and over, and is no activity to look back at.
func quietKey(logID string) bool {
	for _, prefix := range [...]string{"terminal/focus-", "terminal/resize-", "terminal/swap-", "terminal/tab-", "terminal/zoom",
		"terminal/workspace-next", "terminal/workspace-previous", "terminal/agent-"} {
		if strings.HasPrefix(logID, prefix) {
			return true
		}
	}
	return false
}

// terminalKeyCommands are the keys of the terminals. The defaults are those of
// herdr's app, which has none to move a divider.
func terminalKeyCommands() []globalKeyCommand {
	ctrlShift, wide := ui.Ctrl|ui.Shift, ui.Ctrl|ui.Alt|ui.Shift
	return []globalKeyCommand{
		{"global/terminal-new", "terminal/new", "New terminal tab", "Ctrl+Shift+T", ctrlShift, ui.KeyT, true},
		{"global/terminal-goto", "terminal/goto", "Go to a terminal or agent", "Ctrl+Shift+K", ctrlShift, ui.KeyK, true},
		{"global/terminal-rename-tab", "terminal/rename-tab", "Rename tab", "F2", 0, ui.KeyF2, true},
		{"global/terminal-close-tab", "terminal/close-tab", "Close terminal tab", "Ctrl+Shift+W", ctrlShift, ui.KeyW, true},
		{"global/terminal-next", "terminal/tab-next", "Go to the next terminal tab", "Alt+]", ui.Alt, ui.KeyBracketRight, true},
		{"global/terminal-previous", "terminal/tab-previous", "Go to the previous terminal tab", "Alt+[", ui.Alt, ui.KeyBracketLeft, true},
		{"global/terminal-split-right", "terminal/split-right", "Split terminal right", "Ctrl+Shift+O", ctrlShift, ui.KeyO, true},
		{"global/terminal-split-below", "terminal/split-below", "Split terminal below", "Ctrl+Shift+E", ctrlShift, ui.KeyE, true},
		{"global/terminal-close", "terminal/close", "Close terminal", "Ctrl+Shift+X", ctrlShift, ui.KeyX, true},
		{"global/terminal-copy-mode", "terminal/copy-mode", "Copy mode", "Ctrl+Shift+Space", ctrlShift, ui.KeySpace, true},
		{"global/terminal-zoom", "terminal/zoom", "Maximize terminal", "Ctrl+Shift+Z", ctrlShift, ui.KeyZ, true},
		{"global/terminal-focus-left", "terminal/focus-left", "Move to the terminal split on the left", "Alt+H", ui.Alt, ui.KeyH, true},
		{"global/terminal-focus-right", "terminal/focus-right", "Move to the terminal split on the right", "Alt+L", ui.Alt, ui.KeyL, true},
		{"global/terminal-focus-up", "terminal/focus-up", "Move to the terminal split above", "Alt+K", ui.Alt, ui.KeyK, true},
		{"global/terminal-focus-down", "terminal/focus-down", "Move to the terminal split below", "Alt+J", ui.Alt, ui.KeyJ, true},
		{"global/terminal-swap-left", "terminal/swap-left", "Swap with the split on the left", "Alt+Shift+H", ui.Alt | ui.Shift, ui.KeyH, true},
		{"global/terminal-swap-right", "terminal/swap-right", "Swap with the split on the right", "Alt+Shift+L", ui.Alt | ui.Shift, ui.KeyL, true},
		{"global/terminal-swap-up", "terminal/swap-up", "Swap with the split above", "Alt+Shift+K", ui.Alt | ui.Shift, ui.KeyK, true},
		{"global/terminal-swap-down", "terminal/swap-down", "Swap with the split below", "Alt+Shift+J", ui.Alt | ui.Shift, ui.KeyJ, true},
		{"global/terminal-resize-left", "terminal/resize-left", "Move the split's divider left", "Ctrl+Alt+Shift+Left", wide, ui.KeyLeft, true},
		{"global/terminal-resize-right", "terminal/resize-right", "Move the split's divider right", "Ctrl+Alt+Shift+Right", wide, ui.KeyRight, true},
		{"global/terminal-resize-up", "terminal/resize-up", "Move the split's divider up", "Ctrl+Alt+Shift+Up", wide, ui.KeyUp, true},
		{"global/terminal-resize-down", "terminal/resize-down", "Move the split's divider down", "Ctrl+Alt+Shift+Down", wide, ui.KeyDown, true},
		{"global/terminal-changes", "terminal/changes", "Go between the terminal and Changes", "Ctrl+Shift+G", ctrlShift, ui.KeyG, true},
		{"global/terminal-review", "terminal/review", "Enlarge the folder panel for review", "Ctrl+Shift+M", ctrlShift, ui.KeyM, true},
		{"global/terminal-workspace-new", "terminal/workspace-new", "New workspace", "Ctrl+Shift+N", ctrlShift, ui.KeyN, true},
		{"global/terminal-workspace-rename", "terminal/workspace-rename", "Rename workspace", "Shift+F2", ui.Shift, ui.KeyF2, true},
		{"global/terminal-workspace-next", "terminal/workspace-next", "Next workspace", "Ctrl+Shift+PageDown", ctrlShift, ui.KeyPageDown, true},
		{"global/terminal-workspace-previous", "terminal/workspace-previous", "Previous workspace", "Ctrl+Shift+PageUp", ctrlShift, ui.KeyPageUp, true},
		{"global/terminal-agent-next", "terminal/agent-next", "Next agent", "Alt+Down", ui.Alt, ui.KeyDown, true},
		{"global/terminal-agent-previous", "terminal/agent-previous", "Previous agent", "Alt+Up", ui.Alt, ui.KeyUp, true},
	}
}

// isTerminalKey says the action is one of terminalKeyCommands.
func isTerminalKey(id string) bool { return strings.HasPrefix(id, "global/terminal-") }

// inTerminal says the action works while the keyboard is in a terminal.
func (r keyCommandRef) inTerminal(b boundKey) bool {
	return isTerminalKey(r.id) || r.id == "global/section-next" || r.id == "global/section-previous" ||
		r.scope == "Everywhere" && terminalSpares(b)
}

// terminalKeyProblem is why the terminals cannot have a key, "" when they can:
// it would no longer be typed, or the terminal itself answers to it.
func terminalKeyProblem(b boundKey) string {
	typed := b.mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && (b.key < ui.KeyF1 || b.key > ui.KeyF12)
	if typed || b.mods == ui.Ctrl && b.key >= ui.KeyA && b.key <= ui.KeyZ {
		return tr("The shell needs this key. Use Alt, Ctrl+Shift or a function key")
	}
	if ui.Cmd == ui.Ctrl && b.mods == ui.Ctrl|ui.Shift {
		switch b.key {
		case ui.KeyC:
			return trf("%s is reserved for %s", boundKeyLabel(b), tr("Copy"))
		case ui.KeyV:
			return trf("%s is reserved for %s", boundKeyLabel(b), tr("Paste"))
		}
	}
	return ""
}

// restoreTerminalKeys returns the terminals' keys to their defaults, and leaves
// the other ones as they are.
func (a *app) restoreTerminalKeys() {
	draft := cloneKeyOverrides(a.settings.KeyBindings)
	for _, command := range terminalKeyCommands() {
		delete(draft, command.id)
	}
	if len(draft) == 0 {
		draft = nil
	}
	if res := resolveKeyOverrides(draft); res.issue != nil {
		a.notify("error", "Shortcut not changed", res.issue.Error())
		return
	}
	a.settings.KeyBindings = draft
	a.settings.DisabledKeys = slices.DeleteFunc(slices.Clone(a.settings.DisabledKeys), isTerminalKey)
	a.stopKeyRecording()
	a.settingsChanged()
}

// terminalKeysChanged says one of them is not as it came.
func (a *app) terminalKeysChanged() bool {
	for id := range a.settings.KeyBindings {
		if isTerminalKey(id) {
			return true
		}
	}
	return slices.ContainsFunc(a.settings.DisabledKeys, isTerminalKey)
}

// terminalKeySettings is the way from Settings to the dialog that has them.
func (a *app) terminalKeySettings() {
	settingsGroup(keyboardIcon, "Terminal shortcuts", "Keys that work while the keyboard is in a terminal; the defaults are herdr's", func() {
		navButton(tr("Customize")).Label(tr("Customize terminal shortcuts")).
			OnClick(handler(func() { a.settingsUI.terminalKeysOpen = true }))
	})
	a.terminalPrefixSetting()
}

// terminalKeysModal lists them over Settings, which stays beneath it.
func (a *app) terminalKeysModal() {
	a.keysModal(keysDialog{
		title: "Terminal shortcuts", hint: "Click a key, then press the new one.", closing: "Close terminal shortcuts",
		id: "settings/terminal-keys-close", open: &a.settingsUI.terminalKeysOpen, list: a.terminalKeyList,
		restoring: "Restore default terminal shortcuts", changed: a.terminalKeysChanged, restore: a.restoreTerminalKeys,
	})
}

// keysDialog is a dialog over Settings with keys to change.
type keysDialog struct {
	title, hint, closing, id string
	open                     *bool
	list                     func()
	restoring                string
	changed                  func() bool
	restore                  func()
}

func (a *app) keysModal(d keysDialog) {
	modalOverlay(func() bool { return a.settingsUI.open && *d.open }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := func() {
			a.stopKeyRecording()
			*d.open = false
		}
		a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut(d.id, "Escape", tr(d.closing)), func() {
			if a.keyEdit.recording != "" {
				a.stopKeyRecording()
				return
			}
			dismiss()
		})
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(d.title))
			panel.Style(s.Width(700), s.Height(s.Percent(90)), s.MaxWidth(s.Percent(94)), s.MaxHeight(settingsMaxHeight),
				s.Padding(22), s.Gap(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.3)}),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 10)) }))
			panel.OnPressOutside(handler(dismiss))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr(d.title)).Style(s.FontSize(21), s.FontWeight(s.Bold), s.Grow(1))
					iconButton(d.closing, "Escape", closeIcon, nil, dismiss)
				})
				ui.Text(tr(d.hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(d.list)
				ui.Divider()
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					restoreKeysButton(d)
					navPrimaryButton(tr("Done")).OnClick(handler(dismiss))
				})
			})
		})
	})
}

func (a *app) terminalKeyList() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
		for _, command := range terminalKeyCommands() {
			if ref, ok := keyCommandRefByID(command.id); ok {
				a.keyEditLine(ref)
			}
		}
		for _, fixed := range terminalNumberKeys() {
			prefixFixedRow(fixed.keys, fixed.label)
		}
	})
}

// keyEditLine is keyBindingEditRow as it follows the settings.
func (a *app) keyEditLine(ref keyCommandRef) {
	type rowState struct {
		keys, err                       string
		recording, customized, disabled bool
	}
	ui.DynamicOn(live(func() rowState {
		state := rowState{keys: fmt.Sprint(a.keysOf(ref.id)), recording: a.keyEdit.recording == ref.id, disabled: a.shortcutDisabled(ref.id)}
		_, state.customized = a.settings.KeyBindings[ref.id]
		if a.keyEdit.errID == ref.id {
			state.err = a.keyEdit.err
		}
		return state
	}), func(state rowState) {
		a.keyBindingEditRow(ref, keyBinding{label: ref.label, id: ref.id}, state.recording, state.customized, state.err, false)
	})
}

func restoreKeysButton(d keysDialog) {
	navButton("").Style(s.Gap(6)).Label(tr(d.restoring)).
		Disabled(live(func() bool { return !d.changed() })).OnClick(handler(d.restore)).
		Children(func() {
			ui.Icon(revertIcon).Style(s.FontSize(14))
			ui.Text(tr("Restore defaults"))
		})
}

// workspaceKeys are the terminals' keys that lead out of the repository: to
// another workspace of the Terminals page, and to the agents.
func (s *shell) workspaceKeys(bind keyBinder, page, a *app) {
	list := &s.terminals
	if page.terminals != nil {
		page.onGlobalKey(bind, "global/terminal-workspace-new", s.newTerminalSpace)
		keys, key := list.entryKeys(), list.shownKey()
		if entry := list.entry(key); entry.free {
			page.onGlobalKey(bind, "global/terminal-workspace-rename", func() { list.renameSpace(key) })
		}
		page.workspaceNumbers(bind, list, keys)
		if len(keys) > 1 && slices.Contains(keys, key) {
			page.onGlobalKey(bind, "global/terminal-workspace-next", func() { list.showNextEntry(1) })
			page.onGlobalKey(bind, "global/terminal-workspace-previous", func() { list.showNextEntry(-1) })
		}
	}
	if list.nextAgent(a, 1) != "" {
		page.onGlobalKey(bind, "global/terminal-agent-next", func() { s.goToTerminal(list.nextAgent(a, 1)) })
		page.onGlobalKey(bind, "global/terminal-agent-previous", func() { s.goToTerminal(list.nextAgent(a, -1)) })
	}
}

// showNextEntry shows the workspace after the one shown, or before it.
func (st *terminalsState) showNextEntry(delta int) {
	keys := st.entryKeys()
	if i := slices.Index(keys, st.shownKey()); i >= 0 {
		st.showEntry(keys[(i+delta+len(keys))%len(keys)])
	}
}

// nextAgent is the agent after the terminal in front of a, or before it, ""
// without another one.
func (st *terminalsState) nextAgent(a *app, delta int) string {
	running := st.agentEntries()
	at := -1
	if a != nil && a.activeTerminal() != nil {
		at = slices.IndexFunc(running, func(entry agentEntry) bool {
			return entry.tab != nil && entry.tab.app == a && entry.session == a.activeTerminal().id
		})
	}
	switch {
	case len(running) == 0, at >= 0 && len(running) == 1:
		return ""
	case at < 0 && delta < 0:
		at = 0
	}
	return running[(at+delta+len(running))%len(running)].key
}

// terminalSplitState is why the splits cannot be changed, "" when they can.
func terminalSplitState(a *app) string {
	if !a.terminalIsSplit() {
		return "Split the terminal first"
	}
	return ""
}
