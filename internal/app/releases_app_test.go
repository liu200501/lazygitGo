package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestUpdateSettingsShowsStatus(t *testing.T) {
	version := mygo.App.Version()
	t.Cleanup(func() { mygo.App.SetVersion(version) })
	mygo.App.SetVersion("1.38.0")
	h := menuTestApp(t)
	h.app.updateInfo = func() appUpdateInfo {
		return appUpdateInfo{Enabled: true, LastCheck: time.Unix(timeNow(), 0)}
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if err := clickSettingsPage(h, "Updates settings"); err != nil {
		t.Fatalf("open Updates settings: %v", err)
	}
	h.refresh()

	if err := h.tester.Click("1.38.0"); err != nil {
		t.Fatalf("open the running version's release page: %v", err)
	}
	if opened := h.tester.OpenedURLs(); len(opened) != 1 || opened[0] != "https://github.com/FleetingEcho/lazygitGo/releases/tag/v1.38.0" {
		t.Fatalf("version link opened %v, want the GitHub release for v1.38.0", opened)
	}
	if !h.tester.HasText("Up to date · checked just now") {
		t.Fatalf("the settings do not show the successful check: %v", h.texts())
	}
}

func TestUpdateSettingsAdvertisesAvailableVersion(t *testing.T) {
	h := menuTestApp(t)
	h.app.updateInfo = func() appUpdateInfo {
		return appUpdateInfo{Enabled: true, AvailableVersion: "1.1.0"}
	}
	h.tester.Key(ui.Ctrl, ui.KeyComma)
	h.refresh()
	if err := clickSettingsPage(h, "Updates settings"); err != nil {
		t.Fatalf("open Updates settings: %v", err)
	}
	h.refresh()

	if !h.tester.HasText("Version 1.1.0 is available") {
		t.Fatalf("the settings do not advertise the update: %v", h.texts())
	}
}

// clickSettingsPage opens a page of the settings, whose menu scrolls in a short
// window.
func clickSettingsPage(h *harness, label string) error {
	if first, ok := h.tester.AccessNamed("Appearance settings"); ok {
		h.tester.Scroll(ui.Point{X: first.Bounds.X + 10, Y: first.Bounds.Y + 10}, 0, 400)
		h.refresh()
	}
	return h.tester.Click(label)
}
