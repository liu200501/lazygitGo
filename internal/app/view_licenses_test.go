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
	for _, owner := range []string{"MyGo contributors", "Jesse Duffield", "Mitchell Hashimoto, Ghostty contributors"} {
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
	h.app.settingsUI.page = settingsPageUpdates
	h.app.settingsUI.open = true
	h.refresh()
	hostedShot(t, "settings-licenses-row", h.tester)
	if err := h.tester.Click("View licenses"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	page := func() ui.AccessInfo {
		for _, node := range h.tester.AccessAll() {
			if strings.Contains(node.Value, "Third-party notices") {
				return node
			}
		}
		t.Fatal("the licenses do not show")
		return ui.AccessInfo{}
	}
	words := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	shown := words(page().Value)
	for i, part := range strings.Split(notices.ThirdParty, "```") {
		if i%2 == 1 && !strings.Contains(shown, words(strings.TrimPrefix(part, "text"))) {
			t.Errorf("license %d does not show whole", i/2+1)
		}
	}
	if strings.Contains(shown, "```") || strings.Contains(shown, "## MyGo") {
		t.Error("the marks of the Markdown show")
	}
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
