package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// Settings opens in every part of a page: what takes the letters there has no
// use for its key.
func TestSettingsKeyWorksInEveryModeOfAPage(t *testing.T) {
	for name, enter := range map[string]func(a *app){
		"list":            func(*app) {},
		"line selection":  func(a *app) { a.lineSelectMode = true },
		"fullscreen diff": func(a *app) { a.diffFullscreen = true },
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := historyHarness(t)
			h.app.openNavSection(sectionChanges)
			h.refresh()
			enter(h.app)
			h.refresh()
			h.tester.Key(ui.Ctrl, ui.KeyComma)
			h.refresh()
			if dir := os.Getenv("ZZSHOTS"); dir != "" {
				saveScreenshot(t, dir, "settings-over-"+name, h.tester)
			}
			if !h.app.settingsUI.open {
				t.Fatal("Ctrl+, did not open Settings")
			}
			h.tester.Key(0, ui.KeyEscape)
			h.refresh()
			if h.app.settingsUI.open {
				t.Fatal("Escape did not close Settings")
			}
		})
	}
}

// Pressing a digit with the terminal open beside the page goes to that page,
// where the next key still works, and not into the shell.
func TestSwitchingPagesBesideAnOpenTerminalKeepsTheKeyboardOnThePage(t *testing.T) {
	peers := make(chan monitoredTerminalPeer, 1)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	a := h.app
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell to start", func() bool { return a.activeTerminal() != nil && a.activeTerminal().pane != nil })
	h.refresh()
	h.tester.Advance(time.Second)
	h.refresh()
	a.focusPane("sidebar")
	a.focusPane(a.pagePrimaryPane())
	h.refresh()
	if a.terminalFocused() {
		t.Fatal("the page could not take the keyboard back")
	}
	h.tester.Key(ui.Alt, ui.KeyPageDown)
	h.refresh()
	h.refresh()
	if a.workspaceTab == sectionChanges || a.terminalFocused() {
		t.Fatalf("section %d, keyboard in the terminal = %v", a.workspaceTab, a.terminalFocused())
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if !a.settingsUI.open {
		t.Fatal("Ctrl+, did not open Settings after switching pages")
	}
}

func TestOnlyKeysAShellCannotReceiveAreTakenFromTheTerminal(t *testing.T) {
	for _, b := range []boundKey{{ui.Ctrl, ui.KeyComma}, {ui.Ctrl, ui.KeySemicolon}} {
		if !terminalSpares(b) {
			t.Errorf("%s stays with the shell", boundKeyLabel(b))
		}
	}
	for _, b := range []boundKey{{ui.Ctrl, ui.KeyL}, {ui.Ctrl, ui.KeyC}, {0, ui.KeyF1}, {0, ui.KeyComma}, {ui.Ctrl, ui.KeySlash}} {
		if terminalSpares(b) {
			t.Errorf("%s is taken from the shell", boundKeyLabel(b))
		}
	}
}

func TestTheDockDoesNotTakeTheKeyboardOfAPage(t *testing.T) {
	h, _ := historyHarness(t)
	a := h.app
	a.term.panelOpen = true
	a.workspaceTab = sectionBranches
	if pane := a.primaryKeyboardPane(); pane != a.pagePrimaryPane() {
		t.Fatalf("the page starts on %q beside an open terminal", pane)
	}
}
