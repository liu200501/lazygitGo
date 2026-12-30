package app

import (
	"os"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
)

// Profiles that kept the old default text get the new one, once.
func TestTerminalTextMigratesOnlyTheOldDefault(t *testing.T) {
	old := appSettings{TerminalFont: "System", TerminalFontSize: 13, TerminalFontWeight: 400}
	if got := normalizeSettings(old); got.TerminalFont != defaultTerminalFont || got.TerminalFontSize != 14 || got.TerminalFontWeight != 500 {
		t.Errorf("the old default became %q %v %v", got.TerminalFont, got.TerminalFontSize, got.TerminalFontWeight)
	}
	chosen, again := old, old
	chosen.TerminalFontSize, again.TerminalTextMigrated = 16, true
	for _, c := range []appSettings{chosen, again} {
		if got := normalizeSettings(c); got.TerminalFont != "System" || got.TerminalFontSize != c.TerminalFontSize || got.TerminalFontWeight != 400 {
			t.Errorf("a choice became %q %v %v", got.TerminalFont, got.TerminalFontSize, got.TerminalFontWeight)
		}
	}
}

// Every theme's terminal can be read: its text, and what programs color.
func TestTerminalSchemesAreReadable(t *testing.T) {
	for _, name := range themeNames {
		light, dark := terminalSchemes(appSettings{Theme: name, TerminalFollowTheme: true})
		for _, th := range []*terminal.Theme{light, dark} {
			if r := colorContrastRatio(th.Foreground, th.Background); r < 4.5 {
				t.Errorf("%s: text contrast %.2f", name, r)
			}
			under := th.Background.Mix(style.RGB(th.Selection.R, th.Selection.G, th.Selection.B), float32(th.Selection.A)/255)
			if r := colorContrastRatio(th.Foreground, under); r < 4.45 {
				t.Errorf("%s: selected text contrast %.2f", name, r)
			}
			for i, c := range th.Palette {
				if r := colorContrastRatio(c, th.Background); i != 0 && r < 4.45 {
					t.Errorf("%s: ANSI %d contrast %.2f", name, i, r)
				}
			}
		}
	}
}

// A theme's terminal has the theme's text and colors of its own.
func TestTerminalSchemeIsTheThemes(t *testing.T) {
	seen := map[[16]style.Color]string{}
	for name := range ghosttyPalettes {
		settings := appSettings{Theme: name, TerminalFollowTheme: true}
		page := themeForSettings(settings, false)
		_, th := terminalSchemes(settings)
		if th.Foreground != page.Text || th.Background != page.Background {
			t.Errorf("%s: %v on %v, not the theme's", name, th.Foreground, th.Background)
		}
		if th.Palette == herdrPalette(page.Dark) {
			t.Errorf("%s has no colors of its own: Ghostty has no such theme", name)
		}
		if other := seen[th.Palette]; other != "" && !strings.HasPrefix(name, "Tokyo") {
			t.Errorf("%s has the colors of %s", name, other)
		}
		seen[th.Palette] = name
	}
	if _, th := terminalSchemes(appSettings{Theme: "GitHub Dark", TerminalFollowTheme: true}); th.Palette != herdrInk {
		t.Error("GitHub Dark does not have herdr's ink")
	}
}

// An open terminal takes the settings at once, and older settings get defaults.
func TestTerminalFontSettingsReachOpenTerminals(t *testing.T) {
	old := normalizeSettings(appSettings{})
	if old.TerminalFont != defaultTerminalFont || old.TerminalFontSize != defaultTerminalFontSize || old.TerminalFontWeight != defaultTerminalFontWeight || old.TerminalLineHeight != 1 {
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
	pane.Feed([]byte("\x1b[2J\x1b[H\uf07b src  \uf418 main  \x1b[34mdocs\x1b[0m/ \uf015 home  \ue0b0 \uf121 code  \U000f024b folder\r\n"))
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
		if want := terminalFontFamily(family); !strings.Contains(owner.activeTerminal().font, want) {
			t.Fatalf("%s is chosen, and the terminal has %s", family, owner.activeTerminal().font)
		}
	}
}
