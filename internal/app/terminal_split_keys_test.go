package app

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// splitLayout is 1 on the left, and on the right 2 above 3 beside 4.
func splitLayout() *terminalLayoutNode {
	leaf := func(id uint64) *terminalLayoutNode { return &terminalLayoutNode{sessionID: id} }
	return &terminalLayoutNode{percent: 50, first: leaf(1), second: &terminalLayoutNode{below: true, percent: 40,
		first: leaf(2), second: &terminalLayoutNode{percent: 50, first: leaf(3), second: leaf(4)}}}
}

func TestSplitNeighbours(t *testing.T) {
	layout := splitLayout()
	for _, test := range []struct {
		from uint64
		way  splitDirection
		want uint64
	}{
		{1, splitRight, 3}, {1, splitLeft, 0}, {1, splitUp, 0}, {2, splitLeft, 1}, {2, splitDown, 3}, {3, splitRight, 4},
		{3, splitUp, 2}, {4, splitUp, 2}, {4, splitLeft, 3}, {4, splitRight, 0}, {9, splitLeft, 0},
	} {
		if got := layout.beside(test.from, test.way); got != test.want {
			t.Errorf("from %d way %d: %d, want %d", test.from, test.way, got, test.want)
		}
	}
	if got := layout.divider(4, false); got != layout.second.second {
		t.Errorf("4's divider sideways is %+v", got)
	}
	if got := layout.divider(2, false); got != layout {
		t.Errorf("2's divider sideways is %+v", got)
	}
	if got := layout.divider(1, true); got != nil {
		t.Errorf("1 has a divider %+v", got)
	}
}

func TestSplitKeysMoveResizeAndSwap(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.term.sessions = []terminalSessionState{{id: 1, groupID: 1}, {id: 2, groupID: 1}, {id: 3, groupID: 1}, {id: 4, groupID: 1}}
	a.term.layout, a.term.panelOpen = splitLayout(), true
	active := func(want uint64) {
		t.Helper()
		if got := a.activeTerminal().id; got != want {
			t.Fatalf("active is %d, want %d", got, want)
		}
	}
	a.focusSplit(splitRight)
	active(3)
	a.resizeSplit(splitLeft)
	if got := a.term.layout.second.second.percent; got != 45 {
		t.Fatalf("resized to %v", got)
	}
	a.swapSplit(1)
	active(3)
	right := a.term.layout.second.second
	if right.first.sessionID != 4 || right.second.sessionID != 3 {
		t.Fatalf("swapped to %+v %+v", right.first, right.second)
	}
	a.swapSplit(1) // around to the first
	active(3)
	if a.term.layout.first.sessionID != 3 || right.second.sessionID != 1 {
		t.Fatal("the last one does not swap with the first")
	}
	for range 30 {
		a.resizeSplit(splitRight)
	}
	if a.term.layout.percent != 90 {
		t.Fatalf("resized to %v", a.term.layout.percent)
	}
}

