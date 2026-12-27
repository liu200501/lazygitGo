package app

import (
	"os"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestTerminalFontTakesIconsFromANerdFont(t *testing.T) {
	named := func(names ...string) (list []ui.FontFamily) {
		for _, name := range names {
			list = append(list, ui.FontFamily{Name: name})
		}
		return list
	}
	for _, c := range []struct {
		families []ui.FontFamily
		want     string
	}{
		{named("Arial", "Consolas"), ""},
		{named("FiraCode Nerd Font Propo", "FiraCode Nerd Font", "FiraCode Nerd Font Mono"), "FiraCode Nerd Font Mono"},
		{named("FiraCode Nerd Font Mono", "Symbols Nerd Font Mono", "Symbols Nerd Font"), "Symbols Nerd Font Mono"},
		{named("Monaspace Neon NF"), "Monaspace Neon NF"},
	} {
		if got := iconFontAmong(c.families); got != c.want {
			t.Errorf("%v: %q, want %q", c.families, got, c.want)
		}
	}
	for _, c := range [][3]string{{"System", "", "monospace"}, {"", "X NF", "monospace, X NF"}, {"Consolas", "X NF", "Consolas, X NF"}, {"X NF", "X NF", "X NF"}} {
		if got := terminalFontFamily(c[0], c[1]); got != c[2] {
			t.Errorf("%q with %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// An open terminal takes the settings at once, and older settings get defaults.
func TestTerminalFontSettingsReachOpenTerminals(t *testing.T) {
	old := normalizeSettings(appSettings{})
	if old.TerminalFont != "System" || old.TerminalFontSize != defaultTerminalFontSize || old.TerminalFontWeight != defaultFontWeight || old.TerminalLineHeight != 1 {
		t.Fatalf("%q %v %v %v", old.TerminalFont, old.TerminalFontSize, old.TerminalFontWeight, old.TerminalLineHeight)
	}
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	s.showTerminals()
	terminalsWait(t, tt, updated, "the shell", func() bool {
		target := s.terminals.target
		return target != nil && target.app.terminalSessionCount() == 1 && target.app.activeTerminal().pane != nil
	})
	pane := s.terminals.target.app.activeTerminal().pane
	settle := func() {
		for range 3 {
			redraw()
			tt.Frame()
		}
	}
	settle()
	// Folder, Git branch, home and a chevron: icons that system fonts lack.
	pane.Feed([]byte("\x1b[2J\x1b[H\uf07b src  \ue725 main  \uf015 home  \ue0b0 \uf121 code  \U000f024b folder\r\n"))
	settle()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminal-icons", tt)
	}
	before, _, _ := pane.RowMetrics()
	s.activeApp().settings.TerminalFontSize = 20
	s.activeApp().settingsChanged()
	settle()
	larger, _, _ := pane.RowMetrics()
	if larger <= before*1.3 {
		t.Fatalf("rows of %v and then of %v", before, larger)
	}
	s.activeApp().settings.TerminalLineHeight = 1.5
	s.activeApp().settingsChanged()
	settle()
	if wider, _, _ := pane.RowMetrics(); wider <= larger*1.3 {
		t.Fatalf("rows of %v and then of %v", larger, wider)
	}
	s.activeApp().openSettingsSection(settingsPageTerminal)
	settle()
	finishFrames(tt)
	for _, label := range []string{"Terminal font size", "Terminal font", "Terminal font weight", "Terminal line spacing"} {
		if !tt.HasText(label) {
			t.Errorf("Settings has no %q", label)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminal-font-settings", tt)
	}
}

// The Terminals page has the settings dialog, and the terminals on it belong to
// another app, which has each change at once and not with the next one.
func TestTerminalFontFollowsTheTerminalsPage(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	s.showTerminals()
	terminalsWait(t, tt, updated, "the shell", func() bool {
		target := s.terminals.target
		return target != nil && target.app.terminalSessionCount() == 1 && target.app.activeTerminal().pane != nil
	})
	page, owner := s.activeTab().app, s.terminals.target.app
	if page == owner {
		t.Fatal("the page's own app has the terminals: nothing to test")
	}
	page.openSettingsSection(settingsPageTerminal)
	for _, family := range []string{"Arial", "Consolas", "Courier New"} {
		page.settings.TerminalFont = family
		page.settingsChanged()
		for range 3 {
			tt.Frame()
		}
		if want := terminalFontFamily(family, installedIconFont()); !strings.Contains(owner.activeTerminal().font, want) {
			t.Fatalf("%s is chosen, and the terminal has %s", family, owner.activeTerminal().font)
		}
	}
}
