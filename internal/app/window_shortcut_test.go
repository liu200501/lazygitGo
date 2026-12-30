package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakeShortcuts struct {
	refused map[string]error
	held    map[string]func()
	onKeys  map[string]func(string)
	log     []string
}

func newFakeShortcuts() *fakeShortcuts {
	return &fakeShortcuts{refused: map[string]error{}, held: map[string]func(){}, onKeys: map[string]func(string){}}
}

func (f *fakeShortcuts) RegisterWith(accelerator string, options mygo.GlobalShortcutOptions, fn func()) error {
	f.log = append(f.log, "+"+accelerator)
	if err := f.refused[accelerator]; err != nil {
		return err
	}
	if len(f.held) != 0 {
		return errors.New("the ID is taken")
	}
	f.held[accelerator], f.onKeys[accelerator] = fn, options.OnKeys
	return nil
}

func (f *fakeShortcuts) Unregister(accelerator string) {
	f.log = append(f.log, "-"+accelerator)
	delete(f.held, accelerator)
}

func accelerator(t *testing.T, mods ui.Modifiers, key ui.Key) string {
	t.Helper()
	return ui.KeyShortcut{Mods: mods, Key: key}.Accelerator()
}

// shortcutTestApp is a page whose window holds stored.
func shortcutTestApp(t *testing.T, stored string) (*app, *fakeShortcuts) {
	t.Helper()
	system := newFakeShortcuts()
	a := newApp(nil)
	a.pathUserData = t.TempDir()
	a.settings.GlobalShortcut = stored
	a.windowShortcut = &windowShortcut{system: system, post: func(fn func()) { fn() }, press: func() {}}
	a.windowShortcut.changed = func(accelerator string) { a.settings.GlobalShortcut = accelerator }
	if err := a.windowShortcut.start(stored); err != nil {
		t.Fatal(err)
	}
	return a, system
}

func (f *fakeShortcuts) only(accelerator string) bool {
	_, held := f.held[accelerator]
	return held && len(f.held) == 1
}

func TestGlobalShortcutIsRecordedStoredAndCleared(t *testing.T) {
	a, system := shortcutTestApp(t, "")
	if len(system.log) != 0 {
		t.Fatalf("something was registered without being asked for: %v", system.log)
	}
	a.code.shortcutRecording = windowShortcutID
	// Shift alone types, and the recorder waits on.
	if !a.captureWindowShortcut(ui.KeyEvent{Key: ui.KeyG, Mods: ui.Shift}) || a.windowShortcut.problem == "" ||
		a.code.shortcutRecording != windowShortcutID || len(system.log) != 0 {
		t.Fatal("a shortcut without a modifier was taken")
	}
	want := accelerator(t, ui.Ctrl|ui.Alt, ui.KeyG)
	a.captureWindowShortcut(ui.KeyEvent{Key: ui.KeyG, Mods: ui.Ctrl | ui.Alt})
	if !system.only(want) || a.settings.GlobalShortcut != want || a.windowShortcut.problem != "" || a.code.shortcutRecording != "" {
		t.Fatalf("held %v, stored %q, problem %q", system.held, a.settings.GlobalShortcut, a.windowShortcut.problem)
	}
	if loadAppSettings(a.pathUserData).GlobalShortcut != want {
		t.Fatal("the shortcut was not saved")
	}
	a.code.shortcutRecording = windowShortcutID
	a.captureWindowShortcut(ui.KeyEvent{Key: ui.KeyEscape})
	if !system.only(want) || a.code.shortcutRecording != "" {
		t.Fatal("Escape did not just cancel")
	}
	a.code.shortcutRecording = windowShortcutID
	a.captureWindowShortcut(ui.KeyEvent{Key: ui.KeyBackspace})
	if len(system.held) != 0 || a.settings.GlobalShortcut != "" {
		t.Fatal("Backspace did not clear the shortcut")
	}
}

func TestRefusedGlobalShortcutKeepsTheOneBefore(t *testing.T) {
	before, taken := accelerator(t, ui.Ctrl|ui.Alt, ui.KeyG), accelerator(t, ui.Ctrl|ui.Alt, ui.KeyH)
	a, system := shortcutTestApp(t, before)
	system.refused[taken] = errors.New("held by another program")
	a.chooseWindowShortcut(taken)
	if !system.only(before) || a.settings.GlobalShortcut != before || a.windowShortcut.problem == "" {
		t.Fatalf("held %v, stored %q, problem %q", system.held, a.settings.GlobalShortcut, a.windowShortcut.problem)
	}
	// Saving other settings does not try the refused one again.
	count := len(system.log)
	a.syncWindowShortcut()
	if len(system.log) != count {
		t.Fatalf("registered again: %v", system.log)
	}
	// The app's own keys are refused before the system is asked.
	a.chooseWindowShortcut(accelerator(t, ui.Ctrl, ui.KeyS))
	if len(system.log) != count || !system.only(before) || a.windowShortcut.problem == "" {
		t.Fatal("a shortcut of the app itself was registered for every program")
	}
	// A key the system has no name for is no request to clear the shortcut.
	a.code.shortcutRecording = windowShortcutID
	a.captureWindowShortcut(ui.KeyEvent{Key: ui.Key(9999), Mods: ui.Ctrl})
	if !system.only(before) || a.windowShortcut.problem != tr("This key cannot be used as a shortcut") {
		t.Fatalf("held %v, problem %q", system.held, a.windowShortcut.problem)
	}
	system.refused[before] = errors.New("gone")
	a.chooseWindowShortcut(taken)
	if !strings.Contains(a.windowShortcut.problem, tr("The shortcut used before could not be restored either.")) {
		t.Fatalf("problem %q", a.windowShortcut.problem)
	}
}

