package app

import (
	"strings"
	"testing"
)

func TestSettingsSearchFindsAcrossPagesAndOpensOption(t *testing.T) {
	language := currentLanguage
	currentLanguage = defaultLanguage
	t.Cleanup(func() { currentLanguage = language })
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	search, ok := h.tester.AccessNamed("Search settings")
	closeSettings, closeFound := h.tester.AccessNamed("Close settings")
	preferences, preferencesFound := h.tester.Find("PREFERENCES")
	if !ok || !closeFound || !preferencesFound || search.Bounds.Y+search.Bounds.H > preferences.Y ||
		search.Bounds.X+search.Bounds.W > closeSettings.Bounds.X {
		t.Fatalf("settings search overlaps the category area: search=%+v close=%+v preferences=%+v",
			search.Bounds, closeSettings.Bounds, preferences)
	}
	if err := h.tester.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("font size")
	h.refresh()
	if !h.tester.HasText("Interface font size") || !h.tester.HasText("Text & fonts") {
		t.Fatalf("cross-page settings results are missing: %q", h.texts())
	}
	if err := h.tester.Click("Interface font size — Text & fonts"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.settingsUI.page != settingsPageTypography || h.app.settingsUI.searchQuery != "" {
		t.Fatalf("choosing a result did not open and restore its page: page=%d query=%q",
			h.app.settingsUI.page, h.app.settingsUI.searchQuery)
	}
	if !h.tester.HasText("Interface font") {
		t.Fatal("the selected settings page is not visible after search")
	}

	if err := h.tester.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("no-such-setting-anywhere")
	h.refresh()
	if !h.tester.HasText("No settings match your search") {
		t.Fatal("settings search did not show its empty state")
	}
	if err := h.tester.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.settingsUI.searchQuery != "" || !h.tester.HasText("Text & fonts") {
		t.Fatal("clearing search did not restore the selected settings page")
	}
}

func TestSettingsSearchMatchesTermsAndCatalogPages(t *testing.T) {
	language := currentLanguage
	currentLanguage = defaultLanguage
	t.Cleanup(func() { currentLanguage = language })
	seen := make(map[int]bool)
	for _, option := range settingsSearchCatalog {
		seen[option.page] = true
		if option.label == "" || settingsPageTitle(option.page) == "Settings" {
			t.Fatalf("invalid settings search entry: %+v", option)
		}
	}
	for _, page := range []int{
		settingsPageAppearance, settingsPageTypography, settingsPageLayout, settingsPageBehavior,
		settingsPageEditor, settingsPageLSP, settingsPageWorkspace, settingsPageCache,
		settingsPageCommands, settingsPageIdentities, settingsPageSSHProfiles, settingsPageUpdates, settingsPageTerminal,
	} {
		if !seen[page] {
			t.Errorf("settings page %d has no searchable options", page)
		}
	}
	for _, test := range []struct {
		query string
		page  int
		label string
	}{
		{"FONT SIZE", settingsPageTypography, "Interface font size"},
		{"prune", settingsPageBehavior, "Prune stale remote-tracking branches on fetch"},
		{"flit", settingsPageCache, "Flit search indexes"},
		{"remote login", settingsPageSSHProfiles, "Username"},
		{"push", settingsPageBehavior, "Review commits and files before pushing"},
	} {
		matches := settingsSearchMatches(test.query, false)
		found := false
		for _, option := range matches {
			if option.page == test.page && option.label == test.label {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("settings search %q did not find %s: %+v", test.query,
				strings.TrimSpace(test.label), matches)
		}
	}
}

func TestSettingsSearchFindsTheTerminalThemeSwitch(t *testing.T) {
	for _, option := range settingsSearchMatches("dark terminal", false) {
		if option.label == "Terminal follows the app theme" && option.page == settingsPageTerminal {
			return
		}
	}
	t.Fatal("searching settings for \"dark terminal\" does not find the Terminal follows the app theme switch")
}

// Choosing a result scrolls the page to it, or to its heading while the page
// does not show the option itself.
func TestSettingsSearchScrollsToTheChosenOption(t *testing.T) {
	language := currentLanguage
	currentLanguage = defaultLanguage
	t.Cleanup(func() {
		currentLanguage = language
		seekSetting("")
	})
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	choose := func(option settingsSearchOption) {
		h.app.settingsUI.searchQuery = option.label
		h.refresh()
		h.app.chooseSettingsSearchResult(option)
		h.refresh()
		h.refresh()
	}
	for _, option := range settingsSearchCatalog {
		choose(option)
		missed := soughtSetting != ""
		if _, sectioned := settingsSections[option.label]; sectioned {
			missed = soughtSection != ""
		}
		if missed {
			t.Errorf("page %d never scrolls to %q", option.page, option.label)
		}
		seekSetting("")
	}

	// The last switches of a long page are below what the dialog first shows.
	const tray = "Keep running in the tray when the window is closed"
	for _, option := range settingsSearchCatalog {
		if option.label == tray {
			choose(option)
		}
	}
	shown, ok := h.tester.AccessNamed(tray)
	closeSettings, found := h.tester.AccessNamed("Close settings")
	// The harness window is 800 high.
	if !ok || !found || shown.Bounds.Y < closeSettings.Bounds.Y || shown.Bounds.Y+shown.Bounds.H > 800 {
		t.Fatalf("the chosen option is not on screen: %+v", shown.Bounds)
	}
}

// The page list folds to its icons and opens again, as the workspace sidebar
// does, and keeps every page reachable by its name.
func TestSettingsPageListCollapsesToIcons(t *testing.T) {
	h := menuTestApp(t)
	h.app.openSettings()
	h.refresh()
	if !h.tester.HasText("Appearance") || !h.tester.HasText("PREFERENCES") {
		t.Fatalf("the page list is not spelled out: %q", h.texts())
	}
	if err := h.tester.Click("Collapse settings menu"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.settingsUI.navCollapsed || h.tester.HasText("PREFERENCES") {
		t.Fatalf("the list did not fold: %v %q", h.app.settingsUI.navCollapsed, h.texts())
	}
	if err := h.tester.Click("Hooks settings"); err != nil {
		t.Fatalf("a folded page button is unreachable: %v", err)
	}
	h.refresh()
	if h.app.settingsUI.page != settingsPageHooks {
		t.Fatalf("page = %d", h.app.settingsUI.page)
	}
	if err := h.tester.Click("Expand settings menu"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.settingsUI.navCollapsed || !h.tester.HasText("PREFERENCES") {
		t.Fatalf("the list did not open again: %q", h.texts())
	}
}

// A setting is found by the other words it goes by, which are never shown.
func TestSettingsSearchFindsByKeyword(t *testing.T) {
	for query, label := range map[string]string{
		"margin":  "Panel gap",
		"rounded": "Corner radius",
		"shadow":  "Panel shadows",
		"zoom":    "Interface font size",
		"locale":  "Language",
		"density": "List row height",
	} {
		found := false
		for _, match := range settingsSearchMatches(query, false) {
			found = found || match.label == label
		}
		if !found {
			t.Errorf("searching %q did not find %q", query, label)
		}
	}
}

// Only the settings that differ from the defaults are listed, and none does on
// a fresh install.
func TestSettingsChangedFilterListsOnlyWhatDiffers(t *testing.T) {
	if got := settingsChangedLabels(defaultSettings()); len(got) != 0 {
		t.Fatalf("a fresh install has changed settings: %v", got)
	}
	changed := defaultSettings()
	changed.IslandGap = 4
	changed.Language = "ja"
	changed.DiffSplit = !changed.DiffSplit
	labels := settingsChangedLabels(changed)
	for _, want := range []string{"Panel gap", "Language", "Show diffs side by side"} {
		if !labels[want] {
			t.Errorf("%q is not listed as changed: %v", want, labels)
		}
	}
	if len(labels) != 3 {
		t.Errorf("changed settings = %v, want just the three", labels)
	}
	got := settingsSearchMatchesChanged("", false, labels)
	if len(got) != 3 {
		t.Errorf("an empty query listed %d options, want 3", len(got))
	}
	if got := settingsSearchMatchesChanged("gap", false, labels); len(got) != 1 || got[0].label != "Panel gap" {
		t.Errorf("a query within the changed ones found %v", got)
	}
}
