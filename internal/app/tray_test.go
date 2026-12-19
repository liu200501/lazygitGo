package app

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The tray menu is the only way back once the window is hidden, so it always
// offers opening the window and quitting for good.
func TestTrayMenuOffersOpenAndQuit(t *testing.T) {
	items := trayMenu().Items()
	if len(items) != 3 {
		t.Fatalf("the tray menu has %d items, want 3", len(items))
	}
	if items[0].Label != "Open lazygitGo" {
		t.Errorf("the first item is %q, want Open lazygitGo", items[0].Label)
	}
	if items[1].Type != mygo.MenuItemSeparator {
		t.Errorf("the second item is %q, want a separator", items[1].Type)
	}
	if items[2].Label != "Quit" {
		t.Errorf("the last item is %q, want Quit", items[2].Label)
	}
}

func TestTrayMenuStartsWithOpenForActiveRepository(t *testing.T) {
	previous := appShell
	t.Cleanup(func() { appShell = previous })
	appShell = newShell(nil)
	page := readyShellTab(appShell, "/work/project")
	appShell.active = appShell.indexOf(page)
	page.app.snapshot.Branch = "feature/long-branch-name"
	page.app.snapshot.Files = []repository.File{{Path: "main.go", Status: " M"}}

	items := trayMenu().Items()
	if items[0].Label != "Open lazygitGo" || items[0].Disabled {
		t.Fatalf("the first tray item should open the window, got %+v", items[0])
	}
}

// The tray reads both icons from the resources directory the build ships, so
// a missing file must fail here rather than leave the tray without an image.
func TestTrayIconsAreShipped(t *testing.T) {
	for _, name := range []string{"../../resources/tray.png", "../../resources/tray-template.png"} {
		f, err := os.Open(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
			t.Errorf("%s is %dx%d, want 64x64", name, b.Dx(), b.Dy())
		}
	}
}

// The menu follows the interface language, like the window's own controls.
func TestTrayMenuFollowsTheLanguage(t *testing.T) {
	before := currentLanguage
	defer func() { currentLanguage = before }()
	currentLanguage = "zh-Hans"

	items := trayMenu().Items()
	if items[0].Label != "打开 lazygitGo" || items[2].Label != "退出" {
		t.Fatalf("the menu stayed English: %q, %q", items[0].Label, items[2].Label)
	}
}

// Closing hides only while a tray exists to reopen the window, and never
// while the app is quitting: otherwise the quit would leave it hidden.
func TestCloseHidesOnlyWithATrayAndOutsideAQuit(t *testing.T) {
	ready, wasQuitting := trayReady, quitting
	defer func() { trayReady, quitting = ready, wasQuitting }()

	trayReady, quitting = false, false
	if hideOnCloseEnabled() {
		t.Error("a close hides without a tray, so the window could not return")
	}

	trayReady = true
	if !hideOnCloseEnabled() {
		t.Error("a close does not hide while the tray is ready")
	}

	quitting = true
	if hideOnCloseEnabled() {
		t.Error("a quit hid the window instead of closing it")
	}
}

// trayCloseTestWindow records the native calls and lets a test finish the
// asynchronous fullscreen exit after checking that nothing hid it too early.
type trayCloseTestWindow struct {
	full      bool
	exitCalls int
	hides     int
	offs      int
	onLeave   []func()
}

type trayLifecycleWindow struct {
	trayCloseTestWindow
	closing func(*mygo.CloseEvent)
	closed  []func()
}

func (w *trayLifecycleWindow) OnClose(fn func(*mygo.CloseEvent)) func() {
	w.closing = fn
	return func() {}
}

func (w *trayLifecycleWindow) OnClosed(fn func()) func() {
	w.closed = append(w.closed, fn)
	return func() {}
}

func (*trayLifecycleWindow) Show()  {}
func (*trayLifecycleWindow) Focus() {}

func (w *trayLifecycleWindow) Close() {
	event := &mygo.CloseEvent{}
	w.closing(event)
	if !event.DefaultPrevented() {
		for _, notify := range w.closed {
			notify()
		}
	}
}

type recordingTray struct{ removals int }

func (*recordingTray) SetMenu(*mygo.Menu) {}
func (t *recordingTray) Destroy()         { t.removals++ }

