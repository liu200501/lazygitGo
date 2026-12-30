package app

import (
	"errors"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// One shortcut works in every program: it brings the lazygitGo window to the
// front, and puts it away when it already is. There is none until the user
// records one in Settings.

// systemShortcuts is the part of MyGo's global shortcut module it needs.
type systemShortcuts interface {
	RegisterWith(accelerator string, options mygo.GlobalShortcutOptions, fn func()) error
	Unregister(accelerator string)
}

var globalShortcuts systemShortcuts = mygo.GlobalShortcut

const (
	windowShortcutLabel = "Show or hide lazygitGo from any program"
	// windowShortcutID names the shortcut to desktops that bind it themselves,
	// and to the recorder shared with the editor's shortcuts.
	windowShortcutID = "toggle-window"
)

// windowShortcut holds the shortcut registered with the system. It is used on
// the UI thread only; post brings the desktop's late answers there.
type windowShortcut struct {
	system systemShortcuts
	post   func(func())
	// press runs when the shortcut is pressed. changed runs when the desktop
	// declined a shortcut after all, with the one that works instead.
	press   func()
	changed func(accelerator string)
	// active is what the system has now; wanted the setting last applied.
	active, wanted string
	// assigned is what a desktop that chooses the keys itself gave the shortcut.
	assigned string
	problem  string
	// serial tells a desktop's answer about an earlier shortcut.
	serial  uint64
	started bool
}

// start restores the shortcut of the settings. It reports why it does not work.
func (w *windowShortcut) start(accelerator string) error {
	w.started = true
	return w.set(accelerator)
}

// stop gives the keys back to the system.
func (w *windowShortcut) stop() {
	w.started = false
	w.serial++
	if w.active != "" {
		w.system.Unregister(w.active)
		w.active = ""
	}
}

// set replaces the shortcut, or removes it when accelerator is empty. When the
// new one is refused the one before keeps working.
func (w *windowShortcut) set(accelerator string) error {
	w.wanted, w.problem = accelerator, ""
	if accelerator == w.active {
		return nil
	}
	if accelerator != "" {
		if err := checkWindowShortcut(accelerator); err != nil {
			w.problem = err.Error()
			return err
		}
	}
	previous := w.active
	if previous != "" {
		// Both carry one ID, which only one shortcut may have.
		w.system.Unregister(previous)
	}
	w.active, w.assigned = "", ""
	w.serial++
	if accelerator == "" {
		return nil
	}
	err := w.register(accelerator, previous)
	if err == nil {
		return nil
	}
	reason := windowShortcutRefusal(accelerator, err)
	if previous != "" && w.register(previous, "") != nil {
		reason += " " + tr("The shortcut used before could not be restored either.")
	}
	w.problem = reason
	return errors.New(reason)
}

func (w *windowShortcut) register(accelerator, previous string) error {
	w.serial++
	serial := w.serial
	err := w.system.RegisterWith(accelerator, mygo.GlobalShortcutOptions{
		ID:          windowShortcutID,
		Description: tr(windowShortcutLabel),
		OnKeys: func(keys string) {
			w.post(func() {
				if serial == w.serial {
					w.bound(previous, keys)
				}
			})
		},
	}, safeEvent0(func() { w.press() }))
	if err == nil {
		w.active = accelerator
	}
	return err
}

// bound is the answer of a desktop that binds the keys itself: the keys it
// chose, or none when the user or the desktop declined.
func (w *windowShortcut) bound(previous, keys string) {
	if keys != "" {
		w.assigned = keys
		return
	}
	w.system.Unregister(w.active)
	w.active, w.assigned = "", ""
	w.serial++
	if previous != "" && w.register(previous, "") == nil {
		w.wanted = previous
		if w.changed != nil {
			w.changed(previous)
		}
	}
	w.problem = tr("The desktop did not accept this shortcut. Its own keyboard settings may allow it.")
}

// checkWindowShortcut refuses what must not be taken from every other program.
func checkWindowShortcut(accelerator string) error {
	keys, err := ui.ParseKeyShortcut(accelerator)
	if err != nil || keys.IsZero() {
		return errors.New(tr("This key cannot be used as a shortcut"))
	}
	if keys.Mods&^ui.Shift == 0 {
		return errors.New(tr("Hold Ctrl, Alt or the Command or Windows key with it: the shortcut works in every program."))
	}
	if keys.Mods == ui.Cmd {
		switch keys.Key {
		case ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX, ui.KeyZ, ui.KeyQ, ui.KeyS:
			return errors.New(trf("%s is used in almost every program. Choose another shortcut.", keys.String()))
		}
	}
	return nil
}

// windowShortcutRefusal says why the system did not take a shortcut.
func windowShortcutRefusal(accelerator string, err error) string {
	keys, _ := ui.ParseKeyShortcut(accelerator)
	if runtime.GOOS == "linux" && strings.Contains(err.Error(), "GlobalShortcuts portal") {
		return tr("This desktop does not let programs register global shortcuts.")
	}
	return trf("%s could not be registered. The system or another program may already use it.", keys.String())
}

// shortcutWindow is what the shortcut needs of the window.
type shortcutWindow interface {
	trayCloseWindow
	IsVisible() bool
	IsMinimized() bool
	IsFocused() bool
	Minimize()
}

// toggleWindow puts a window the user is in away, and brings any other back.
// Without a tray it is minimized, as nothing but the shortcut would show it.
func toggleWindow(window shortcutWindow, show func()) {
	if !window.IsVisible() || window.IsMinimized() || !window.IsFocused() {
		show()
		return
	}
	if !trayReady {
		window.Minimize()
		return
	}
	full := window.IsFullScreen()
	hideWindowForTray(window)
	if !full {
		// The program used before gets the keyboard back.
		hideApplication()
	}
}

// startWindowShortcut restores the user's shortcut for the window's life.
func (s *shell) startWindowShortcut(window shortcutWindow) {
	w := s.windowShortcut
	w.press = func() {
		if a := s.activeApp(); a != nil && a.code.shortcutRecording == windowShortcutID {
			// Pressed for the recorder, which the system kept it from.
			s.update(a.stopEditorShortcutRecording)
			return
		}
		toggleWindow(window, showMainWindow)
	}
	w.changed = func(accelerator string) {
		if a := s.activeApp(); a != nil {
			a.settings.GlobalShortcut = accelerator
			a.settingsChanged()
		}
	}
	if err := w.start(s.settings.GlobalShortcut); err != nil {
		if a := s.activeApp(); a != nil {
			a.notify("error", "The global shortcut does not work", err.Error())
		}
	}
}

// syncWindowShortcut applies a shortcut that reached the settings another way,
// as an import does.
func (a *app) syncWindowShortcut() {
	if w := a.windowShortcut; w != nil && w.started && w.wanted != a.settings.GlobalShortcut {
		_ = w.set(a.settings.GlobalShortcut)
	}
}

// chooseWindowShortcut is the user's choice; empty removes the shortcut. Only
// one that works is stored.
func (a *app) chooseWindowShortcut(accelerator string) {
	a.stopEditorShortcutRecording()
	w := a.windowShortcut
	if w == nil || !w.started {
		return
	}
	stored := a.settings.GlobalShortcut
	if accelerator != "" {
		if owner, taken := a.shortcutOwner(accelerator); taken {
			keys, _ := ui.ParseKeyShortcut(accelerator)
			w.problem = trf("%s is already used by %s", keys.String(), tr(owner))
			return
		}
	}
	if err := w.set(accelerator); err != nil {
		w.wanted = stored
		return
	}
	a.settings.GlobalShortcut = accelerator
	a.settingsChanged()
}

// shortcutOwner is the action of the app that has these keys, which a global
// shortcut would take from it.
func (a *app) shortcutOwner(accelerator string) (string, bool) {
	keys, err := ui.ParseKeyShortcut(accelerator)
	if err != nil {
		return "", false
	}
	pressed := boundKey{keys.Mods, keys.Key}
	if owner, reserved := reservedKeyOwner(pressed); reserved {
		return owner, true
	}
	bound := a.keyResolution().byID
	for _, ref := range keyCommandRefs() {
		for _, b := range bound[ref.id] {
			if b == pressed {
				return ref.label, true
			}
		}
	}
	return "", false
}

// captureWindowShortcut reads the key press the recorder waits for.
func (a *app) captureWindowShortcut(event ui.KeyEvent) bool {
	if a.code.shortcutRecording != windowShortcutID {
		return false
	}
	key := event.Key
	if key == ui.KeyUnknown {
		key = event.Physical
	}
	mods := event.Mods & (ui.Ctrl | ui.Alt | ui.Shift | ui.Super)
	switch {
	case event.Repeat || key == ui.KeyUnknown:
		return true
	case key == ui.KeyEscape && mods == 0:
		a.stopEditorShortcutRecording()
		return true
	case key == ui.KeyTab && mods&^ui.Shift == 0:
		a.stopEditorShortcutRecording()
		return false
	case key == ui.KeyBackspace && mods == 0:
		a.chooseWindowShortcut("")
		return true
	}
	accelerator := ui.KeyShortcut{Mods: mods, Key: key}.Accelerator()
	if err := checkWindowShortcut(accelerator); err != nil {
		// The recorder keeps waiting for a better one.
		a.windowShortcut.problem = err.Error()
		return true
	}
	a.chooseWindowShortcut(accelerator)
	return true
}

func (a *app) windowShortcutText() string {
	keys, err := ui.ParseKeyShortcut(a.settings.GlobalShortcut)
	if err != nil || keys.IsZero() {
		return tr("Not set")
	}
	return keys.String()
}

func (a *app) windowShortcutSetting() {
	w := a.windowShortcut
	if w == nil {
		w = &windowShortcut{}
		a.windowShortcut = w
	}
	face := s.Of(s.Width(editorShortcutColumnWidth), s.MinWidth(editorShortcutColumnWidth), s.Height(30), s.Gap(6),
		s.Align(s.Center), s.Padding(3, 8), s.BorderWidth(1), cockpitRadius(0))
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(tr("Global shortcut")).Style(s.FontWeight(s.Bold))
		revealSetting(ui.Text(tr(windowShortcutLabel)).Style(smallText(1), s.TextColor(s.Palette.TextMuted)), windowShortcutLabel)
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
			ui.Show(live(func() bool { return a.code.shortcutRecording == windowShortcutID }), func() {
				field := navButtonBase().Style(face, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.09))).
					AutoFocus().Label(trf("Record shortcut for %s", tr(windowShortcutLabel))).
					Tooltip(tr("Escape cancels; Backspace clears this shortcut"))
				field.Children(func() {
					ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Press a shortcut")).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
				})
				field.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
					taken := a.captureWindowShortcut(event)
					redraw()
					return taken
				}))
			}, func() {
				button := navButtonBase().Style(face, s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
					s.Hover(s.Background(s.Palette.SurfaceHover))).
					Label(trf("Record shortcut for %s", tr(windowShortcutLabel))).Tooltip(tr("Click, then press a shortcut"))
				button.Children(func() {
					ui.Icon(keyboardIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(live(a.windowShortcutText)).Style(smallText(1), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1))
				})
				button.OnClick(handler(func() {
					a.stopEditorShortcutRecording()
					w.problem = ""
					a.code.shortcutRecording = windowShortcutID
				}))
			})
			flatIconButton(trf("Clear %s shortcut", tr(windowShortcutLabel)), "Remove this global shortcut", trashIcon, 13, 4,
				func() bool { return a.settings.GlobalShortcut == "" }, func() { a.chooseWindowShortcut("") })
		})
		fieldProblem(func() string { return w.problem })
		ui.Show(live(func() bool { return w.assigned != "" }), func() {
			ui.Text(live(func() string { return trf("Your desktop assigned %s to it.", w.assigned) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		})
	})
}