// The keys of a shell go to it and not to the window's tabs, and the terminal's
// own open, change and close its tabs.
func TestKeysInATerminal(t *testing.T) {
	peers := make(chan monitoredTerminalPeer, 4)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	a := h.app
	started := func() bool { return a.activeTerminal() != nil && a.activeTerminal().pane != nil }
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell to start", started)
	h.waitFor(t, "the shell to take the keyboard", func() bool { h.refresh(); return a.terminalFocused() })

	s := &shell{tabs: []*tab{{app: a}}}
	named := func() (ids []string) {
		s.chromeKeys(func(_ ui.Modifiers, _ ui.Key, def shortcutDefinition, _ func()) { ids = append(ids, def.id) })
		return ids
	}
	for _, id := range []string{"tabs/close-active", "tabs/new-home", "commands/find-file", "activity/open"} {
		if got := slices.Contains(named(), id); got != (ui.Cmd != ui.Ctrl) {
			t.Errorf("%s in a terminal: %v", id, got)
		}
	}
	for _, id := range []string{"commands/palette", "tabs/cycle-next"} {
		if !slices.Contains(named(), id) {
			t.Errorf("%s does not work in a terminal", id)
		}
	}

	first := a.activeTerminal().id
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyT)
	h.waitFor(t, "another tab", func() bool { return len(a.terminalGroups()) == 2 && started() })
	h.waitFor(t, "its keyboard", func() bool { h.refresh(); return a.terminalFocused() })
	second := a.activeTerminal().id
	for _, want := range []uint64{first, second} {
		h.tester.Key(ui.Alt, ui.KeyBracketRight)
		h.refresh()
		if got := a.activeTerminal().id; got != want {
			t.Fatalf("Alt+] went to %d, want %d", got, want)
		}
	}
	tabMods, _ := terminalNumberMods()
	for i, want := range []uint64{first, second} {
		h.tester.Key(tabMods, ui.Key1+ui.Key(i))
		h.refresh()
		if got := a.activeTerminal().id; got != want {
			t.Fatalf("the number %d went to %d, want %d", i+1, got, want)
		}
	}
	// A key that the user gave to something else stays with that.
	a.settings.KeyBindings = map[string][]string{"global/terminal-zoom": {keyChordText(boundKey{tabMods, ui.Key1})}}
	numbers := 0
	a.terminalTabNumbers(func(ui.Modifiers, ui.Key, shortcutDefinition, func()) { numbers++ })
	if owned := len(a.keysOf("global/terminal-zoom")); owned != 1 || numbers != 1 {
		t.Fatalf("%d numbers with %d taken", numbers, owned)
	}
	a.settings.KeyBindings = nil
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyO)
	h.waitFor(t, "a split", func() bool { h.refresh(); return a.terminalIsSplit() && started() && a.terminalFocused() })
	right := a.activeTerminal().id
	veils := func() (n int) {
		h.refresh()
		for i := range a.term.sessions {
			if a.terminalVeiled(a.term.sessions[i].id) {
				n++
			}
		}
		return n
	}
	if veils() != 0 {
		t.Fatal("a split is faded though it was not asked for")
	}
	a.settings.TerminalFadeSplits = true
	if veils() != 1 || a.terminalVeiled(right) {
		t.Fatal("not the split without the keyboard is faded")
	}
	cardShot(t, h.tester, "terminal-faded")
	a.settings.TerminalFadeSplits = false
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyE)
	h.waitFor(t, "a split below", func() bool { h.refresh(); return a.terminalSessionCount() == 4 && started() && a.terminalFocused() })
	below := a.activeTerminal().id
	for _, step := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want uint64
	}{{ui.Alt, ui.KeyK, right}, {ui.Alt, ui.KeyH, second}, {ui.Alt, ui.KeyL, right}, {ui.Alt, ui.KeyJ, below}, {ui.Alt | ui.Shift, ui.KeyK, below}} {
		h.tester.Key(step.mods, step.key)
		for range 3 {
			h.refresh()
		}
		if got := a.activeTerminal().id; got != step.want || !a.terminalFocused() {
			t.Fatalf("%s went to %d, want %d", boundKeyLabel(boundKey{step.mods, step.key}), got, step.want)
		}
	}
	if a.term.layout.beside(below, splitDown) != right {
		t.Fatal("Alt+Shift+K did not swap with the split above")
	}
	for _, want := range []uint64{below, 0} {
		h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyZ)
		for range 3 {
			h.refresh()
		}
		if got := a.zoomedTerminal(); got != want || !a.terminalFocused() {
			t.Fatalf("Ctrl+Shift+Z gave the tab to %d, want %d", got, want)
		}
	}
	for left := 3; left > 1; left-- {
		h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyX)
		h.waitFor(t, "the split to close", func() bool { h.refresh(); return a.terminalSessionCount() == left })
		for range 5 {
			h.refresh()
		}
		want := fmt.Sprintf("terminal-%d", a.activeTerminal().id)
		if got := a.focusedKeyboardPane(); got != want {
			t.Fatalf("with %d left the keyboard is in %q, want %q", left, got, want)
		}
	}
	if a.activeTerminal().id != second {
		t.Fatalf("%d is in front, want %d", a.activeTerminal().id, second)
	}
	h.tester.Key(0, ui.KeyF2)
	h.refresh()
	if a.term.renameGroup != a.activeTerminalGroup() {
		t.Fatal("F2 does not rename the tab")
	}
	a.closeTerminalRename()
	h.refresh()
	// The palette gives the keyboard back to the shell it was opened over, and
	// a shell chosen in it takes it instead.
	a.keyboardFocus = fmt.Sprintf("terminal-%d", second)
	a.showTerminalSession(first)
	for range 5 {
		h.refresh()
	}
	if got, want := a.focusedKeyboardPane(), fmt.Sprintf("terminal-%d", first); got != want || a.activeTerminal().id != first {
		t.Fatalf("after a jump the keyboard is in %q, want %q", got, want)
	}
}

