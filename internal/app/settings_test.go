package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The settings dialog carries the switch that turns every shortcut off, and
// with it on a key pressed by mistake does nothing: no discard question, no
// staging, no section change.
func TestSettingsDisableShortcutsSwitchesEveryKeyOff(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Behavior settings"); err != nil {
		t.Fatalf("open Behavior settings: %v", err)
	}
	h.refresh()
	if !slices.Contains(h.texts(), "Enable keyboard shortcuts") {
		t.Fatalf("the settings do not offer the switch: %q", h.texts())
	}
	scrollSettingIntoView(t, h.tester, h.refresh, "Enable keyboard shortcuts")
	if err := h.tester.Click("Enable keyboard shortcuts"); err != nil {
		t.Fatalf("click the disable switch: %v", err)
	}
	h.refresh()
	if !h.app.settings.DisableShortcuts {
		t.Fatal("the switch did not reach the settings")
	}
	if err := h.tester.Click("Done"); err != nil {
		t.Fatalf("close the settings: %v", err)
	}
	h.refresh()
	h.settle(t)

	before := len(calls.all())
	h.tester.Key(0, ui.KeyD)
	h.refresh()
	if h.app.confirm != nil {
		t.Fatal("D still opened the discard question")
	}
	h.tester.Key(0, ui.KeySpace)
	h.refresh()
	h.settle(t)
	if got := len(calls.all()); got != before {
		t.Fatalf("keys still reached the session with shortcuts off: %q", calls.all())
	}
	if h.app.workspaceTab != sectionChanges {
		t.Fatalf("a key switched the section with shortcuts off: tab=%v", h.app.workspaceTab)
	}
}

// Re-enabling shortcuts in Settings makes ? useful immediately: it leaves the
// preferences dialog and shows help for the workspace page underneath it.
func TestQuestionMarkWorksAfterReenablingShortcutsInSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Behavior settings"); err != nil {
		t.Fatalf("open Behavior settings: %v", err)
	}
	h.refresh()
	for i := 0; i < 2; i++ {
		scrollSettingIntoView(t, h.tester, h.refresh, "Enable keyboard shortcuts")
		if err := h.tester.Click("Enable keyboard shortcuts"); err != nil {
			t.Fatalf("toggle the shortcut switch: %v", err)
		}
		h.refresh()
	}
	if h.app.settings.DisableShortcuts {
		t.Fatal("the second toggle did not re-enable shortcuts")
	}

	h.tester.Key(ui.Shift, ui.KeySlash)
	h.refresh()
	if h.app.settingsUI.open || !h.app.keybindingsOpen || !h.app.keybindingsCurrentOnly {
		t.Fatalf("? did not leave Settings and open current-page help; settings=%v help=%v current=%v",
			h.app.settingsUI.open, h.app.keybindingsOpen, h.app.keybindingsCurrentOnly)
	}
}

func TestFontChoicesListEveryAvailableFamily(t *testing.T) {
	system := ui.FontFamilies()
	choices := fontChoices("")
	if len(system) == 0 {
		t.Skip("the headless text stack exposes no system font families")
	}
	if choices[0] != "System" {
		t.Fatalf("System must be the first choice: %q", choices)
	}
	for _, family := range system {
		if !slices.Contains(choices, family.Name) {
			t.Errorf("font choices omit available family %q", family.Name)
		}
	}
}

func TestFontChoicesPreserveSelectedUnavailableFamily(t *testing.T) {
	families := []ui.FontFamily{{Name: "DejaVu Sans"}, {Name: "Noto Sans"}}
	got := fontChoicesFrom(families, "Uninstalled Local Font")
	want := []string{"System", "DejaVu Sans", "Noto Sans", "Uninstalled Local Font"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("font choices = %q, want %q", got, want)
	}
	if got := fontChoicesFrom(families, "System"); !reflect.DeepEqual(got, []string{"System", "DejaVu Sans", "Noto Sans"}) {
		t.Fatalf("System was duplicated or local family omitted: %q", got)
	}
}

func TestFontChoicesSortRegisteredAndSystemFamilies(t *testing.T) {
	got := fontChoicesFrom([]ui.FontFamily{{Name: "zeta"}, {Name: "Alpha"}, {Name: "beta"}}, "")
	if !reflect.DeepEqual(got, []string{"System", "Alpha", "beta", "zeta"}) {
		t.Fatalf("font choices are not sorted case-insensitively: %q", got)
	}
}

