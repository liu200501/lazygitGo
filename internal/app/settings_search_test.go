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
	if !h.tester.HasText("Interface font size") || !h.tester.HasText("Typography") {
		t.Fatalf("cross-page settings results are missing: %q", h.texts())
	}
	if err := h.tester.Click("Interface font size — Typography"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.settingsUI.page != settingsPageTypography || h.app.settingsUI.searchQuery != "" {
		t.Fatalf("choosing a result did not open and restore its page: page=%d query=%q",
			h.app.settingsUI.page, h.app.settingsUI.searchQuery)
	}
	if !h.tester.HasText("Interface spacing") {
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
	if h.app.settingsUI.searchQuery != "" || !h.tester.HasText("Typography and layout") {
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
		settingsPageAppearance, settingsPageTypography, settingsPageBehavior,
		settingsPageEditor, settingsPageLSP, settingsPageWorkspace, settingsPageCache,
		settingsPageCommands, settingsPageSSHProfiles, settingsPageUpdates,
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
		{"zoekt", settingsPageCache, "Zoekt search indexes"},
		{"remote login", settingsPageSSHProfiles, "Username"},
		{"push", settingsPageBehavior, "Review commits and files before pushing"},
	} {
		matches := settingsSearchMatches(test.query)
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
	for _, option := range settingsSearchMatches("dark terminal") {
		if option.label == "Terminal follows the app theme" && option.page == settingsPageWorkspace {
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
