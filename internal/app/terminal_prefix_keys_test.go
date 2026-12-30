package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The default keys must stand by the rules that a changed one is held to.
func TestDefaultPrefixKeysAreAllowed(t *testing.T) {
	seen := map[boundKey]string{}
	for _, command := range prefixCommands() {
		for _, b := range command.keys {
			if owner := prefixKeyOwner(b); owner != "" || seen[b] != "" {
				t.Errorf("%s of %q is also for %q%q", boundKeyLabel(b), command.label, owner, seen[b])
			}
			seen[b] = command.label
		}
		if ref, ok := keyCommandRefByID(command.ref().id); !ok || ref.label != command.label || command.id == "" {
			t.Errorf("%q is not found by its ID", command.label)
		}
	}
	if len(resolveKeyOverrides(map[string][]string{"prefix/tab-new": {"t"}}).byID) != len(defaultKeyResolution().byID) {
		t.Error("a key after the prefix is among the others")
	}
}

// Its dialog changes, switches off and restores the keys after the prefix.
func TestCustomizingPrefixKeys(t *testing.T) {
	pipeTerminals(t)
	h := menuTestApp(t)
	a := h.app
	a.openTerminal()
	h.settle(t)
	prefixed := func(mods ui.Modifiers, key ui.Key) {
		t.Helper()
		a.terminalModeKey(a.activeTerminal().id, ui.Ctrl, ui.KeyB)
		a.terminalModeKey(a.activeTerminal().id, mods, key)
		h.settle(t)
	}
	tabs := func() int { return len(a.terminalGroups()) }
	a.settings.KeyBindings = map[string][]string{"git/Everywhere/Pull from the upstream branch": {"alt+p"}}
	a.openSettingsSection(settingsPageTerminal)
	h.refresh()
	if _, ok := h.tester.Find("Customize keys after the prefix"); ok {
		t.Error("keys to customize without a prefix")
	}
	a.settings.TerminalPrefix = "ctrl+b"
	h.refresh()
	h.finishFrames()
	target, _ := h.tester.Find("Customize keys after the prefix")
	h.tester.Scroll(ui.Point{X: 740, Y: 400}, 0, target.Y-400)
	h.refresh()
	h.finishFrames()
	h.identityShot(t, "prefix-setting")
	h.click(t, "Customize keys after the prefix")
	h.refresh()
	h.finishFrames()
	if !a.settingsUI.prefixKeysOpen {
		t.Fatal("the dialog does not open")
	}
	record := func(mods ui.Modifiers, key ui.Key) string {
		t.Helper()
		if a.keyEdit.recording == "" {
			h.click(t, "Record shortcut for New terminal tab")
			h.refresh()
		}
		h.tester.Key(mods, key)
		h.refresh()
		return boundKeyLabel(a.keysOf("prefix/tab-new")[0])
	}
	if got := record(0, ui.KeyT); got != "t" || !a.prefixKeysChanged() {
		t.Fatalf("the key is %q", got)
	}
	for _, refused := range []boundKey{plain(ui.KeyN), plain(ui.KeyH), shifted(ui.KeyL), plain(ui.Key3), shifted(ui.KeySlash), {ui.Ctrl, ui.KeyA}} {
		if got := record(refused.mods, refused.key); got != "t" || a.keyEdit.err == "" {
			t.Errorf("%s: the key is %q, error %q", boundKeyLabel(refused), got, a.keyEdit.err)
		}
	}
	h.identityShot(t, "prefix-keys")
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.keyEdit.recording != "" || !a.settingsUI.prefixKeysOpen {
		t.Fatal("Escape does not only end the recording")
	}
	if prefixed(0, ui.KeyC); tabs() != 1 {
		t.Error("the old key still works")
	}
	if prefixed(0, ui.KeyT); tabs() != 2 {
		t.Error("the new key does not work")
	}
	a.setShortcutsDisabled([]string{"prefix/tab-new"}, true)
	if prefixed(0, ui.KeyT); tabs() != 2 {
		t.Error("one switched off still works")
	}
	// The second key of another gives way to the user's own.
	ref, _ := prefixKeyRef("prefix/zoom")
	comma := plain(ui.KeyComma)
	a.setCommandKey(ref, 0, &comma)
	if command, _ := a.prefixCommandFor(comma); command.id != "zoom" {
		t.Errorf("the comma does %q", command.id)
	}
	h.refresh()
	h.click(t, "Restore default keys after the prefix")
	h.refresh()
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.settingsUI.prefixKeysOpen || !a.settingsUI.open {
		t.Error("Escape does not close the dialog alone")
	}
	// Last, as a new tab takes the keyboard from the dialog.
	if prefixed(0, ui.KeyC); tabs() != 3 || a.prefixKeysChanged() || len(a.settings.KeyBindings) != 1 {
		t.Errorf("restored: %d tabs, %v", tabs(), a.settings.KeyBindings)
	}
}
