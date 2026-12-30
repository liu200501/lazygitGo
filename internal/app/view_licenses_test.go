package app

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	notices "github.com/FleetingEcho/lazygitGo"
)

// Whoever has the app must have the licenses with it, whole.
func TestLicensesInSettings(t *testing.T) {
	license, err := os.ReadFile("../agents/herdr/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	plain := func(text string) string { return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")) }
	if !strings.Contains(plain(notices.ThirdParty), plain(string(license))) {
		t.Error("the notices lack herdr's license")
	}
	for _, owner := range []string{"MyGo contributors", "Jesse Duffield", "Mitchell Hashimoto, Ghostty contributors",
		"2026 Tomi P. Hakala", "2025 Tomi P. Hakala", "2016 Johann Freymuth"} {
		if !strings.Contains(notices.ThirdParty, owner) {
			t.Errorf("the notices lack the license of %s", owner)
		}
	}
	rules, err := os.ReadFile("../agents/herdr/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	_, commit, _ := strings.Cut(string(rules), `"commit": "`)
	if commit, _, _ = strings.Cut(commit, `"`); commit == "" || !strings.Contains(notices.ThirdParty, commit) {
		t.Errorf("the notices name another commit than the rules' %q", commit)
	}

	h := menuTestApp(t)
	h.app.settingsUI.page = settingsPageAbout
	h.app.settingsUI.open = true
	h.refresh()
	hostedShot(t, "settings-licenses-row", h.tester)
	if err := h.tester.Click("View licenses"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	// Nothing but the names, until one is asked for.
	texts := func() string {
		var all strings.Builder
		for _, node := range h.tester.AccessAll() {
			all.WriteString(node.Value + " ")
		}
		return strings.Join(strings.Fields(all.String()), " ")
	}
	if strings.Contains(texts(), "Permission is hereby granted") {
		t.Error("a license shows before it is asked for")
	}
	hostedShot(t, "settings-licenses-folded", h.tester)
	_, works := licenseNotices()
	if want := strings.Count(notices.ThirdParty, "\n## "); len(works) != want || works[len(works)-1].name != "Audio decoding" {
		t.Fatalf("%d works of %d: %v", len(works), want, works)
	}
	for _, work := range works {
		if work.license == "" || !h.tester.HasText(work.name) {
			t.Errorf("%q, under %q, is not listed", work.name, work.license)
		}
		if err := h.tester.Click(work.name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		shown := texts()
		_, license, _ := strings.Cut(work.text, "```text")
		license, _, _ = strings.Cut(license, "```")
		if license = strings.Join(strings.Fields(license), " "); license == "" || !strings.Contains(shown, license) {
			t.Errorf("the license of %s does not show whole", work.name)
		}
		if strings.Contains(shown, "```") {
			t.Error("the marks of the Markdown show")
		}
		if work.name == works[0].name {
			hostedShot(t, "settings-licenses-unfolded", h.tester)
		}
		if err := h.tester.Click(work.name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if strings.Contains(texts(), license) {
			t.Errorf("the license of %s does not fold again", work.name)
		}
	}
	if err := h.tester.Click("herdr"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	hostedShot(t, "settings-licenses", h.tester)
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.settingsUI.licensesOpen || !h.app.settingsUI.open {
		t.Error("Escape must close the licenses alone")
	}

	// The close button is where it was, however far the text is scrolled.
	h.app.settingsUI.licensesOpen = true
	h.refresh()
	h.tester.Scroll(ui.Point{X: 640, Y: 400}, 0, 600)
	h.refresh()
	hostedShot(t, "settings-licenses-scrolled", h.tester)
	h.tester.ClickAt(ui.Point{X: 945, Y: 65})
	h.refresh()
	if h.app.settingsUI.licensesOpen || !h.app.settingsUI.open {
		t.Error("the close button scrolled away")
	}
}
