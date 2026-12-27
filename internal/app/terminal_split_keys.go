package app

import (
	"fmt"
	"slices"
	"strings"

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
	divider := a.term.layout.divider(a.activeTerminal().id, way == splitUp || way == splitDown)
	if divider == nil {
		return
	}
	step := float32(splitResizeStep)
	if way == splitLeft || way == splitUp {
		step = -step
	}
	divider.percent = min(max(divider.percent+step, 10), 90)
	a.saveKeptTerminals()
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
	}
	a.onGlobalKey(bind, "global/terminal-swap-previous", func() { a.swapSplit(-1) })
	a.onGlobalKey(bind, "global/terminal-swap-next", func() { a.swapSplit(1) })
}

// terminalTabKeys opens, closes and switches terminals while the keyboard is in
// one, with the keys other terminals have for it.
func (a *app) terminalTabKeys(bind keyBinder) {
	if a.settings.DisableShortcuts || !a.terminalVisible() || a.dialogOpen(false, true) {
		return
	}
	a.onGlobalKey(bind, "global/terminal-new", a.newTerminalTab)
	a.onGlobalKey(bind, "global/terminal-close", a.closeTerminalByKey)
	a.onGlobalKey(bind, "global/terminal-split-right", a.splitTerminalRight)
	a.onGlobalKey(bind, "global/terminal-split-below", a.splitTerminalBelow)
	// A lone tab leaves these to what runs in it.
	if len(a.terminalGroups()) > 1 {
		a.onGlobalKey(bind, "global/terminal-next", func() { a.cycleTerminalTab(1) })
		a.onGlobalKey(bind, "global/terminal-previous", func() { a.cycleTerminalTab(-1) })
	}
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
	for _, prefix := range [...]string{"terminal/focus-", "terminal/resize-", "terminal/swap-", "terminal/tab-"} {
		if strings.HasPrefix(logID, prefix) {
			return true
		}
	}
	return false
}

func terminalKeyCommands() []globalKeyCommand {
	arrows, wide := ui.Ctrl|ui.Alt, ui.Ctrl|ui.Alt|ui.Shift
	return []globalKeyCommand{
		{"global/terminal-goto", "terminal/goto", "Go to a terminal or agent", "Ctrl+Shift+J", ui.Ctrl | ui.Shift, ui.KeyJ, true},
		{"global/terminal-new", "terminal/new", "New terminal tab", "Ctrl+Shift+T", ui.Ctrl | ui.Shift, ui.KeyT, true},
		{"global/terminal-close", "terminal/close", "Close terminal", "Ctrl+Shift+W", ui.Ctrl | ui.Shift, ui.KeyW, true},
		{"global/terminal-next", "terminal/tab-next", "Go to the next terminal tab", "Ctrl+PageDown", ui.Ctrl, ui.KeyPageDown, true},
		{"global/terminal-previous", "terminal/tab-previous", "Go to the previous terminal tab", "Ctrl+PageUp", ui.Ctrl, ui.KeyPageUp, true},
		{"global/terminal-split-right", "terminal/split-right", "Split terminal right", "Alt+Shift+=", ui.Alt | ui.Shift, ui.KeyEqual, true},
		{"global/terminal-split-below", "terminal/split-below", "Split terminal below", "Alt+Shift+-", ui.Alt | ui.Shift, ui.KeyMinus, true},
		{"global/terminal-focus-left", "terminal/focus-left", "Move to the terminal split on the left", "Ctrl+Alt+Left", arrows, ui.KeyLeft, true},
		{"global/terminal-focus-right", "terminal/focus-right", "Move to the terminal split on the right", "Ctrl+Alt+Right", arrows, ui.KeyRight, true},
		{"global/terminal-focus-up", "terminal/focus-up", "Move to the terminal split above", "Ctrl+Alt+Up", arrows, ui.KeyUp, true},
		{"global/terminal-focus-down", "terminal/focus-down", "Move to the terminal split below", "Ctrl+Alt+Down", arrows, ui.KeyDown, true},
		{"global/terminal-resize-left", "terminal/resize-left", "Move the split's divider left", "Ctrl+Alt+Shift+Left", wide, ui.KeyLeft, true},
		{"global/terminal-resize-right", "terminal/resize-right", "Move the split's divider right", "Ctrl+Alt+Shift+Right", wide, ui.KeyRight, true},
		{"global/terminal-resize-up", "terminal/resize-up", "Move the split's divider up", "Ctrl+Alt+Shift+Up", wide, ui.KeyUp, true},
		{"global/terminal-resize-down", "terminal/resize-down", "Move the split's divider down", "Ctrl+Alt+Shift+Down", wide, ui.KeyDown, true},
		{"global/terminal-swap-previous", "terminal/swap-previous", "Swap the terminal with the split before it", "Ctrl+Alt+PageUp", arrows, ui.KeyPageUp, true},
		{"global/terminal-swap-next", "terminal/swap-next", "Swap the terminal with the split after it", "Ctrl+Alt+PageDown", arrows, ui.KeyPageDown, true},
	}
}

// terminalSplitState is why the splits cannot be changed, "" when they can.
func terminalSplitState(a *app) string {
	if !a.terminalIsSplit() {
		return "Split the terminal first"
	}
	return ""
}
