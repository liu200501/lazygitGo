package app

import (
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The jj path is set on the Workspace page, and a path that cannot be used says so.
func TestJJPathSetting(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	t.Cleanup(func() { repository.SetJJPath("") })
	h.app.openSettingsSection(settingsPageWorkspace)
	soughtSetting = "jj path"
	h.refresh()
	h.refresh()
	if !h.tester.HasText("jj path") {
		t.Fatalf("no row: %q", h.texts())
	}
	empty := t.TempDir()
	h.app.settings.JJPath, h.app.jjPathEdited = empty, true
	h.refresh()
	if !h.tester.HasText("This folder does not contain jj") {
		t.Errorf("an empty folder: %q", h.texts())
	}
	h.app.settings.JJPath = empty + string(os.PathSeparator) + "gone"
	h.refresh()
	if !h.tester.HasText("Not found: " + h.app.settings.JJPath) {
		t.Errorf("a missing file: %q", h.texts())
	}
	issueShot(t, h, "jj-path")
	h.app.closeSettings()
	if h.app.jjPathEdited {
		t.Error("the edit was not taken up on closing")
	}
	if saved := loadAppSettings(h.app.dataDir()).JJPath; saved != h.app.settings.JJPath {
		t.Errorf("saved %q", saved)
	}
}
