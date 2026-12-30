package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/egoist/mygo/ui"
)

func TestConflictActionStyleNormalizesAndPersists(t *testing.T) {
	if got := defaultSettings().ConflictActionStyle; got != conflictActionStyleIcons {
		t.Fatalf("default action style = %q, want icons", got)
	}
	for input, want := range map[string]string{
		"":                  conflictActionStyleIcons,
		"icons":             conflictActionStyleIcons,
		"icons+labels":      conflictActionStyleIconsLabels,
		" ICONS+LABELS ":    conflictActionStyleIconsLabels,
		"guided":            "guided",
		" GUIDED ":          "guided",
		"labels":            conflictActionStyleIcons,
		"unknown-toolstrip": conflictActionStyleIcons,
	} {
		if got := normalizeConflictActionStyle(input); got != want {
			t.Errorf("normalize %q = %q, want %q", input, got, want)
		}
	}

	dir := t.TempDir()
	if err := saveAppSettings(dir, appSettings{ConflictActionStyle: " ICONS+LABELS "}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(settingsStorePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ICONS+LABELS") || !strings.Contains(string(data), `"conflictActionStyle": "icons+labels"`) {
		t.Fatalf("settings did not store the canonical enum:\n%s", data)
	}
	if got := loadAppSettings(dir).ConflictActionStyle; got != conflictActionStyleIconsLabels {
		t.Fatalf("loaded action style = %q, want icons+labels", got)
	}
	if err := os.WriteFile(settingsStorePath(dir), []byte(`{"theme":"Tokyo Night"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadAppSettings(dir).ConflictActionStyle; got != conflictActionStyleIcons {
		t.Fatalf("legacy settings action style = %q, want icons", got)
	}
}

func actionPresentationSize(t *testing.T, h *harness, label, style string, width, height int) ui.AccessInfo {
	t.Helper()
	info, found := h.tester.AccessNamed(label)
	if !found {
		t.Fatalf("%q has no accessible action: %q", label, h.texts())
	}
	if info.Name != label || info.Description == "" {
		t.Fatalf("%q accessibility = name %q, description %q", label, info.Name, info.Description)
	}
	outOfView := func(bounds ui.Rect) bool {
		return bounds.Y < 0 || bounds.Y+bounds.H > float32(height)+0.5
	}
	bounds := info.Bounds
	if bounds.W <= 0 || bounds.H <= 0 || bounds.X < 0 || outOfView(bounds) ||
		bounds.X+bounds.W > float32(width)+0.5 {
		t.Fatalf("%q is clipped or has no hit target at %dx%d: %+v", label, width, height, bounds)
	}
	if _, compact := h.tester.AccessNamed("More conflict actions"); compact &&
		(label == "Use current" || label == "Use incoming") {
		// A narrow toolbar names its common choices whatever the style says.
		style = conflictActionStyleIconsLabels
	}
	// The conflict toolbar draws its icons one size down; the diff-hunk actions
	// keep the established compact size.
	iconWidth := iconButtonWidth
	if strings.HasPrefix(label, "Use ") || strings.HasSuffix(label, " conflict") || label == "Reset" {
		iconWidth = iconButtonWidth
	}
	switch style {
	case conflictActionStyleIcons:
		if bounds.W != iconWidth {
			t.Fatalf("icons %q width = %.1f, want %.0f DIP", label, bounds.W, iconWidth)
		}
	case conflictActionStyleIconsLabels, conflictActionStyleGuided:
		if bounds.W <= 34 {
			t.Fatalf("%s %q width = %.1f, want room for visible text", style, label, bounds.W)
		}
	}
	return info
}

// matrixAction accepts either an on-screen button or the same action in its
// narrow-window Popover menu. Grouping is expected for labels at 720 DIP; an
// unavailable or clipped trigger is not.
func matrixAction(t *testing.T, h *harness, label, toolbarLabel, style string, width, height int) (ui.AccessInfo, bool) {
	t.Helper()
	if _, found := h.tester.AccessNamed(label); found {
		return actionPresentationSize(t, h, label, style, width, height), true
	}
	triggerLabel := toolbarLabel
	trigger, found := h.tester.AccessNamed(triggerLabel)
	if !found {
		switch toolbarLabel {
		case "Conflict apply actions":
			triggerLabel = "More conflict actions"
			if _, ok := h.tester.AccessNamed(triggerLabel); !ok {
				triggerLabel = "Resolve"
			}
		case "Conflict navigation":
			triggerLabel = "Hunk"
		}
		trigger, found = h.tester.AccessNamed(triggerLabel)
	}
	if !found || trigger.HasPopup == ui.PopupNone {
		t.Fatalf("%q disappeared without its %q Popover trigger: %q", label, triggerLabel, h.texts())
	}
	bounds := trigger.Bounds
	if bounds.W <= 0 || bounds.H <= 0 || bounds.X < 0 || bounds.Y < 0 ||
		bounds.X+bounds.W > float32(width)+0.5 || bounds.Y+bounds.H > float32(height)+0.5 {
		t.Fatalf("%q Popover trigger is clipped: %+v", triggerLabel, bounds)
	}
	h.tester.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2})
	h.tester.Frame()
	item, found := h.tester.AccessNamed(label)
	if !found || item.Bounds.W <= 0 || item.Bounds.H <= 0 {
		t.Fatalf("%q is not reachable from %q Popover: %+v, %q", label, triggerLabel, item, h.texts())
	}
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Frame()
	return item, false
}

func hoverAction(t *testing.T, h *harness, info ui.AccessInfo, explanation string) {
	t.Helper()
	bounds := info.Bounds
	h.tester.MoveTo(ui.Point{X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2})
	h.tester.Advance(time.Second)
	h.tester.Frame()
	if !h.tester.HasText(explanation) {
		t.Fatalf("hover did not expose %q: %q", explanation, h.texts())
	}
	h.tester.MoveTo(ui.Point{})
	h.tester.Advance(2 * time.Second)
	h.tester.Frame()
}

func TestActionControlCatalogsCoverEveryLanguage(t *testing.T) {
	before := currentLanguage
	t.Cleanup(func() { currentLanguage = before })
	languages := []string{"en", "zh-Hans", "zh-Hant", "ja", "es", "fr"}
	for _, entry := range i18n.ActionControlTranslations {
		want := []string{entry.English, entry.ZhHans, entry.ZhHant, entry.Japanese, entry.Spanish, entry.French}
		for index, language := range languages {
			currentLanguage = language
			if got := tr(entry.English); got != want[index] {
				t.Errorf("%s catalog %q = %q, want %q", language, entry.English, got, want[index])
			}
		}
	}
}