func TestDesktopMayDeclineAGlobalShortcutLater(t *testing.T) {
	before, declined := accelerator(t, ui.Ctrl|ui.Alt, ui.KeyG), accelerator(t, ui.Ctrl|ui.Alt, ui.KeyH)
	a, system := shortcutTestApp(t, before)
	stale := system.onKeys[before]
	a.chooseWindowShortcut(declined)
	stale("") // about a shortcut that is no longer registered
	if !system.only(declined) {
		t.Fatal("a late answer about another shortcut was believed")
	}
	system.onKeys[declined]("")
	if !system.only(before) || a.settings.GlobalShortcut != before || a.windowShortcut.problem == "" {
		t.Fatalf("held %v, stored %q", system.held, a.settings.GlobalShortcut)
	}
	system.onKeys[before]("Meta+G")
	if a.windowShortcut.assigned != "Meta+G" {
		t.Fatal("the keys the desktop chose are not shown")
	}
}

func TestGlobalShortcutIsRestoredAndReleased(t *testing.T) {
	stored := accelerator(t, ui.Ctrl|ui.Alt, ui.KeyG)
	a, system := shortcutTestApp(t, stored)
	if !system.only(stored) {
		t.Fatal("the stored shortcut was not registered at start")
	}
	a.windowShortcut.stop()
	if len(system.held) != 0 {
		t.Fatal("the shortcut outlived the window")
	}
	a.syncWindowShortcut()
	if len(system.held) != 0 {
		t.Fatal("a closing window registered it again")
	}
	// One that fails at start is reported and stays chosen.
	system.refused[stored] = errors.New("held")
	if err := a.windowShortcut.start(stored); err == nil || a.settings.GlobalShortcut != stored {
		t.Fatalf("err %v, stored %q", err, a.settings.GlobalShortcut)
	}
	// Settings are a file: nonsense in it reaches no system call.
	count := len(system.log)
	for _, bad := range []string{"nonsense+", "G", "Shift+G", "F5"} {
		if a.windowShortcut.set(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if len(system.log) != count {
		t.Fatalf("calls: %v", system.log[count:])
	}
}

type toggledWindow struct {
	trayCloseTestWindow
	visible, minimized, focused bool
	minimizes                   int
}

func (w *toggledWindow) IsVisible() bool   { return w.visible }
func (w *toggledWindow) IsMinimized() bool { return w.minimized }
func (w *toggledWindow) IsFocused() bool   { return w.focused }
func (w *toggledWindow) Minimize()         { w.minimizes++ }

// withoutSystemHide keeps a test from hiding the program it runs in, and lets
// it see what would have been.
func withoutSystemHide(t *testing.T) *[]string {
	t.Helper()
	hide, show, hidden := hideSystemApplication, showSystemApplication, applicationHidden
	t.Cleanup(func() { hideSystemApplication, showSystemApplication, applicationHidden = hide, show, hidden })
	var calls []string
	hideSystemApplication = func() { calls = append(calls, "hide") }
	showSystemApplication = func() { calls = append(calls, "show") }
	applicationHidden = false
	return &calls
}

func TestGlobalShortcutTogglesTheWindow(t *testing.T) {
	previous := trayReady
	t.Cleanup(func() { trayReady = previous })
	calls := withoutSystemHide(t)
	for _, test := range []struct {
		name                         string
		window                       toggledWindow
		tray                         bool
		shows, hides, minimizes, app int
	}{
		{"hidden in the tray", toggledWindow{focused: true}, true, 1, 0, 0, 0},
		{"minimized", toggledWindow{visible: true, minimized: true}, true, 1, 0, 0, 0},
		{"behind another", toggledWindow{visible: true}, true, 1, 0, 0, 0},
		{"in use", toggledWindow{visible: true, focused: true}, true, 0, 1, 0, 1},
		{"in use without a tray", toggledWindow{visible: true, focused: true}, false, 0, 0, 1, 0},
	} {
		trayReady = test.tray
		*calls = nil
		shows := 0
		toggleWindow(&test.window, func() { shows++ })
		if shows != test.shows || test.window.hides != test.hides || test.window.minimizes != test.minimizes || len(*calls) != test.app {
			t.Errorf("%s: shows=%d hides=%d minimizes=%d app=%v", test.name, shows, test.window.hides, test.window.minimizes, *calls)
		}
	}
	*calls, applicationHidden = nil, false
	unhideApplication()
	if slices.Contains(*calls, "show") {
		t.Fatal("an app that was not hidden was shown")
	}
	hideApplication()
	unhideApplication()
	unhideApplication()
	if !slices.Equal(*calls, []string{"hide", "show"}) {
		t.Fatalf("calls %v", *calls)
	}
}

// It is a control of its own, apart from the switches around it.
func TestGlobalShortcutHasItsOwnGroup(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.trySetting(settingsPageBehavior, windowShortcutLabel)
	h.refresh()
	h.refresh()
	title, titled := h.tester.Find("Global shortcut")
	recorder, found := h.tester.Find("Record shortcut for " + windowShortcutLabel)
	if !titled || !found || recorder.Y <= title.Y {
		t.Fatalf("title %+v %v, recorder %+v %v", title, titled, recorder, found)
	}
	issueShot(t, h, "global-shortcut")
}
