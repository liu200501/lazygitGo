package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Choosing any language in the settings modal translates the interface on
// the next frame, not only after a restart, and stores the choice.
func TestLanguageSelectorTranslatesTheInterface(t *testing.T) {
	for _, choice := range i18n.Choices[1:] {
		t.Run(choice.Code, func(t *testing.T) {
			t.Cleanup(func() { currentLanguage = i18n.DefaultLanguage })
			h := menuTestApp(t)
			h.tester.Key(ui.Ctrl, ui.KeyComma)
			h.refresh()

			if err := h.tester.Click("English"); err != nil {
				t.Fatalf("open the language menu: %v", err)
			}
			h.refresh()
			for _, available := range i18n.Choices {
				if !slices.Contains(h.texts(), available.Name) {
					t.Fatalf("the language menu is missing %s: %q", available.Name, h.texts())
				}
			}
			if err := h.tester.Click(choice.Name); err != nil {
				t.Fatalf("choose %s: %v", choice.Name, err)
			}
			h.refresh()
			if got := h.app.settings.Language; got != choice.Code {
				t.Fatalf("the language menu chose %q, want %q", got, choice.Code)
			}
			catalog := i18n.Translations[choice.Code]
			for _, english := range []string{"Settings", "Appearance", "Language", "Theme", "Home background", "Choose image"} {
				want := catalog[english]
				if !slices.Contains(h.texts(), want) {
					t.Fatalf("the %s interface does not show %q for %q: %q", choice.Name, want, english, h.texts())
				}
			}
			if slices.Contains(h.texts(), "Settings") {
				t.Fatalf("the English settings title survived the switch: %q", h.texts())
			}

			// The sidebar and pane titles are translated too, not only the modal.
			h.app.closeSettings()
			h.refresh()
			for _, english := range []string{"Changes", "History", "Branches", "Workspace"} {
				want := catalog[english]
				if !slices.Contains(h.texts(), want) {
					t.Fatalf("the %s workspace does not show %q for %q: %q", choice.Name, want, english, h.texts())
				}
			}

			h.app.pathUserData = t.TempDir()
			h.app.saveSettings()
			loaded := loadAppSettings(h.app.pathUserData)
			if loaded.Language != choice.Code {
				t.Fatalf("the stored language is %q, want %q", loaded.Language, choice.Code)
			}
		})
	}
}