func TestWindowCloseRemovesTrayOnlyAfterUnsavedChangesAreResolved(t *testing.T) {
	oldTray, ready, quit, onClose := appTray, trayReady, quitting, quitOnClose
	t.Cleanup(func() {
		appTray, trayReady, quitting, quitOnClose = oldTray, ready, quit, onClose
	})
	s := newShell(nil)
	page := readyShellTab(s, t.TempDir()).app
	window := &trayLifecycleWindow{}
	s.bindWindowClose(window)
	icon := &recordingTray{}
	appTray, trayReady, quitting, quitOnClose = icon, true, false, false
	window.Close()
	if window.hides != 1 || icon.removals != 0 || appTray != icon {
		t.Fatal("hiding the window removed its tray icon")
	}

	quitOnClose, page.settings.QuitOnClose = true, true
	buffer := &editor.State{Buffer: editor.NewBuffer("original")}
	buffer.Insert("unsaved")
	page.code.documents = map[string]*codeDocument{"note.txt": {path: "note.txt", state: buffer}}
	page.code.tabs = []string{"note.txt"}
	window.Close()
	if page.confirm == nil {
		t.Fatal("closing skipped the pending edit")
	}
	page.cancelConfirm()
	if !trayReady || icon.removals != 0 || appTray != icon {
		t.Fatal("canceling the unsaved-changes prompt removed the tray icon")
	}

	window.Close()
	if page.confirm == nil {
		t.Fatal("the canceled close lost the edit")
	}
	page.confirm.alternative()
	if icon.removals != 1 || trayReady || appTray != nil {
		t.Fatalf("confirmed close left tray %v ready=%t after %d removals", appTray, trayReady, icon.removals)
	}
}

func (w *trayCloseTestWindow) Hide()              { w.hides++ }
func (w *trayCloseTestWindow) IsFullScreen() bool { return w.full }
func (w *trayCloseTestWindow) SetFullScreen(full bool) {
	if !full {
		w.exitCalls++
	}
}
func (w *trayCloseTestWindow) OnLeaveFullScreen(fn func()) func() {
	w.onLeave = append(w.onLeave, fn)
	return func() { w.offs++ }
}
func (w *trayCloseTestWindow) leaveFullScreen() {
	w.full = false
	for _, fn := range w.onLeave {
		fn()
	}
}

// Native fullscreen must be left before orderOut hides a window to the tray:
// doing both at once leaves AppKit's fullscreen space showing a black screen.
func TestCloseToTrayLeavesFullScreenBeforeHiding(t *testing.T) {
	normal := &trayCloseTestWindow{}
	hideWindowForTray(normal)
	if normal.hides != 1 || normal.exitCalls != 0 {
		t.Fatalf("an ordinary close did %+v, want one immediate hide and no fullscreen exit", normal)
	}

	full := &trayCloseTestWindow{full: true}
	hideWindowForTray(full)
	if full.hides != 0 {
		t.Fatal("the fullscreen window hid before leaving its AppKit fullscreen space")
	}
	if full.exitCalls != 1 || len(full.onLeave) != 1 {
		t.Fatalf("the fullscreen close did not request one observed exit: %+v", full)
	}
	full.leaveFullScreen()
	if full.hides != 1 || full.offs != 1 {
		t.Fatalf("leaving fullscreen did not finish one close-to-tray hide: %+v", full)
	}
}

func TestCloseBehaviorSettingDecidesWhetherCloseHides(t *testing.T) {
	previousReady, previousQuitting, previousQuit := trayReady, quitting, quitOnClose
	t.Cleanup(func() { trayReady, quitting, quitOnClose = previousReady, previousQuitting, previousQuit })
	trayReady, quitting = true, false

	quitOnClose = false
	if !hideOnCloseEnabled() {
		t.Fatal("closing did not hide the window with a tray and the default setting")
	}
	quitOnClose = true
	if hideOnCloseEnabled() {
		t.Fatal("closing hid the window although the user chose to quit on close")
	}
	quitOnClose, trayReady = false, false
	if hideOnCloseEnabled() {
		t.Fatal("closing hid the window with no tray to bring it back")
	}
}

func TestCloseBehaviorSettingIsStoredAsQuitOnClose(t *testing.T) {
	a := newApp(nil)
	a.pathUserData = t.TempDir()
	if a.settings.QuitOnClose {
		t.Fatal("a new install must keep running in the tray")
	}
	a.settings.QuitOnClose = true
	a.saveSettings()
	if !loadAppSettings(a.pathUserData).QuitOnClose {
		t.Fatal("the quit-on-close choice was not saved")
	}
	t.Cleanup(func() { quitOnClose = false })
}