func TestSettingsSearchableFontsChooseIndependently(t *testing.T) {
	families := ui.FontFamilies()
	if len(families) == 0 {
		t.Skip("the headless text stack exposes no system font families")
	}
	// The app's own fonts come first; the menu sorts them among the system's.
	system := slices.IndexFunc(families, func(f ui.FontFamily) bool { return !f.Registered })
	if system < 0 {
		t.Skip("the headless text stack exposes no system font families")
	}
	want := families[system].Name
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Text & fonts settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	// The interface picker still supports browsing and choosing with a click.
	if err := h.tester.Click("Search interface fonts"); err != nil {
		t.Fatalf("open interface font choices: %v", err)
	}
	h.refresh()
	if !h.tester.HasText(want) {
		t.Fatalf("font menu does not offer system family %q: %q", want, h.texts())
	}
	if err := h.tester.Click(want); err != nil {
		t.Fatalf("choose system family %q: %v", want, err)
	}
	h.refresh()
	if h.app.settings.Font != want || h.app.settings.BufferFont != "System" {
		t.Fatalf("interface choice changed the wrong settings: %+v", h.app.settings)
	}

	// Typing replaces the selected text and filters the buffer families;
	// Enter takes the keyboard-highlighted match without any scrolling.
	h.app.typographyTabSignal().Set(typographyTabCode)
	h.refresh()
	if err := h.tester.Click("Search buffer fonts"); err != nil {
		t.Fatalf("focus buffer font search: %v", err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type(want)
	h.refresh()
	if err := h.tester.Click(want); err != nil {
		// A click is also a valid choice in the filtered list, and avoids an
		// exact full-family match leaving no highlighted suggestion for Enter.
		t.Fatalf("choose filtered buffer family %q: %v", want, err)
	}
	h.refresh()
	if h.app.settings.BufferFont != want || h.app.settings.Font != want {
		t.Fatalf("buffer search did not preserve both independent choices: %+v", h.app.settings)
	}
}

func TestSettingsBufferFontKeyboardSelection(t *testing.T) {
	families := ui.FontFamilies()
	if len(families) == 0 {
		t.Skip("the headless text stack exposes no system font families")
	}
	want := families[0].Name
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Text & fonts settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.typographyTabSignal().Set(typographyTabCode)
	h.refresh()
	if err := h.tester.Click("Search buffer fonts"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type(want)
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if h.app.settings.BufferFont != want {
		t.Fatalf("typing %q and Enter selected %q, want %q", want, h.app.settings.BufferFont, want)
	}
	if h.app.settings.Font != "System" {
		t.Fatalf("buffer keyboard selection changed the interface font to %q", h.app.settings.Font)
	}
}

func TestSettingsBufferTypographyControlsAreIndependent(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Text & fonts settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.typographyTabSignal().Set(typographyTabCode)
	h.refresh()
	uiFontSize := h.app.settings.FontSize
	stepUp := func(label string) {
		t.Helper()
		bounds, found := h.tester.Find(label)
		if !found {
			t.Fatalf("no number input named %q", label)
		}
		// The dialog's page ends above its footer; bounds are not clipped to it.
		if bounds.W <= 0 || bounds.H <= 0 || bounds.Y+bounds.H > 640 {
			h.tester.Scroll(ui.Point{X: 700, Y: 400}, 0, 240)
			h.refresh()
			bounds, found = h.tester.Find(label)
			if !found || bounds.W <= 0 || bounds.H <= 0 {
				t.Fatalf("number input %q is not visible after scrolling", label)
			}
		}
		h.tester.ClickAt(ui.Point{X: bounds.X + 20, Y: bounds.Y + bounds.H/2})
		h.tester.Key(0, ui.KeyUp)
		h.refresh()
	}
	stepUp("Buffer font size settings")
	if h.app.settings.BufferFontSize != defaultBufferFontSize+1 || h.app.settings.FontSize != uiFontSize {
		t.Fatalf("buffer size step changed the wrong settings: buffer %v, interface %v",
			h.app.settings.BufferFontSize, h.app.settings.FontSize)
	}
	stepUp("Buffer line spacing settings")
	if h.app.settings.BufferLineHeight != defaultBufferLineHeight+0.1 {
		t.Fatalf("buffer line spacing = %v, want %v", h.app.settings.BufferLineHeight, defaultBufferLineHeight+0.1)
	}

	bounds, found := h.tester.Find("Buffer font size settings")
	if !found {
		t.Fatal("buffer font size input disappeared")
	}
	h.tester.ClickAt(ui.Point{X: bounds.X + 20, Y: bounds.Y + bounds.H/2})
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type("16")
	h.refresh()
	if h.app.settings.BufferFontSize != 16 || h.app.settings.FontSize != uiFontSize {
		t.Fatalf("typed buffer size = %v, interface size = %v", h.app.settings.BufferFontSize, h.app.settings.FontSize)
	}
}

func TestBufferFontUpdatesCodeViewsWithoutChangingTheInterface(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	a.settings.Font = "Interface Sans"
	a.settings.FontSize = 17
	a.settings.Spacing = 8
	a.settings.BufferFont = "Buffer Mono"
	a.settings.BufferFontSize = 15
	a.settings.DiffFontSize = 13
	a.settings.DiffFont = "Buffer Mono"
	a.settings.DiffLineHeight = 1.8
	a.settings.BufferLineHeight = 1.8
	a.settings.ListRowHeight = 32
	a.settings.AvatarSize = 20
	a.diffState = &editor.DiffState{}
	a.fileEditState = &editor.State{}
	a.conflictView = &editor.State{}
	a.conflictStageViews[1] = &editor.State{}
	a.blameState = &editor.State{}
	a.conflictSides = newConflictSides(repository.File{Path: "code.go"}, "package main\n")
	a.conflictSides.viewState()

	a.applyBufferFonts()
	states := map[string]*editor.State{
		"file editor":    a.fileEditState,
		"conflict":       a.conflictView,
		"conflict stage": a.conflictStageViews[1],
		"conflict side":  a.conflictSides.view,
		"blame":          a.blameState,
	}
	for name, state := range states {
		if state.Font.Family != "Buffer Mono" || state.Font.Size != 15 || state.LineHeight != 1.8 {
			t.Errorf("%s typography = font %+v, line height %v; want Buffer Mono at 15 and 1.8", name, state.Font, state.LineHeight)
		}
	}
	if a.diffState.Font.Family != "Buffer Mono" || a.diffState.Font.Size != 13 || a.diffState.LineHeight != 1.8 {
		t.Errorf("diff typography = font %+v, line height %v; want Buffer Mono at 13 and 1.8", a.diffState.Font, a.diffState.LineHeight)
	}
	theme := themeForSettings(a.settings, false)
	if theme.Font != "Interface Sans" || theme.FontSize != 17 || theme.Spacing != 8 {
		t.Errorf("buffer typography changed interface theme: %+v", theme)
	}

	a.settings.BufferFont = "System"
	a.settings.DiffFont = "System"
	a.applyBufferFonts()
	if a.diffState.Font.Family != "" || a.fileEditState.Font.Family != "" {
		t.Fatal("System must restore MyGo's default monospaced buffer family")
	}
}

func TestSettingsStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := appSettings{
		FlitIndexingDefaultOn:       true,
		Theme:                       "Dracula",
		Accent:                      "Teal",
		FontSize:                    16,
		Font:                        "Menlo",
		BufferFont:                  "JetBrains Mono",
		BufferFontSize:              15,
		DiffFontSize:                13,
		DiffFont:                    "Fira Code",
		BufferFontWeight:            500,
		DiffFontWeight:              300,
		DiffLineHeight:              1.4,
		TerminalFont:                "Consolas",
		TerminalFontSize:            17,
		TerminalFontWeight:          300,
		TerminalLineHeight:          1.2,
		BufferLineHeight:            1.8,
		ListRowHeight:               32,
		AvatarSize:                  20,
		Spacing:                     5,
		Radius:                      3,
		DiffSplit:                   true,
		DiffWrap:                    true,
		DiffWrapConfigured:          true,
		ResumeOnByDefault:           true,
		PullAtOnceByDefault:         true,
		IgnoreUntracked:             true,
		ConflictActionStyle:         conflictActionStyleIconsLabels,
		DisableShortcuts:            true,
		DisableShortcutToasts:       true,
		ShortcutToastsConfigured:    true,
		AutoFetchConfigured:         true,
		AutoSaveConfigured:          true,
		AutoSaveDelay:               7,
		Language:                    "zh-Hans",
		EditorCommand:               "zed {{filename}}",
		EditorPreferencesConfigured: true,
		EditorLineNumbers:           "off",
		EditorWhitespace:            "none",
		ExternalEditors:             []editorPreset{{Name: "Fleet", Command: "fleet {{filename}}"}},
		SearchExcludedDirectories:   []string{"generated", "node_modules"},
		LanguageServers: map[string]languageServerSettings{
			"go": {Path: "/tools/gopls", Arguments: []string{"-remote=auto"}},
		},
		HomeBackgroundPath:         "/Pictures/home.png",
		HomeBackgroundDisabled:     true,
		HomeBackgroundOpacity:      0.42,
		HomePanelOpacity:           1,
		HomePanelOpacityConfigured: true,
		VisibleSections:            []string{"changes", "graph"},
		SectionOrder:               normalizeSectionOrder([]string{"graph", "changes"}),
		OverviewStartConfigured:    true,
		OverviewPlacementMigrated:  true,
		TerminalDock:               terminalDockRight,
		HiddenHeaderActions:        []string{"pull", "theme"},
		HiddenStatusActions:        []string{"activity", "command-log"},
		CountSections:              []string{},

		PullRequestsPlacementMigrated: true,
		ActionsPlacementMigrated:      true,
		ReleasesPlacementMigrated:     true,
		TerminalPageMigrated:          true,
		TerminalTextMigrated:          true,
		IssuesPageMigrated:            true,
		JournalPageMigrated:           true,
		IssuesPlacementMigrated:       true,
		ResourceUsageHiddenOnce:       true,
		RemoteWebURLs: map[string]map[string]string{
			filepath.FromSlash("/work/project"): {"origin": "https://example.com/team/project"},
		},
	}
	if err := saveAppSettings(dir, want); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := loadAppSettings(dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the settings: want %+v, got %+v", want, got)
	}
	if !filepath.IsAbs(settingsStorePath(dir)) {
		t.Fatalf("settings path is not absolute: %q", settingsStorePath(dir))
	}
}

func TestDiffWrapDefaultsOnAndPreservesAnExplicitOffChoice(t *testing.T) {
	fresh := defaultSettings()
	if !fresh.DiffSplit {
		t.Fatal("fresh diffs are not side by side")
	}
	if !fresh.DiffWrap || !fresh.DiffWrapConfigured {
		t.Fatalf("fresh diff wrapping = %v, configured=%v; want enabled", fresh.DiffWrap, fresh.DiffWrapConfigured)
	}
	legacy := normalizeSettings(appSettings{})
	if !legacy.DiffWrap || !legacy.DiffWrapConfigured {
		t.Fatalf("legacy diff wrapping = %v, configured=%v; want migrated on", legacy.DiffWrap, legacy.DiffWrapConfigured)
	}

	dir := t.TempDir()
	fresh.DiffWrap = false
	if err := saveAppSettings(dir, fresh); err != nil {
		t.Fatal(err)
	}
	loaded := loadAppSettings(dir)
	if loaded.DiffWrap || !loaded.DiffWrapConfigured {
		t.Fatalf("explicit off choice loaded as wrap=%v configured=%v", loaded.DiffWrap, loaded.DiffWrapConfigured)
	}
}

// A choice that was saved stays; a file that does not hold it has the default.
func TestDiffsAreSideBySideUnlessTurnedOff(t *testing.T) {
	dir := t.TempDir()
	for content, want := range map[string]bool{`{"diffSplit":false}`: false, `{"diffSplit":true}`: true, `{"theme":"Nord"}`: true} {
		if err := os.WriteFile(settingsStorePath(dir), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := loadAppSettings(dir).DiffSplit; got != want {
			t.Errorf("%s: %v", content, got)
		}
	}
}

func TestSettingsSearchExclusionsDefaultNormalizeAndPersistEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(settingsStorePath(dir), []byte(`{"theme":"Tokyo Night"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := loadAppSettings(dir)
	if !slices.Contains(legacy.SearchExcludedDirectories, "node_modules") ||
		slices.Contains(legacy.SearchExcludedDirectories, "vendor") {
		t.Fatalf("legacy exclusions = %v, want common generated folders but not vendor", legacy.SearchExcludedDirectories)
	}

	custom := defaultSettings()
	custom.SearchExcludedDirectories = []string{" generated ", "", ".", "..", "nested/path", "node_modules", "generated", ".nx"}
	custom = normalizeSettings(custom)
	if got, want := custom.SearchExcludedDirectories, []string{".nx", "generated", "nested/path", "node_modules"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized exclusions = %v, want %v", got, want)
	}

	custom.SearchExcludedDirectories = []string{}
	if err := saveAppSettings(dir, custom); err != nil {
		t.Fatal(err)
	}
	loaded := loadAppSettings(dir)
	if loaded.SearchExcludedDirectories == nil || len(loaded.SearchExcludedDirectories) != 0 {
		t.Fatalf("saved empty exclusions became %v, want a persistent empty list", loaded.SearchExcludedDirectories)
	}
	data, err := os.ReadFile(settingsStorePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Split(string(data), "\n"), `  "searchExcludedDirectories": [],`) {
		t.Fatalf("settings did not serialize an explicit empty list:\n%s", data)
	}
}

func TestSettingsStoreToleratesMissingAndDamagedFiles(t *testing.T) {
	dir := t.TempDir()
	missing := loadAppSettings(dir)
	if missing.Theme != defaultTheme || missing.Font != "System" || missing.BufferFont != "System" ||
		missing.BufferFontSize != defaultBufferFontSize || missing.DiffFontSize != defaultBufferFontSize || missing.BufferLineHeight != defaultBufferLineHeight {
		t.Fatalf("a missing file must give the defaults, got %+v", missing)
	}
	if err := os.WriteFile(settingsStorePath(dir), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	damaged := loadAppSettings(dir)
	if !reflect.DeepEqual(damaged, defaultSettings()) {
		t.Fatalf("a damaged file must give the defaults, got %+v", damaged)
	}
	if err := saveAppSettings("", defaultSettings()); err != nil {
		t.Fatalf("saving without a directory: %v", err)
	}
}

func TestTerminalDockDefaultsNormalizeAndPersist(t *testing.T) {
	if got := defaultSettings().TerminalDock; got != terminalDockBottom {
		t.Fatalf("default terminal dock = %q, want bottom", got)
	}
	if got := normalizeSettings(appSettings{TerminalDock: "floating"}).TerminalDock; got != terminalDockBottom {
		t.Fatalf("unknown terminal dock normalized to %q, want bottom", got)
	}
	a := newApp(fakeOpener{})
	a.settings.TerminalDock = terminalDockRight
	if got := a.terminalDock(); got != terminalDockRight {
		t.Fatalf("an unused dock did not follow the default: %q", got)
	}
	a.setTerminalDock(terminalDockLeft)
	a.settings.TerminalDock = terminalDockTop
	if got := a.terminalDock(); got != terminalDockLeft {
		t.Fatalf("changing the default moved a live dock to %q", got)
	}
}

// clickScrolledIntoView scrolls the settings page down until the control takes
// a click. How far that is depends on the fonts of the system running the test.
func clickScrolledIntoView(h *harness, label string) error {
	err := h.tester.Click(label)
	for range 40 {
		if err == nil {
			break
		}
		h.tester.Scroll(ui.Point{X: 700, Y: 300}, 0, 60)
		h.refresh()
		err = h.tester.Click(label)
	}
	return err
}

func TestSettingsChooseDefaultTerminalDockWithoutRelocatingExistingSessions(t *testing.T) {
	h := menuTestApp(t)
	// A live session is enough to make the current dock independent of the
	// default; it stays hidden, so no shell needs to be started for this test.
	h.app.term.sessions = []terminalSessionState{{id: 1}}
	h.app.pathUserData = t.TempDir()
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Terminal settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := clickScrolledIntoView(h, "Default terminal position: Right"); err != nil {
		t.Fatalf("choose the right-side default: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if h.app.settings.TerminalDock != terminalDockRight || h.app.terminalDock() != terminalDockBottom {
		t.Fatalf("default change relocated the existing dock: settings=%q live=%q",
			h.app.settings.TerminalDock, h.app.terminalDock())
	}
	if got := loadAppSettings(h.app.pathUserData).TerminalDock; got != terminalDockRight {
		t.Fatalf("persisted terminal dock = %q, want right", got)
	}
}

func TestNormalizeSettingsRejectsUnknownValues(t *testing.T) {
	got := normalizeSettings(appSettings{
		Theme:            "Not a theme",
		FontSize:         200,
		Font:             " ",
		BufferFont:       " ",
		BufferFontSize:   200,
		BufferLineHeight: 0.1,
		Spacing:          50,
		Radius:           -3,
	})
	want := defaultSettings()
	// What a file leaves out is told from what it turns off as it is read.
	want.DiffSplit, want.TerminalFollowTheme, want.TerminalCopyOnSelect, want.TerminalTransparency = false, false, false, 0
	want.SquareCorners, want.Bevel, want.ButtonBorders, want.Shadows = "", "", "", ""
	// This struct models a legacy file: other invalid values reset to fresh
	// defaults, and the one-time Overview migration lands it on Overview.
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invalid settings were not normalized: want %+v, got %+v", want, got)
	}
}

func TestHomeBackgroundOpacityDefaultsAndNormalization(t *testing.T) {
	if got := defaultSettings().HomeBackgroundOpacity; got != defaultHomeBackgroundOpacity {
		t.Fatalf("default opacity = %v, want %v", got, defaultHomeBackgroundOpacity)
	}
	for _, invalid := range []float64{0, -0.1, 0.01, 1.1, math.NaN(), math.Inf(1)} {
		if got := normalizeHomeBackgroundOpacity(invalid); got != defaultHomeBackgroundOpacity {
			t.Errorf("opacity %v normalized to %v, want the default", invalid, got)
		}
	}
	for _, valid := range []float64{0.05, 0.24, 0.6, 1} {
		if got := normalizeHomeBackgroundOpacity(valid); got != valid {
			t.Errorf("valid opacity %v normalized to %v", valid, got)
		}
	}
}

func TestThemeCatalogAppliesMetricsAndFollowsSystem(t *testing.T) {
	system := appSettings{Theme: "System"}
	if !themeForSettings(system, true).Dark {
		t.Fatal("System did not follow a dark desktop")
	}
	if themeForSettings(system, false).Dark {
		t.Fatal("System did not follow a light desktop")
	}
	for _, name := range themeNames {
		t.Run(name, func(t *testing.T) {
			theme := themeForSettings(appSettings{
				Theme:    name,
				FontSize: 15,
				Font:     "Menlo",
				Spacing:  5,
				Radius:   4,
			}, true)
			if theme == nil {
				t.Fatal("no theme built")
			}
			if theme.FontSize != 15 || theme.Spacing != 5 || theme.Radius != 4 {
				t.Fatalf("metrics not applied: %+v", theme)
			}
			if theme.Font != "Menlo" {
				t.Fatalf("font not applied: %q", theme.Font)
			}
		})
	}
	if !themeForSettings(appSettings{Theme: "Dracula"}, false).Dark {
		t.Fatal("a dark palette is not dark")
	}
	if themeForSettings(appSettings{Theme: "GitHub Light"}, true).Dark {
		t.Fatal("a light palette is dark")
	}
}

func TestPopularThemeAdditionsAreCatalogued(t *testing.T) {
	dark := []string{
		"Catppuccin Frappé", "Catppuccin Macchiato",
		"Rosé Pine", "Ayu Mirage", "Dark Modern", "Tokyo Night Storm",
	}
	for _, name := range dark {
		if !slices.Contains(themeNames, name) {
			t.Errorf("the theme menu is missing %q", name)
			continue
		}
		if theme := themeForSettings(appSettings{Theme: name}, false); !theme.Dark {
			t.Errorf("%s was not built as a dark palette", name)
		}
	}
	if !slices.Contains(themeNames, "Tokyo Night Light") || themeForSettings(appSettings{Theme: "Tokyo Night Light"}, true).Dark {
		t.Fatal("Tokyo Night Light is missing or was not built as a light palette")
	}
}

func TestThemeCatalogListsLightThenDark(t *testing.T) {
	if len(themeNames) == 0 || themeNames[0] != "System" {
		t.Fatalf("System must stay first in the theme list: %q", themeNames)
	}
	if len(themeNames) != len(themeChoices) {
		t.Fatalf("theme list has %d entries but the catalog has %d", len(themeNames), len(themeChoices))
	}
	seen := make(map[string]bool, len(themeNames))
	dark := false
	for _, name := range themeNames[1:] {
		if seen[name] {
			t.Errorf("duplicate theme %q", name)
		}
		seen[name] = true
		choice, ok := themeChoices[name]
		if !ok {
			t.Errorf("theme %q has no palette", name)
			continue
		}
		isDark := choice.build().Dark
		if dark && !isDark {
			t.Errorf("light theme %q comes after a dark one", name)
		}
		dark = dark || isDark
	}
	// A family keeps its variants side by side.
	for _, family := range [][]string{
		{"Catppuccin Mocha", "Catppuccin Macchiato", "Catppuccin Frappé"},
		{"Tokyo Night", "Tokyo Night Storm"},
		{"Fleeting Dark", "Fleeting Night"},
	} {
		first := slices.Index(themeNames, family[0])
		for k, name := range family {
			if first < 0 || slices.Index(themeNames, name) != first+k {
				t.Errorf("%q is not next to the rest of its family %q", name, family)
			}
		}
	}
}

func TestHighContrastMatchesVSCodeColorRoles(t *testing.T) {
	theme := themeForSettings(appSettings{Theme: "High Contrast"}, false)
	for name, check := range map[string]struct {
		got, want s.Color
	}{
		"background": {theme.Background, s.Hex("#000000")},
		"surface":    {theme.Surface, s.Hex("#000000")},
		"text":       {theme.Text, s.Hex("#ffffff")},
		"border":     {theme.Border, s.Hex("#6fc3df")},
		"accent":     {theme.Accent, s.Hex("#7fb4d6")},
		"focus":      {theme.Focus, s.RGBA(111, 195, 223, 1)},
	} {
		if check.got != check.want {
			t.Errorf("%s = %v, want VS Code High Contrast %v", name, check.got, check.want)
		}
	}
	if !theme.Dark {
		t.Fatal("High Contrast was not built as a dark palette")
	}
	for name, foreground := range map[string]s.Color{
		"text": theme.Text, "muted text": theme.TextMuted, "border": theme.Border,
	} {
		if ratio := colorContrastRatio(foreground, theme.Background); ratio < 7 {
			t.Errorf("%s has only %.2f:1 contrast against black", name, ratio)
		}
	}
}

func TestHighContrastLightMatchesVSCodeColorRoles(t *testing.T) {
	theme := themeForSettings(appSettings{Theme: "High Contrast Light"}, true)
	for name, check := range map[string]struct {
		got, want s.Color
	}{
		"background": {theme.Background, s.Hex("#ffffff")},
		"surface":    {theme.Surface, s.Hex("#ffffff")},
		"text":       {theme.Text, s.Hex("#292929")},
		"border":     {theme.Border, s.Hex("#0f4a85")},
		"accent":     {theme.Accent, s.Hex("#3f6f9f")},
		"focus":      {theme.Focus, s.RGBA(0, 107, 189, 1)},
	} {
		if check.got != check.want {
			t.Errorf("%s = %v, want VS Code Light High Contrast %v", name, check.got, check.want)
		}
	}
	if theme.Dark {
		t.Fatal("High Contrast Light was not built as a light palette")
	}
	for name, foreground := range map[string]s.Color{
		"text": theme.Text, "muted text": theme.TextMuted, "border": theme.Border,
	} {
		if ratio := colorContrastRatio(foreground, theme.Background); ratio < 7 {
			t.Errorf("%s has only %.2f:1 contrast against white", name, ratio)
		}
	}
}

func TestLightThemesAreReadable(t *testing.T) {
	for _, name := range []string{"Tokyo Night Light", "Typewriter"} {
		if !slices.Contains(themeNames, name) {
			t.Errorf("the theme menu is missing %s", name)
			continue
		}
		theme := themeForSettings(appSettings{Theme: name}, true)
		if theme.Dark {
			t.Errorf("%s was not built as a light palette", name)
		}
		for what, pair := range map[string][2]s.Color{
			"text":        {theme.Text, theme.Background},
			"muted text":  {theme.TextMuted, theme.Background},
			"surface":     {theme.Text, theme.Surface},
			"accent text": {theme.AccentText, theme.Accent},
			"accent":      {theme.Accent, theme.Background},
		} {
			// Accents are icons and borders, which need 3:1; text needs 4.5:1.
			minimum := 4.5
			if what == "accent" {
				minimum = 3
			}
			if ratio := colorContrastRatio(pair[0], pair[1]); ratio < minimum {
				t.Errorf("%s %s has only %.2f:1 contrast", name, what, ratio)
			}
		}
	}
}

func TestRetiredLightThemesMigrateToASuccessor(t *testing.T) {
	for old, want := range retiredLightThemes {
		if got := normalizeSettings(appSettings{Theme: old}).Theme; got != want {
			t.Errorf("%s migrated to %q, want %q", old, got, want)
		}
		if _, ok := themeChoices[want]; !ok {
			t.Errorf("%s names a missing successor %q", old, want)
		}
	}
}

func colorRelativeLuminance(color s.Color) float64 {
	channel := func(value uint8) float64 {
		srgb := float64(value) / 255
		if srgb <= 0.04045 {
			return srgb / 12.92
		}
		return math.Pow((srgb+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(color.R) + 0.7152*channel(color.G) + 0.0722*channel(color.B)
}

func colorContrastRatio(first, second s.Color) float64 {
	lighter := colorRelativeLuminance(first)
	darker := colorRelativeLuminance(second)
	if lighter < darker {
		lighter, darker = darker, lighter
	}
	return (lighter + 0.05) / (darker + 0.05)
}

// The header's sun or moon opens the theme list rather than flipping the
// appearance by itself: a theme is one pick from the whole catalog.
func TestThemeButtonOpensTheThemeList(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings = defaultSettings()
	a.settings.Theme = "GitHub Light"
	tt := ui.NewTester(a.view, 960, 640)
	t.Cleanup(tt.Close)
	tt.SetDark(false)
	redraw()
	tt.Frame()

	if err := tt.Click("Theme"); err != nil {
		t.Fatalf("click the theme icon: %v", err)
	}
	redraw()
	tt.Frame()
	// The catalog is grouped: System sits on top, and the palettes are in the
	// Light and Dark submenus.
	for _, want := range []string{"System", "Light themes", "Dark themes"} {
		if !tt.HasText(want) {
			t.Fatalf("the theme list is missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("Light themes"); err != nil {
		t.Fatalf("open the light themes: %v", err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Tokyo Night Light") {
		t.Fatalf("the light themes are missing Tokyo Night Light: %v", tt.Texts())
	}
	if err := tt.Click("Dark themes"); err != nil {
		t.Fatalf("open the dark themes: %v", err)
	}
	redraw()
	tt.Frame()
	for _, want := range []string{"Dracula", "Catppuccin Mocha"} {
		if !tt.HasText(want) {
			t.Fatalf("the dark themes are missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("Dracula"); err != nil {
		t.Fatalf("choose Dracula: %v", err)
	}
	redraw()
	tt.Frame()
	if a.settings.Theme != "Dracula" {
		t.Fatalf("the theme list chose %q, want Dracula", a.settings.Theme)
	}
}

// The workspace header keeps the theme on the bar: appearance is a repository
// tool in daily use, unlike settings and the shortcut list.
func TestHeaderBarChoosesATheme(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.Theme = "GitHub Light"
	h.refresh()

	if err := h.tester.Click("Theme"); err != nil {
		t.Fatalf("open the theme list: %v", err)
	}
	h.refresh()
	if err := h.tester.Click("Dark themes"); err != nil {
		t.Fatalf("open the dark themes: %v", err)
	}
	h.refresh()
	if err := h.tester.Click("Dracula"); err != nil {
		t.Fatalf("choose Dracula: %v", err)
	}
	h.refresh()
	if h.app.settings.Theme != "Dracula" {
		t.Fatalf("the header chose %q, want Dracula", h.app.settings.Theme)
	}
}

func TestSettingsLoadAppliesTheToggles(t *testing.T) {
	dir := t.TempDir()
	if err := saveAppSettings(dir, appSettings{
		Theme:              "Gruvbox Dark",
		FontSize:           15,
		Font:               "System",
		Spacing:            4,
		Radius:             6,
		DiffSplit:          true,
		DiffWrap:           true,
		DiffWrapConfigured: true,
		IgnoreUntracked:    true,
	}); err != nil {
		t.Fatal(err)
	}
	a := newApp(fakeOpener{})
	a.pathUserData = dir
	a.loadSettings()
	if a.settings.Theme != "Gruvbox Dark" || !a.diffSplit || !a.diffWrap || !a.ignoreUntracked {
		t.Fatalf("stored settings not applied: %+v diff=%v wrap=%v untracked=%v",
			a.settings, a.diffSplit, a.diffWrap, a.ignoreUntracked)
	}
}

// The dialog is as high as the window lets it, and shows its whole list of
// pages without scrolling once there is room.
func TestSettingsModalFollowsTheWindowHeight(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettings()
	var before float32
	for _, height := range []float32{560, 800, 960, 1080, 1600} {
		h.tester.Resize(1280, height)
		h.refresh()
		finishFrames(h.tester)
		dialog, ok := h.tester.AccessNamed("Settings")
		last, found := h.tester.AccessNamed("About settings")
		if !ok || !found {
			t.Fatalf("a window %v high: dialog %v, last page %v", height, ok, found)
		}
		if want := min(height*0.95, settingsMaxHeight); math.Abs(float64(dialog.Bounds.H-want)) > 1 {
			t.Errorf("a window %v high has a dialog of %v, want %v", height, dialog.Bounds.H, want)
		}
		if dialog.Bounds.Y < 0 || dialog.Bounds.Y+dialog.Bounds.H > height {
			t.Errorf("a window %v high cuts the dialog: %+v", height, dialog.Bounds)
		}
		if first, ok := h.tester.AccessNamed("Appearance settings"); !ok {
			t.Error("no first page")
		} else if spread := last.Bounds.Y - first.Bounds.Y; height >= 1080 && spread <= before+100 {
			t.Errorf("a window %v high keeps the pages together: %v from first to last, %v in a low one", height, spread, before)
		} else if height == 800 {
			before = spread
		}
		if height >= 800 && last.Bounds.H < 32 {
			t.Errorf("a window %v high still scrolls the list of pages: the last is at %+v", height, last.Bounds)
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" && height != 560 {
			h.app.settingsUI.page = settingsPageTerminal
			h.refresh()
			saveScreenshot(t, dir, fmt.Sprintf("settings-height-%v", height), h.tester)
		}
	}
}

func TestSettingsModalOpensAndCloses(t *testing.T) {
	h := menuTestApp(t)
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if !h.app.settingsUI.open {
		t.Fatal("Ctrl+, did not open the settings modal")
	}
	for _, want := range []string{"Settings", "Language", "Theme", "Accent color", "Home background", "Done"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("the modal does not show %q: %q", want, h.texts())
		}
	}
	if err := h.tester.Click("Text & fonts settings"); err != nil {
		t.Fatalf("open Text & fonts settings: %v", err)
	}
	h.refresh()
	for _, want := range []string{
		"Interface font size", "Interface font",
	} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("Text & fonts settings do not show %q: %q", want, h.texts())
		}
	}
	if err := h.tester.Click("Layout & density settings"); err != nil {
		t.Fatalf("open Layout & density settings: %v", err)
	}
	h.refresh()
	for _, want := range []string{"Corner radius", "Panel gap", "Interface spacing", "List row height"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("Layout & density settings do not show %q: %q", want, h.texts())
		}
	}
	if err := h.tester.Click("Text & fonts settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for tab, labels := range map[int][]string{
		typographyTabCode: {"Buffer font size", "Buffer font", "Buffer line spacing"},
		typographyTabDiff: {"Diff font size", "Diff font", "Diff line spacing"},
	} {
		h.app.typographyTabSignal().Set(tab)
		h.refresh()
		for _, want := range labels {
			if !slices.Contains(h.texts(), want) {
				t.Fatalf("Typography tab %d does not show %q: %q", tab, want, h.texts())
			}
		}
	}
	h.app.typographyTabSignal().Set(typographyTabInterface)
	h.refresh()
	if slices.Contains(h.texts(), "Accent color") {
		t.Fatal("the Appearance controls stayed on the Typography page")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.settingsUI.open {
		t.Fatal("Escape did not close the settings modal")
	}
}

func TestSettingsEditsSearchExcludedFolderList(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if err := h.tester.Click("Editor settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText("Search exclusions") || !h.tester.HasText("Remove excluded folder node_modules") {
		t.Fatalf("Editor settings do not expose the exclusion editor: %q", h.texts())
	}
	if err := h.tester.Click("New excluded folder"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("cooked")
	h.refresh()
	if err := h.tester.Click("Add"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !slices.Contains(h.app.settings.SearchExcludedDirectories, "cooked") || h.app.settingsUI.searchExcludedDirectoryDraft != "" {
		t.Fatalf("adding cooked produced %q with draft %q", h.app.settings.SearchExcludedDirectories, h.app.settingsUI.searchExcludedDirectoryDraft)
	}

	// The automatic-skip switch above the list pushes it down the page.
	h.tester.Scroll(ui.Point{X: 700, Y: 400}, 0, 200)
	h.refresh()
	if err := h.tester.Click("Remove excluded folder node_modules"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if slices.Contains(h.app.settings.SearchExcludedDirectories, "node_modules") {
		t.Fatal("a default exclusion could not be removed")
	}
	h.tester.Scroll(ui.Point{X: 700, Y: 400}, 0, 100)
	h.refresh()
	if err := h.tester.Click("Clear list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.settings.SearchExcludedDirectories == nil || len(h.app.settings.SearchExcludedDirectories) != 0 || !h.tester.HasText("No excluded folders") {
		t.Fatalf("Clear list left exclusions %v", h.app.settings.SearchExcludedDirectories)
	}
}

func TestSettingsTogglesReachTheRunningApp(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings.DiffSplit = true
	a.settings.IgnoreUntracked = true
	a.applySettingsChange()
	if !a.diffSplit || !a.ignoreUntracked {
		t.Fatalf("toggles did not reach the app: diff=%v untracked=%v", a.diffSplit, a.ignoreUntracked)
	}
}

// The accent replaces the palette's own in every place the app draws it:
// the fill of primary buttons, the text on it, and the washes that follow.
func TestAccentColorRepaintsThePalette(t *testing.T) {
	for _, theme := range []string{"Tokyo Night", "GitHub Light"} {
		plain := themeForSettings(appSettings{Theme: theme}, true)
		teal := themeForSettings(appSettings{Theme: theme, Accent: "Teal"}, true)
		want := accentChoices["Teal"]
		if teal.Accent != want {
			t.Fatalf("%s: the accent is %v, want %v", theme, teal.Accent, want)
		}
		if teal.Accent == plain.Accent {
			t.Fatalf("%s: the accent did not change", theme)
		}
		if teal.AccentText != accentText(want) {
			t.Fatalf("%s: text on the accent is %v", theme, teal.AccentText)
		}
		if teal.AccentHover == want || teal.AccentPressed == want {
			t.Fatalf("%s: hover and press keep the accent", theme)
		}
		if teal.Selection == plain.Selection || teal.Focus == plain.Focus {
			t.Fatalf("%s: the washes did not follow the accent", theme)
		}
	}
}

// An accent naming no color falls back to the palette's own; every offered
// name survives, so the row's choice round-trips through the store.
func TestNormalizeSettingsKeepsOnlyKnownAccents(t *testing.T) {
	if got := normalizeSettings(appSettings{Theme: defaultTheme, Accent: "Chartreuse"}); got.Accent != "" {
		t.Fatalf("an unknown accent became %q", got.Accent)
	}
	for _, name := range accentNames {
		got := normalizeSettings(appSettings{Theme: defaultTheme, Accent: name})
		if got.Accent != name {
			t.Fatalf("the accent %q became %q", name, got.Accent)
		}
	}
	if got := normalizeSettings(appSettings{Theme: defaultTheme, Accent: "#12AbEF"}); got.Accent != "#12abef" {
		t.Fatalf("a custom accent became %q, want canonical hex", got.Accent)
	}
	for _, invalid := range []string{"#12ab", "#11223344", "112233", "#gg0000"} {
		if got := normalizeSettings(appSettings{Theme: defaultTheme, Accent: invalid}); got.Accent != "" {
			t.Fatalf("invalid custom accent %q became %q", invalid, got.Accent)
		}
	}
}

// The row is a pick, not a name to type: clicking a color repaints the window
// on the next frame, and the palette's dot takes it back.
func TestCustomAccentColorAppliesAnOpaqueReadableTheme(t *testing.T) {
	for _, color := range []s.Color{s.RGB(0, 0, 0), s.RGB(255, 255, 255), s.RGB(239, 68, 68)} {
		settings := appSettings{Theme: defaultTheme, Accent: formatCustomAccent(color)}
		theme := themeForSettings(settings, true)
		if theme.Accent != color || theme.Accent.A != 255 {
			t.Fatalf("custom accent %v became %v", color, theme.Accent)
		}
		if theme.AccentText != accentText(color) {
			t.Fatalf("custom accent %v has unreadable text %v", color, theme.AccentText)
		}
	}
}

func TestSettingsAccentColorWellPicksACustomColor(t *testing.T) {
	h := menuTestApp(t)
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if err := h.tester.Click("Custom accent color"); err != nil {
		t.Fatalf("open the custom color picker: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("Black"); err != nil {
		t.Fatalf("pick the color well's black: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if got, want := h.app.settings.Accent, "#000000"; got != want {
		t.Fatalf("the color well stored %q, want %q", got, want)
	}
	if got := themeForSettings(h.app.settings, true).Accent; got != s.Hex("#000000") {
		t.Fatalf("the picked color did not reach the theme: %v", got)
	}
}

func TestSettingsAccentRowPicksAColor(t *testing.T) {
	h := menuTestApp(t)
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if err := h.tester.Click("Teal"); err != nil {
		t.Fatalf("pick Teal: %v", err)
	}
	h.refresh()
	if h.app.settings.Accent != "Teal" {
		t.Fatalf("the row chose %q, want Teal", h.app.settings.Accent)
	}
	if err := h.tester.Click("Theme color"); err != nil {
		t.Fatalf("go back to the palette's accent: %v", err)
	}
	h.refresh()
	if h.app.settings.Accent != "" {
		t.Fatalf("the palette's dot left the accent %q", h.app.settings.Accent)
	}
}

func TestSettingsResetAsksForConfirmationBeforeChangingAnything(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	a.settings.Accent = "Teal"
	a.confirmResetSettingsToDefaults()
	if a.confirm == nil {
		t.Fatal("reset did not ask for confirmation")
	}
	a.cancelConfirm()
	if a.settings.Accent != "Teal" {
		t.Fatal("cancelling reset changed a setting")
	}
	a.confirmResetSettingsToDefaults()
	a.acceptConfirm()
	if a.confirm != nil || a.settings.Accent != defaultSettings().Accent {
		t.Fatal("accepting reset did not restore defaults and dismiss the dialog")
	}
}

// normalizeSettings keeps an explicit notification preference verbatim, and
// upgrades older files that predate the default-off behavior.
func TestShortcutNotificationDefaultAndConfigured(t *testing.T) {
	fresh := normalizeSettings(appSettings{})
	if !fresh.DisableShortcutToasts {
		t.Fatal("a fresh settings file must have shortcut notifications off")
	}
	if !fresh.ShortcutToastsConfigured {
		t.Fatal("defaultSettings must mark shortcut notifications configured")
	}
	legacy := normalizeSettings(appSettings{DisableShortcutToasts: false})
	if !legacy.DisableShortcutToasts {
		t.Fatal("an older settings file that predates the default stays off")
	}
	userOff := normalizeSettings(appSettings{DisableShortcutToasts: true, ShortcutToastsConfigured: true})
	if !userOff.DisableShortcutToasts {
		t.Fatal("an explicit opt-out must be preserved")
	}
	userOn := normalizeSettings(appSettings{DisableShortcutToasts: false, ShortcutToastsConfigured: true})
	if userOn.DisableShortcutToasts {
		t.Fatal("an explicit opt-in must be preserved")
	}
}

// A profile saved before Overview existed gets it once, visible and first;
// after that the user's own choice to hide or move it is kept.
func TestOverviewIsShownFirstForExistingProfilesOnce(t *testing.T) {
	legacy := appSettings{
		VisibleSections: []string{"code", "changes", "history"},
		SectionOrder:    []string{"code", "changes", "history", "graph"},
	}
	migrated := normalizeSettings(legacy)
	if !slices.Contains(migrated.VisibleSections, "overview") {
		t.Fatalf("Overview is not shown: %v", migrated.VisibleSections)
	}
	if migrated.SectionOrder[0] != "overview" || migrated.SectionOrder[1] != "code" {
		t.Fatalf("Overview is not first: %v", migrated.SectionOrder)
	}
	if !migrated.OverviewPlacementMigrated || !migrated.OpenRepositoriesOnOverview {
		t.Fatalf("the migration was not completed (landing on Overview too): %+v", migrated)
	}

	// The user hides it and moves it last: that sticks.
	migrated.VisibleSections = slices.DeleteFunc(slices.Clone(migrated.VisibleSections), func(id string) bool { return id == "overview" })
	migrated.SectionOrder = append(slices.DeleteFunc(slices.Clone(migrated.SectionOrder), func(id string) bool { return id == "overview" }), "overview")
	again := normalizeSettings(migrated)
	if slices.Contains(again.VisibleSections, "overview") || again.SectionOrder[len(again.SectionOrder)-1] != "overview" {
		t.Fatalf("a later choice was undone: visible=%v order=%v", again.VisibleSections, again.SectionOrder)
	}

	fresh := defaultSettings()
	if !slices.Contains(fresh.VisibleSections, "overview") || fresh.SectionOrder[0] != "overview" {
		t.Fatalf("a fresh profile does not start with Overview first: %v", fresh.SectionOrder)
	}
}

// A profile from when the Safety Journal was a dialog gets its page once, below
// Reflog, and a later choice to hide it is kept.
func TestJournalPageIsShownOnceForExistingProfiles(t *testing.T) {
	legacy := defaultSettings()
	legacy.JournalPageMigrated = false
	drop := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "safety-journal" })
	}
	legacy.VisibleSections, legacy.SectionOrder = drop(legacy.VisibleSections), drop(legacy.SectionOrder)
	migrated := normalizeSettings(legacy)
	at := slices.Index(migrated.SectionOrder, "reflog")
	if !slices.Contains(migrated.VisibleSections, "safety-journal") || migrated.SectionOrder[at+1] != "safety-journal" {
		t.Fatalf("visible=%v order=%v", migrated.VisibleSections, migrated.SectionOrder)
	}
	migrated.VisibleSections = drop(migrated.VisibleSections)
	if again := normalizeSettings(migrated); slices.Contains(again.VisibleSections, "safety-journal") {
		t.Fatal("a hidden page came back")
	}
}

func TestLightModernMatchesVSCode(t *testing.T) {
	theme := themeForSettings(appSettings{Theme: "Light Modern"}, true)
	if theme.Dark || theme.Background != s.Hex("#ffffff") || theme.Accent != s.Hex("#4a78b0") || theme.Text != s.Hex("#3b3b3b") {
		t.Fatalf("Light Modern does not use the VS Code palette: %v %v %v", theme.Background, theme.Accent, theme.Text)
	}
}

func TestTypewriterDarkIsAReadableDarkPalette(t *testing.T) {
	theme := themeForSettings(appSettings{Theme: "Typewriter Dark"}, false)
	if !theme.Dark {
		t.Fatal("Typewriter Dark was not built as a dark palette")
	}
	for what, pair := range map[string][2]s.Color{
		"text":        {theme.Text, theme.Background},
		"muted text":  {theme.TextMuted, theme.Background},
		"surface":     {theme.Text, theme.Surface},
		"accent text": {theme.AccentText, theme.Accent},
	} {
		if ratio := colorContrastRatio(pair[0], pair[1]); ratio < 4.5 {
			t.Errorf("Typewriter Dark %s has only %.2f:1 contrast", what, ratio)
		}
	}
}

func TestTerminalSchemeIsDarkUnlessFollowingTheTheme(t *testing.T) {
	a := &app{}
	session := &terminalSessionState{}
	a.applyTerminalScheme(session) // no pane yet: nothing to do
	if session.schemePane != nil || session.scheme != [2]terminal.Theme{} {
		t.Fatal("a session without a pane was given colors")
	}
	if light, dark := terminalSchemes(appSettings{Theme: "GitHub Light"}); *light != herdrGraphite || *dark != herdrGraphite {
		t.Fatal("the terminal is not dark on a light theme it does not follow")
	}
}

// Diffs have a text size of their own. A settings file from before it existed
// starts it at the buffer size, so nothing changes on screen.
func TestDiffFontSizeIsSeparateAndStartsAtTheBufferSize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(settingsStorePath(dir), []byte(`{"bufferFontSize": 17}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadAppSettings(dir); got.BufferFontSize != 17 || got.DiffFontSize != 17 {
		t.Fatalf("buffer %v, diff %v; want both 17", got.BufferFontSize, got.DiffFontSize)
	}
	if err := os.WriteFile(settingsStorePath(dir), []byte(`{"bufferFontSize": 17, "diffFontSize": 12}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadAppSettings(dir); got.BufferFontSize != 17 || got.DiffFontSize != 12 {
		t.Fatalf("buffer %v, diff %v; want 17 and 12", got.BufferFontSize, got.DiffFontSize)
	}
	h := menuTestApp(t)
	h.app.settings.DiffFontSize = 11
	h.app.applyBufferFonts()
	if h.app.diffState != nil && h.app.diffState.Font.Size != 11 {
		t.Fatalf("the diff text size is %v, want 11", h.app.diffState.Font.Size)
	}
}

func TestFontWeightIsSeparateForDiffsAndBuffersAndKeptInRange(t *testing.T) {
	got := normalizeSettings(appSettings{BufferFontWeight: 640, DiffFontWeight: 5000})
	if got.BufferFontWeight != 600 || got.DiffFontWeight != 600 {
		t.Fatalf("weights = %d, %d; want 600 and the buffer's 600", got.BufferFontWeight, got.DiffFontWeight)
	}
	h := menuTestApp(t)
	h.app.settings.BufferFontWeight = 500
	h.app.settings.DiffFontWeight = 700
	h.app.diffState = &editor.DiffState{}
	h.app.fileEditState = &editor.State{}
	h.app.applyBufferFonts()
	if h.app.diffState.Font.Weight != 700 || h.app.fileEditState.Font.Weight != 500 {
		t.Fatalf("diff weight %d, buffer weight %d; want 700 and 500", h.app.diffState.Font.Weight, h.app.fileEditState.Font.Weight)
	}
}

func TestStoppedIndexingIsClearedOnceWhenIndexingBecomesDefault(t *testing.T) {
	legacy := appSettings{FlitStoppedRepositories: []string{"/work/held-by-an-old-version"}}
	if got := normalizeSettings(legacy); len(got.FlitStoppedRepositories) != 0 || !got.FlitIndexingDefaultOn {
		t.Fatalf("legacy stopped list survived: %+v", got.FlitStoppedRepositories)
	}
	current := appSettings{FlitIndexingDefaultOn: true, FlitStoppedRepositories: []string{"/work/stopped-by-the-user"}}
	if got := normalizeSettings(current); len(got.FlitStoppedRepositories) != 1 {
		t.Fatalf("a stop made after the move was cleared: %+v", got.FlitStoppedRepositories)
	}
}

func TestSettingsSavedUnderTheEnginesEarlierNameKeepTheirRepositoryLists(t *testing.T) {
	dir := t.TempDir()
	off, held := nativePath("/work/off"), nativePath("/work/held")
	old, err := json.Marshal(map[string]any{
		"zoektDisabledRepositories": []string{off},
		"zoektStoppedRepositories":  []string{held},
		"flitIndexingDefaultOn":     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsStorePath(dir), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := loadAppSettings(dir)
	if !slices.Equal(loaded.FlitDisabledRepositories, []string{off}) || !slices.Equal(loaded.FlitStoppedRepositories, []string{held}) {
		t.Fatalf("lists were lost: %+v %+v", loaded.FlitDisabledRepositories, loaded.FlitStoppedRepositories)
	}
	if err := saveAppSettings(dir, loaded); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(settingsStorePath(dir))
	if !strings.Contains(string(data), "flitStoppedRepositories") || strings.Contains(string(data), "zoekt") {
		t.Fatalf("saved file still uses the old keys: %s", data)
	}
}

func TestHomePanelOpacityFromOlderSettings(t *testing.T) {
	if got := normalizeSettings(defaultSettings()).HomePanelOpacity; got != 0 {
		t.Errorf("a fresh install has %v", got)
	}
	for _, test := range []struct {
		name, file string
		want       float64
	}{
		{"never chosen, no picture", `{"homePanelOpacity":1}`, 0},
		{"no such setting, no picture", `{}`, 0},
		{"solid over a picture", `{"homePanelOpacity":1,"homeBackgroundPath":"/p.png"}`, 1},
		{"no such setting, a picture", `{"homeBackgroundPath":"/p.png"}`, 1},
		{"chosen", `{"homePanelOpacity":0.6}`, 0.6},
		{"solid chosen since", `{"homePanelOpacity":1,"homePanelOpacityConfigured":true}`, 1},
		{"clear chosen over a picture", `{"homePanelOpacity":0,"homePanelOpacityConfigured":true,"homeBackgroundPath":"/p.png"}`, 0},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(test.file), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadAppSettings(dir).HomePanelOpacity; got != test.want {
			t.Errorf("%s: %v, want %v", test.name, got, test.want)
		}
	}
}
