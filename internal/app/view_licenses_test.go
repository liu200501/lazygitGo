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
	if !strings.Contains(strings.Join(h.texts(), "\n"), "END OF TERMS AND CONDITIONS") {
		t.Error("the license does not show")
	}
	hostedShot(t, "settings-licenses", h.tester)
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.settingsUI.licensesOpen || !h.app.settingsUI.open {
		t.Error("Escape must close the licenses alone")
	}
}
