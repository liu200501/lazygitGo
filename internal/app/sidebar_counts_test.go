package app

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSidebarCountsDefaultToChangesAndRememberNone(t *testing.T) {
	if got := normalizeCountSections(nil); !slices.Equal(got, []string{"changes"}) {
		t.Fatalf("default counts = %v, want only changes", got)
	}
	if got := normalizeCountSections([]string{"tags", "history", "tags", "changes"}); !slices.Equal(got, []string{"changes", "tags"}) {
		t.Fatalf("normalized counts = %v", got)
	}
	a := &app{settings: defaultSettings()}
	a.setSectionCountShown(sectionChanges, false)
	encoded, err := json.Marshal(a.settings)
	if err != nil {
		t.Fatal(err)
	}
	var loaded appSettings
	if err := json.Unmarshal(encoded, &loaded); err != nil {
		t.Fatal(err)
	}
	if got := normalizeCountSections(loaded.CountSections); got == nil || len(got) != 0 {
		t.Fatalf("counts after hiding all = %v, want none", got)
	}
}

func TestSidebarCountChipsToggle(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.app.openSettingsSection(settingsPageWorkspace)
	h.refresh()
	for _, label := range []string{"Show Tags count", "Show Changes count"} {
		scrollSettingIntoView(t, h.tester, h.refresh, label)
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	if !slices.Equal(h.app.settings.CountSections, []string{"tags"}) {
		t.Fatalf("counts shown = %v, want only tags", h.app.settings.CountSections)
	}
}