// The terminals' keys can be changed in their settings, and not to one the shell
// needs or that another of them has.
func TestTerminalKeysInSettings(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.openSettingsSection(settingsPageTerminal)
	seekSetting("Terminal shortcuts")
	h.refresh()
	h.refresh()
	if _, listed := h.tester.Find("Record shortcut for Split terminal right"); listed {
		t.Fatal("the page itself lists the keys")
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "terminal-keys-entry", h.tester)
	}
	if err := h.tester.Click("Customize terminal shortcuts"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	finishFrames(h.tester)
	const id = "global/terminal-split-right"
	record := func(mods ui.Modifiers, key ui.Key) string {
		t.Helper()
		target, ok := h.tester.Find("Record shortcut for Split terminal right")
		if !ok {
			t.Fatal("no key to change")
		}
		if target.Y > 500 || target.Y < 100 {
			h.tester.Scroll(ui.Point{X: 640, Y: 400}, 0, target.Y-300)
			h.refresh()
		}
		if a.keyEdit.recording == "" {
			if err := h.tester.Click("Record shortcut for Split terminal right"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
		}
		h.tester.Key(mods, key)
		h.refresh()
		return a.keyText(id, "")
	}
	if got := record(ui.Alt, ui.KeyBackslash); got != "Alt+Backslash" {
		t.Fatalf("the key is %q", got)
	}
	if a.shortcutDisabled(id) || !a.terminalKeysChanged() {
		t.Fatal("the change is not kept")
	}
	for _, refused := range []boundKey{{ui.Ctrl, ui.KeyC}, {0, ui.KeyX}, {ui.Alt, ui.KeyH}} {
		if got := record(refused.mods, refused.key); got != "Alt+Backslash" || a.keyEdit.err == "" {
			t.Fatalf("%s: the key is %q, error %q", boundKeyLabel(refused), got, a.keyEdit.err)
		}
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "terminal-keys-settings", h.tester)
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.keyEdit.recording != "" || !a.settingsUI.open {
		t.Fatalf("Escape: recording %q, settings open %v", a.keyEdit.recording, a.settingsUI.open)
	}
	if !a.settingsUI.terminalKeysOpen {
		t.Fatal("Escape ends the recording and closes the dialog as well")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.settingsUI.terminalKeysOpen || !a.settingsUI.open {
		t.Fatalf("Escape again: dialog open %v, Settings open %v", a.settingsUI.terminalKeysOpen, a.settingsUI.open)
	}
	a.settings.KeyBindings["git/Everywhere/Pull from the upstream branch"] = []string{"alt+p"}
	a.restoreTerminalKeys()
	if a.keyText(id, "") != "Ctrl+Shift+O" || len(a.settings.KeyBindings) != 1 {
		t.Fatalf("restored to %q, with %v", a.keyText(id, ""), a.settings.KeyBindings)
	}
}

// A Git key may be one the terminals have: only one of them works at a time.
func TestTerminalKeysMeetOnlyWhatWorksInATerminal(t *testing.T) {
	for id, refused := range map[string]bool{
		"git/Everywhere/Pull from the upstream branch": false, "global/section-next": true, "global/terminal-close": true,
	} {
		if res := resolveKeyOverrides(map[string][]string{id: {"ctrl+shift+e"}}); (res.issue != nil) != refused {
			t.Errorf("%s: %v", id, res.issue)
		}
	}
	seen := map[boundKey]string{}
	for _, command := range terminalKeyCommands() {
		b := boundKey{command.mods, command.key}
		if seen[b] != "" {
			t.Errorf("%s and %s share %s", command.id, seen[b], command.keys)
		}
		seen[b] = command.id
		if why := terminalKeyProblem(b); why != "" {
			t.Errorf("%s: %s", command.id, why)
		}
	}
}

// While a shell starts, the terminal's keys work on it and the window's do not
// take what a shell would get.
func TestKeysWhileAShellStarts(t *testing.T) {
	peers := make(chan monitoredTerminalPeer, 4)
	gate := make(chan struct{}, 3)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		<-gate
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	a := h.app
	gate <- struct{}{}
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell", func() bool {
		h.refresh()
		return a.activeTerminal() != nil && a.activeTerminal().pane != nil && a.terminalFocused()
	})
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyE)
	for range 3 {
		h.refresh()
	}
	if a.terminalSessionCount() != 2 || !a.activeTerminal().loading || !a.terminalFocused() {
		t.Fatalf("%d shells, loading %v, keyboard %v", a.terminalSessionCount(), a.activeTerminal().loading, a.terminalFocused())
	}
	s := &shell{tabs: []*tab{{app: a}}}
	s.chromeKeys(func(_ ui.Modifiers, _ ui.Key, def shortcutDefinition, _ func()) {
		if def.id == "tabs/close-active" && ui.Cmd == ui.Ctrl {
			t.Error("Ctrl+W would close the repository")
		}
	})
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyX)
	h.waitFor(t, "the split to close", func() bool { h.refresh(); return a.terminalSessionCount() == 1 && a.terminalFocused() })
	gate <- struct{}{}
}
