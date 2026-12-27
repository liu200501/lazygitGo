package app

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// On the Terminals page the palette's key opens the terminals' own commands,
// which act on the shell in front and leave the keyboard in a shell.
func TestTerminalPaletteRunsCommands(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	s.showTerminals()
	ready := func(count int) func() bool {
		return func() bool {
			target := s.terminals.target
			return target != nil && target.app.terminalSessionCount() == count && target.app.activeTerminal().pane != nil && !target.app.activeTerminal().loading
		}
	}
	terminalsWait(t, tt, updated, "the shell", ready(1))
	a := s.terminals.target.app
	focused := func() bool { return a.terminalFocused() && a.activeTerminal() != nil }
	a.showTerminalSession(a.activeTerminal().id)
	terminalsWait(t, tt, updated, "the keyboard in the shell", focused)
	settle := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
		finishFrames(tt)
	}
	open := func() {
		t.Helper()
		tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
		settle()
		if !s.palette.open || !s.palette.terminal {
			t.Fatal("the key does not open the terminals' commands")
		}
	}
	run := func(text string) {
		t.Helper()
		open()
		tt.Type(text)
		settle()
		tt.Key(0, ui.KeyEnter)
		settle()
		if s.palette.open {
			t.Fatalf("%q does not run: %v", text, tt.Texts())
		}
	}

	open()
	for _, text := range []string{"Tabs", "Panes", "New terminal tab", "Split terminal right"} {
		if !tt.HasText(text) {
			t.Errorf("no %q: %q", text, tt.Texts())
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminal-commands", tt)
	}
	tt.Key(0, ui.KeyEscape)
	settle()
	if s.palette.open || !focused() {
		t.Fatalf("Escape leaves open %v, the keyboard in the shell %v", s.palette.open, focused())
	}

	first := a.activeTerminal().id
	run("split terminal right")
	terminalsWait(t, tt, updated, "the split", ready(2))
	second := a.activeTerminal().id
	if second == first || !focused() {
		t.Fatalf("shell %d in front, with the keyboard %v", second, focused())
	}
	run("split on the left")
	if a.activeTerminal().id != first {
		t.Fatal("the keyboard did not move left")
	}
	run("swap with the split on the right")
	if a.term.layout.beside(first, splitLeft) != second || a.activeTerminal().id != first {
		t.Fatal("the shells did not change places")
	}
	if len(s.palette.recent) != 0 {
		t.Fatalf("remembered as recent: %v", s.palette.recent)
	}
	run("rename terminal")
	if !a.terminalRenameOpen() {
		t.Fatal("no form for the name")
	}
	a.closeTerminalRename()
	settle()

	open()
	if slices.ContainsFunc(s.terminalPaletteSpecs(), func(spec commandSpec) bool { return strings.Contains(string(spec.ID), "/theme/") }) {
		t.Error("every theme is listed before one is asked for")
	}
	s.closeCommandPalette(true)
	settle()
	run("theme: dracula")
	if s.activeApp().settings.Theme != "Dracula" {
		t.Errorf("the theme is %q", s.activeApp().settings.Theme)
	}

	before := len(s.terminals.entries())
	run("new workspace")
	terminalsWait(t, tt, updated, "the workspace", func() bool { return len(s.terminals.entries()) == before+1 && s.terminals.target.app != a })
	made := s.terminals.shownKey()
	run("previous workspace")
	if s.terminals.shownKey() == made {
		t.Fatal("still on the new workspace")
	}
}

// A right click inside a terminal offers what its header does, on that terminal.
func TestTerminalHasAContextMenu(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.TerminalRightClickPaste = data, false
	s.pushSettings(s.activeApp())
	s.showTerminals()
	ready := func(count int) func() bool {
		return func() bool {
			target := s.terminals.target
			return target != nil && target.app.terminalSessionCount() == count && target.app.activeTerminal().pane != nil && !target.app.activeTerminal().loading
		}
	}
	terminalsWait(t, tt, updated, "the shell", ready(1))
	a := s.terminals.target.app
	settle := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
		finishFrames(tt)
	}
	choose := func(id uint64, label string) {
		t.Helper()
		settle()
		tt.MoveTo(paneMiddle(t, tt, id))
		settle()
		tt.RightClickAt(paneMiddle(t, tt, id))
		settle()
		if tt.SystemMenu() != nil {
			t.Fatal("the menu is the system's")
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" && label == "Maximize terminal" {
			saveScreenshot(t, dir, "terminal-context-menu", tt)
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v: %q", err, tt.Texts())
		}
		settle()
	}
	first := a.activeTerminal().id
	choose(first, "Split terminal right")
	terminalsWait(t, tt, updated, "the split", ready(2))
	if a.term.layout.beside(first, splitRight) == 0 {
		t.Fatal("no split on the right")
	}
	choose(first, "Maximize terminal")
	if a.zoomedTerminal() != first {
		t.Fatal("not maximized")
	}
	choose(first, "Restore terminal size")
	choose(first, "Rename terminal")
	if !a.terminalRenameOpen() || a.term.renameID != first {
		t.Fatal("no form for the terminal that was clicked")
	}
	a.closeTerminalRename()
	settle()
	// The keys of the page itself.
	list := &s.terminals
	a.showTerminalSession(first)
	settle()
	before, count := list.shownKey(), len(list.entryKeys())
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyN)
	settle()
	made := list.shownKey()
	if made == before || len(list.entryKeys()) != count+1 {
		t.Fatalf("Ctrl+Shift+N: %q is shown, of %v", made, list.entryKeys())
	}
	terminalsWait(t, tt, updated, "the keyboard in the new workspace", func() bool { settle(); return ready(1)() && s.activeApp().terminalKeysApp() != nil })
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyPageUp)
	settle()
	if got := list.shownKey(); got != before {
		t.Fatalf("Ctrl+Shift+PageUp shows %q, want %q", got, before)
	}
	// Editors have the system's menus still.
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	settle()
	if a.term.menuDrawn || a.term.menuAreas != 0 {
		t.Fatalf("the window draws every menu, with the pointer on %d terminals", a.term.menuAreas)
	}
}

// From the ordinary palette both lists of the terminals open in its place.
func TestOrdinaryPaletteLeadsToTheTerminals(t *testing.T) {
	s, _, _, _ := noticeShell(t)
	s.palette.open = true
	s.invokeCommand("terminal/goto")
	if !s.palette.open || s.palette.query != "$" {
		t.Fatalf("open %v, query %q", s.palette.open, s.palette.query)
	}
	s.palette.query = ""
	s.invokeCommand("terminal/commands")
	if !s.palette.open || !s.palette.terminal || len(s.commandPaletteCandidates()) == 0 {
		t.Fatal("the terminals' commands did not open")
	}
	s.closeCommandPalette(false)
	if s.palette.terminal {
		t.Fatal("the next palette would be the terminals' again")
	}
}
