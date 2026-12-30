package app

import (
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// shortcutDefinition supplies stable logical provenance at registration.
// Labels are already presentation-ready; custom command names are user data,
// not entries in the translation catalog.
type shortcutDefinition struct {
	id    string
	chord string
	label string
}

// invokeShortcut records the accepted key, optionally acknowledges it, then
// hands an immutable invocation to this action. Callers must pass the returned
// invocation explicitly into any longer workflow instead of reading a mutable
// current-shortcut value on a worker.
func (a *app) invokeShortcut(def shortcutDefinition, run func(repository.ShortcutInvocation)) {
	// A click can activate a row through the same path as Enter. It is not a
	// key press, so it is neither logged nor acknowledged as one.
	if def.chord == "Enter" && a.lastInputPointer {
		if run != nil {
			run(repository.ShortcutInvocation{ID: def.id, Chord: def.chord, Label: def.label})
		}
		return
	}
	if quietKey(def.id) {
		if run != nil {
			run(repository.ShortcutInvocation{ID: def.id, Chord: def.chord, Label: def.label})
		}
		return
	}
	inv := a.commandLog.RecordShortcut(repository.ShortcutInvocation{
		ID: def.id, Chord: def.chord, Label: def.label,
	})
	if !a.settings.DisableShortcutToasts && strings.TrimSpace(def.label) != "" {
		a.notifyToast(appToast{
			id: "shortcut:" + def.id, kind: "shortcut", title: def.chord,
			description: def.label, timeout: 2 * time.Second,
		})
	}
	if run != nil {
		run(inv)
	}
}

// onShortcut registers a window shortcut with provenance, for as long as the
// component calling it lasts: put it under ui.Show where it holds only under a
// condition. A modal layer above holds it back, and so does the focused element
// taking the key.
func (a *app) onShortcut(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	ui.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	ui.Shortcut(mods, key, handler(func() { a.invokeShortcut(def, shortcutCallback(run)) }))
}

func shortcut(id, chord, label string) shortcutDefinition {
	return shortcutDefinition{id: id, chord: chord, label: label}
}

// installShortcutObserver is called by the root view, once.
func (a *app) installShortcutObserver() {
	ui.Current().ObserveShortcuts(safeEvent(a.onNativeShortcut))
}

func cmdShortcutChord() string {
	if ui.Cmd != ui.Ctrl {
		return "Cmd"
	}
	return "Ctrl"
}

// onWindowShortcut is onShortcut: the retained ui has one kind of window
// shortcut.
func (a *app) onWindowShortcut(mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	a.onShortcut(mods, key, def, run)
}

func (a *app) onElementShortcut(e ui.Element, mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	e.OnShortcut(mods, key, handler(func() { a.invokeShortcut(def, shortcutCallback(run)) }))
}

// onKeyShortcut is onElementShortcut for a key the element takes only while
// when says so (nil is always); otherwise the key goes on.
func (a *app) onKeyShortcut(e ui.Element, mods ui.Modifiers, key ui.Key, def shortcutDefinition, when func() bool, run func()) {
	recorded := ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}
	e.DescribeShortcut(recorded, mods, key)
	e.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		if event.Mods != mods || event.Key != key {
			return false
		}
		if when != nil && !when() {
			// The key goes on to the control, which the observer logs as its own.
			e.DescribeShortcut(ui.ShortcutDescriptor{}, mods, key)
			return false
		}
		e.DescribeShortcut(recorded, mods, key)
		handler(func() { a.invokeShortcut(def, shortcutCallback(run)) })()
		return true
	}))
}

// onElementSubmit annotates the callback, never the view construction itself.
// Registration must not acknowledge anything before a real submit action.
func (a *app) onElementSubmit(input *ui.TextInputElement, def shortcutDefinition, run func()) {
	input.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, 0, ui.KeyEnter)
	input.OnSubmit(handler(func() { a.invokeShortcut(def, shortcutCallback(run)) }))
}

// onOverlayShortcut preserves the exact trigger/priority of MyGo modal
// shortcuts: run is called only for a shortcut the active overlay receives.
func (a *app) onOverlayShortcut(e ui.Element, mods ui.Modifiers, key ui.Key, def shortcutDefinition, run func()) {
	e.DescribeShortcut(ui.ShortcutDescriptor{ID: def.id, Label: def.label, AlreadyRecorded: true}, mods, key)
	e.OverlayShortcut(mods, key, handler(func() { a.invokeShortcut(def, shortcutCallback(run)) }))
}

func shortcutCallback(run func()) func(repository.ShortcutInvocation) {
	if run == nil {
		return nil
	}
	return func(_ repository.ShortcutInvocation) { run() }
}

func customShortcutDefinition(command customCommandSetting) shortcutDefinition {
	name := command.Name
	if name == "" {
		name = commandTitle(command.Command)
	}
	return shortcutDefinition{
		id:    "custom/" + strings.Join(command.Contexts, ",") + "/" + command.Key + "/" + name,
		chord: customCommandDisplayKey(command.Key), label: name,
	}
}
