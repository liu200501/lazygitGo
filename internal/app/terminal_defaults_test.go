package app

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// Terminals are kept and restored until the user turns that off, which stays so.
func TestTerminalsStayByDefault(t *testing.T) {
	terminalsStayByDefault = true
	t.Cleanup(func() { terminalsStayByDefault = false })
	check := func(what string, s appSettings, keep, restore, resumeOff bool) {
		t.Helper()
		if s.KeepTerminals != keep || s.RestoreTerminals != restore || s.ResumeAgentsOff != resumeOff {
			t.Errorf("%s: keep %v, restore %v, resume off %v", what, s.KeepTerminals, s.RestoreTerminals, s.ResumeAgentsOff)
		}
	}
	dir := t.TempDir()
	check("no file", loadAppSettings(dir), true, true, false)
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(`{"theme":"Nord","resumeAgentsOff":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	old := loadAppSettings(dir)
	check("an older file", old, true, true, false)
	old.KeepTerminals, old.RestoreTerminals, old.ResumeAgentsOff = false, false, true
	if err := saveAppSettings(dir, old); err != nil {
		t.Fatal(err)
	}
	check("the user's choice", loadAppSettings(dir), false, false, true)
}

// Every shell is ended only once the question over the settings is answered.
func TestEndAllBackgroundTerminalsAsks(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	s.showTerminals()
	terminalsWait(t, tt, updated, "a kept shell", func() bool {
		target := s.terminals.target
		return target != nil && target.app.terminalSessionCount() == 1 && target.app.term.sessions[0].kept != nil
	})
	a := s.activeApp()
	running := func() int { return len(a.terminalStore().List(context.Background())) }
	ask := func() {
		t.Helper()
		a.requestEndKeptTerminals()
		terminalsWait(t, tt, updated, "the question", func() bool { return a.confirm != nil && tt.HasText("Background terminals to end: 1") })
	}
	a.openSettingsSection(settingsPageTerminal)
	redraw()
	tt.Frame()
	ask()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		time.Sleep(300 * time.Millisecond)
		saveScreenshot(t, dir, "end-all", tt)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.confirm != nil || running() != 1 {
		t.Fatalf("after Cancel %d shells run", running())
	}
	ask()
	if err := tt.Click("End all"); err != nil {
		t.Fatal(err)
	}
	keptEnding.Wait()
	if slices.ContainsFunc(s.tabs, (*tab).isTerminals) || !s.activeTab().isHome() || len(s.terminals.holders) != 0 {
		t.Fatalf("the Terminals page is still there, or Home is not in front: %d tabs", len(s.tabs))
	}
	store := s.activeApp().terminalStore()
	terminalsWait(t, tt, updated, "the shells to end", func() bool { return len(store.List(context.Background())) == 0 })
	if slices.ContainsFunc(s.tabs, (*tab).isTerminals) {
		t.Fatal("the page came back")
	}
}

// Asked for on a repository's page, that stays in front, without its terminal.
func TestEndAllBackgroundTerminalsFromARepository(t *testing.T) {
	data, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	s.showTerminals()
	kept := func(a *app) bool { return a.terminalSessionCount() == 1 && a.term.sessions[0].kept != nil }
	terminalsWait(t, tt, updated, "the page's shell", func() bool { return s.terminals.target != nil && kept(s.terminals.target.app) })
	s.showHome()
	openShellRepo(t, s, tt, updated, root)
	page := s.activeTab()
	page.app.openTerminal()
	terminalsWait(t, tt, updated, "the repository's shell", func() bool { return kept(page.app) })
	page.app.requestEndKeptTerminals()
	terminalsWait(t, tt, updated, "the question", func() bool { return page.app.confirm != nil && tt.HasText("Background terminals to end: 2") })
	if err := tt.Click("End all"); err != nil {
		t.Fatal(err)
	}
	keptEnding.Wait()
	if s.activeTab() != page || page.app.terminalSessionCount() != 0 || page.app.term.panelOpen || slices.ContainsFunc(s.tabs, (*tab).isTerminals) {
		t.Fatalf("in front: %q of %d tabs, not %q; %d terminals, panel open %v", s.activeTab().title(), len(s.tabs), page.title(), page.app.terminalSessionCount(), page.app.term.panelOpen)
	}
	if _, err := os.Stat(keptTerminalsFile(page.app.terminalStore(), root)); !os.IsNotExist(err) {
		t.Fatalf("the ended terminal would be restored: %v", err)
	}
}

// A copy in a terminal is told of without its text, and not at all once that is
// turned off.
func TestCopiesAreTold(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.pendingToasts = nil
	a.notifyTerminalCopy("a secret")
	a.notifyTerminalCopy("one\ntwo\n")
	a.notifyCopied(uiServices{}, "branch name", "main")
	if got := a.pendingToasts; len(got) != 3 || got[0].description != "8 characters" || got[1].description != "2 lines" || got[2].description != "main" {
		t.Fatalf("told %+v", got)
	}
	a.pendingToasts, a.settings.CopyToastsOff = nil, true
	a.notifyTerminalCopy("text")
	a.notifyCopied(uiServices{}, "branch name", "main")
	if len(a.pendingToasts) != 0 {
		t.Fatalf("told %+v", a.pendingToasts)
	}
}

// The terminals say what they copy.
func TestTerminalTellsOfItsCopies(t *testing.T) {
	made := newTerminal
	var options terminal.Options
	newTerminal = func(o terminal.Options) (*terminal.Terminal, error) {
		options = o
		return made(o)
	}
	t.Cleanup(func() { newTerminal = made })
	h := menuTestApp(t)
	h.app.snapshot.Root = os.TempDir()
	h.app.openTerminal()
	waitForShells(t, h, 1)
	options.OnCopy("copied text", terminal.CopySelect)
	waitLong(t, h, "the notification", func() bool { return containsText(h.texts(), "11 characters") })
}

// The Workspaces heading has the themes to choose from.
func TestTerminalsPageChoosesTheme(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.showTerminals()
	redraw()
	tt.Frame()
	if err := tt.Click("Theme"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-theme", tt)
	}
	if err := tt.Click("System"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if s.activeApp().settings.Theme != "System" {
		t.Fatalf("theme = %q", s.activeApp().settings.Theme)
	}
}

// The lists slide to the strip and back, beside the same terminals, which keep
// the panel gap from them.
func TestTerminalsPageListSlides(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.showTerminals()
	redraw()
	tt.Frame()
	st := &s.terminals
	bounds := func(label string) ui.Rect {
		t.Helper()
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("no %s in %q", label, tt.Texts())
		}
		return info.Bounds
	}
	left := func() float32 { return bounds("Terminal actions").X }
	if _, ok := tt.AccessNamed("Command log"); ok {
		t.Error("the page has a status bar")
	}
	open := left()
	if want := st.railW + cardGap()/2; open < want-1 || open > want+3 {
		t.Errorf("the terminals start at %g, want about %g", open, want)
	}
	slide := func(label string, to float32) {
		t.Helper()
		from := left()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		// The tester goes on by several frames between two looks.
		steps, last := 0, from
		for range 40 {
			tt.Frame()
			at := left()
			if (at-last)*(to-from) < -0.5 {
				t.Fatalf("%s: went back from %g to %g", label, last, at)
			}
			if at != last && at != to {
				steps++
			}
			last = at
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" && steps == 2 {
				saveScreenshot(t, dir, "slide-"+label, tt)
			}
			tt.Advance(8 * time.Millisecond)
		}
		redraw()
		tt.Frame()
		if at := left(); steps < 3 || at < to-1 || at > to+1 {
			t.Fatalf("%s: %d steps to %g, want %g", label, steps, at, to)
		}
	}
	width := st.railW
	slide("Collapse the list", open-width+terminalsStripWidth)
	if !st.railCollapsed || st.railW != width {
		t.Fatalf("folded %v, the width is %g", st.railCollapsed, st.railW)
	}
	slide("Expand the list", open)
	if st.railCollapsed || st.railW != width || panesSliding() != 0 {
		t.Fatalf("folded %v, width %g, %d slide", st.railCollapsed, st.railW, panesSliding())
	}
}

// The close button of the Terminals page says what becomes of the shells.
func TestCloseHintOfTheTerminalsPage(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	if got := s.closeTabHint(s.activeTab()); got != "Close tab" {
		t.Errorf("another tab says %q", got)
	}
	s.showTerminals()
	for keep, want := range map[bool]string{true: "also after you quit", false: "until you quit"} {
		s.currentSettings().KeepTerminals = keep
		if got := s.closeTabHint(s.activeTab()); !strings.Contains(got, want) && (termhost.Supported || !keep) {
			t.Errorf("keeping %v: %q", keep, got)
		}
	}
}

// The Home image, read by the page itself, shows through a see-through terminal
// without being turned on for the open repositories, which do not show it.
func TestHomeImageShowsThroughTheTerminals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	t.Cleanup(func() { currentPicture.Store(nil); forgetHomePicture() })
	s.showTerminals()
	terminalsWait(t, tt, updated, "the shell", func() bool {
		target := s.terminals.target
		return target != nil && target.app.terminalSessionCount() == 1 && target.app.term.sessions[0].pane != nil
	})
	a := s.activeApp()
	ground := func() color.Color {
		redraw()
		tt.Frame()
		at := paneMiddle(t, tt, s.terminals.target.app.term.sessions[0].id)
		return tt.Image().At(int(at.X), int(at.Y))
	}
	a.settings.TerminalTransparency = 0
	a.settingsChanged()
	plain := ground()
	a.settings.HomeBackgroundPath, a.settings.HomeBackgroundOpacity = path, 0.36
	a.settingsChanged()
	terminalsWait(t, tt, updated, "the image to be read", func() bool { return a.homePicture() != nil })
	if ground() != plain || currentPicture.Load() != nil {
		t.Fatal("the image shows behind opaque terminals")
	}
	a.settings.TerminalTransparency = 1
	a.settingsChanged()
	terminalsWait(t, tt, updated, "the image behind the terminal", func() bool { return ground() != plain })
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-wallpaper", tt)
	}
	page := s.activeTab()
	other := s.tabs[0]
	s.activateTab(other)
	redraw()
	tt.Frame()
	if other == page || currentPicture.Load() != nil {
		t.Fatal("the image follows to another page")
	}
	s.activateTab(page)
	if currentPicture.Load() == nil {
		t.Fatal("the image is not back at once")
	}
}

// Terminals follow the theme, let the background through and copy what is
// selected from the start, also for settings saved before that. One that was
// turned off stays off. A right click opens the menu until it is told to paste.
func TestTerminalMouseAndThemeAreOnByDefault(t *testing.T) {
	check := func(what string, s appSettings, want bool) {
		t.Helper()
		if (s.TerminalTransparency == 1) != want {
			t.Errorf("%s: transparency %v", what, s.TerminalTransparency)
		}
		if s.TerminalFollowTheme != want || s.TerminalCopyOnSelect != want || s.TerminalRightClickPaste {
			t.Errorf("%s: theme %v, copy %v, paste %v", what, s.TerminalFollowTheme, s.TerminalCopyOnSelect, s.TerminalRightClickPaste)
		}
	}
	check("new", defaultSettings(), true)
	dir := t.TempDir()
	if err := os.WriteFile(settingsStorePath(dir), []byte(`{"theme":"Nord"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old := loadAppSettings(dir)
	check("from before", old, true)
	if old.CardUsageHidden || old.CopyToastsOff || old.AgentSoundsOff {
		t.Error("the readout, the copy notice or the sounds are off")
	}
	if old.AgentSoundsWatched || defaultSettings().AgentSoundsWatched {
		t.Error("agents sound also while they are watched")
	}
	old.TerminalFollowTheme, old.TerminalCopyOnSelect = false, false
	old.TerminalTransparency = 0
	if err := saveAppSettings(dir, old); err != nil {
		t.Fatal(err)
	}
	check("turned off", loadAppSettings(dir), false)
	old.TerminalRightClickPaste = true
	if err := saveAppSettings(dir, old); err != nil {
		t.Fatal(err)
	}
	if !loadAppSettings(dir).TerminalRightClickPaste {
		t.Error("pasting with a right click was turned on, and is off again")
	}
}
