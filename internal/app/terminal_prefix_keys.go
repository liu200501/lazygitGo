package app

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The keys after the prefix are kept with the other shortcuts, under IDs of
// their own: they meet no key but each other's.
const prefixKeyScope = "prefix/"

func isPrefixKey(id string) bool { return strings.HasPrefix(id, prefixKeyScope) }

func (c prefixCommand) ref() keyCommandRef {
	return keyCommandRef{id: prefixKeyScope + c.id, scope: keyTerminalScope, label: c.label, keys: c.name, def: c.keys[0]}
}

func prefixKeyRef(id string) (keyCommandRef, bool) {
	for _, command := range prefixCommands() {
		if ref := command.ref(); ref.id == id {
			return ref, true
		}
	}
	return keyCommandRef{}, false
}

// prefixFixed are the keys after the prefix that stay as they are.
var prefixFixed = []struct{ keys, label string }{
	{"h j k l", "Move to the split beside"},
	{"H J K L", "Swap with the split beside"},
	{"1 … 9", "Go to a tab by its number"},
	{"?", "Show the keys after the prefix"},
}

// prefixKeyOwner is what a fixed key does, "" for one that is free.
func prefixKeyOwner(b boundKey) string {
	for _, way := range splitWays {
		if b.key == way.key || b.key == way.arrow {
			switch b.mods {
			case 0:
				return prefixFixed[0].label
			case ui.Shift:
				return prefixFixed[1].label
			}
		}
	}
	if b.mods == 0 && b.key >= ui.Key1 && b.key <= ui.Key9 {
		return prefixFixed[2].label
	}
	if b == shifted(ui.KeySlash) {
		return prefixFixed[3].label
	}
	// All of them, so that another prefix can be chosen later.
	if slices.ContainsFunc(terminalPrefixes, func(choice terminalPrefixChoice) bool { return choice.key == b }) {
		return "Prefix key"
	}
	return ""
}

// resolvePrefixKeys is resolveKeyOverrides for the keys after the prefix.
func resolvePrefixKeys(overrides map[string][]string) (map[string][]boundKey, error) {
	commands := prefixCommands()
	byID, owners := map[string][]boundKey{}, map[boundKey]string{}
	// The user's own come first, so that a clash is told of the one changed.
	for _, custom := range []bool{false, true} {
		for _, command := range commands {
			ref := command.ref()
			raw, changed := overrides[ref.id]
			if changed != custom {
				continue
			}
			keys := []boundKey{ref.def}
			if changed {
				keys = nil
			}
			if len(raw) > 1 {
				return nil, keyProblem(ref.label, "choose only one key")
			}
			for _, text := range raw {
				b, err := parseBoundKey(text)
				if err != nil {
					return nil, keyProblemText(ref.label, err.Error())
				}
				if owner := prefixKeyOwner(b); owner != "" {
					return nil, keyProblem(ref.label, "%s is reserved for %s", boundKeyLabel(b), tr(owner))
				}
				keys = append(keys, b)
			}
			for _, b := range keys {
				if other := owners[b]; other != "" {
					return nil, keyProblem(ref.label, "%s is already used by %s", boundKeyLabel(b), tr(other))
				}
				owners[b] = ref.label
			}
			byID[ref.id] = keys
		}
	}
	return byID, nil
}

// prefixKeys are the keys of the commands now, without those switched off. With
// a problem in the settings file the defaults apply.
func (a *app) prefixKeys() map[string][]boundKey {
	byID, err := resolvePrefixKeys(a.settings.KeyBindings)
	if err != nil {
		byID, _ = resolvePrefixKeys(nil)
	}
	for id := range byID {
		if a.shortcutDisabled(id) {
			byID[id] = nil
		}
	}
	return byID
}

// prefixCommandFor finds what a key does after the prefix. The second key that
// some have by default gives way to any the user chose.
func (a *app) prefixCommandFor(pressed boundKey) (prefixCommand, bool) {
	byID, commands := a.prefixKeys(), prefixCommands()
	for _, command := range commands {
		if slices.Contains(byID[command.ref().id], pressed) {
			return command, true
		}
	}
	for _, command := range commands {
		if ref := command.ref(); slices.Contains(command.keys[1:], pressed) && slices.Contains(byID[ref.id], ref.def) {
			return command, true
		}
	}
	return prefixCommand{}, false
}

// keyOverridesProblem is why a set of keys cannot stand after a change of one.
func keyOverridesProblem(changed string, overrides map[string][]string) error {
	if isPrefixKey(changed) {
		_, err := resolvePrefixKeys(overrides)
		return err
	}
	return resolveKeyOverrides(overrides).issue
}

func (a *app) prefixKeysChanged() bool {
	for id := range a.settings.KeyBindings {
		if isPrefixKey(id) {
			return true
		}
	}
	return slices.ContainsFunc(a.settings.DisabledKeys, isPrefixKey)
}

// restorePrefixKeys returns the keys after the prefix to their defaults, and
// leaves the other shortcuts as they are.
func (a *app) restorePrefixKeys() {
	draft := cloneKeyOverrides(a.settings.KeyBindings)
	for id := range draft {
		if isPrefixKey(id) {
			delete(draft, id)
		}
	}
	if len(draft) == 0 {
		draft = nil
	}
	a.settings.KeyBindings = draft
	a.settings.DisabledKeys = slices.DeleteFunc(slices.Clone(a.settings.DisabledKeys), isPrefixKey)
	a.stopKeyRecording()
	a.settingsChanged()
}

func (a *app) prefixKeysModal() {
	a.keysModal(keysDialog{
		title: "Keys after the prefix", hint: "Click a key, then press the new one, without the prefix before it.", closing: "Close keys after the prefix",
		id: "settings/prefix-keys-close", open: &a.settingsUI.prefixKeysOpen, list: a.prefixKeyList,
		restoring: "Restore default keys after the prefix", changed: a.prefixKeysChanged, restore: a.restorePrefixKeys,
	})
}

func (a *app) prefixKeyList() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.NoShrink(true)).Children(func() {
		for _, command := range prefixCommands() {
			a.keyEditLine(command.ref())
		}
		for _, fixed := range prefixFixed {
			prefixFixedRow(fixed.keys, fixed.label)
		}
	})
}

// prefixFixedRow is as keyBindingEditRow, for a key that cannot be changed.
func prefixFixedRow(keys, label string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(2, 6)).Children(func() {
		why := tr("This key cannot be changed")
		ui.Row().Style(s.Cursor(s.CursorNotAllowed)).Tooltip(why).Children(func() {
			ui.Switch(ui.NewSignal(true), "").Disabled(true).Label(trf("Enable %s", tr(label)))
		})
		ui.Row().Tooltip(why).Style(s.Width(keySlotWidth), s.MinWidth(keySlotWidth), s.Height(30), s.Gap(6), s.Padding(3, 8), s.Align(s.Center)).Children(func() {
			ui.Icon(lockIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			keyChipTextColor(keys, s.Palette.TextMuted)
		})
		keyActionCell(func() {})
		keyActionCell(func() {})
		ui.Text(tr(label)).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
	})
}
