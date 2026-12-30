package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestEffectsAreManagedFromTheCachePage(t *testing.T) {
	syncCacheCleanup(t)
	h := menuTestApp(t)
	a := h.app
	parent := t.TempDir()
	a.pathCache, a.pathUserData = filepath.Join(parent, "cache"), filepath.Join(parent, "data")
	file := filepath.Join(a.pathUserData, customEffectDir, "abc"+customEffectFile)
	writeSized(t, file, 0)
	const code = "// Name: My waves\npackage main\n"
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	useCustomEffects(a.pathUserData)
	press := func(name string) {
		t.Helper()
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}

	// Clearing everything there is to clear leaves it alone.
	a.clearEverything()
	h.updates.runPending()
	if data, _ := os.ReadFile(file); string(data) != code {
		t.Fatalf("Clear everything touched the effect: %q", data)
	}

	a.openSettingsSection(settingsPageCache)
	h.refresh()
	h.updates.runPending()
	h.refresh()
	press("Manage background effects")
	if !h.tester.HasText("My waves") {
		t.Fatalf("the effect is not listed: %q", h.texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		h.tester.Advance(time.Second)
		saveScreenshot(t, dir, "effects-manager", h.tester)
	}

	press("View or edit My waves")
	if !a.effectEditor.open || a.effectEditor.name != "My waves" {
		t.Fatal("the effect did not open")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.effectEditor.open || !a.effectsManagerOpen || !a.settingsUI.open {
		t.Fatal("Escape did not close the editor alone")
	}

	target := filepath.Join(parent, "copy.kage")
	original := chooseSavePath
	t.Cleanup(func() { chooseSavePath = original })
	asked := make(chan string, 1)
	chooseSavePath = func(opts mygo.SaveDialogOptions) (string, error) {
		asked <- opts.DefaultPath
		return target, nil
	}
	press("Save My waves to a file")
	if name := <-asked; name != "My-waves.kage" {
		t.Errorf("the file is to be named %q", name)
	}
	h.waitFor(t, "the saved copy", func() bool { data, _ := os.ReadFile(target); return string(data) == code })

	press("Delete My waves")
	if a.confirm == nil {
		t.Fatal("deleting does not ask first")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal("deleted before the answer")
	}
	a.confirm.run()
	a.confirm = nil
	h.refresh()
	if _, err := os.Stat(file); !os.IsNotExist(err) || len(a.managedEffects()) != 0 {
		t.Fatal("the effect is still there")
	}
	if !h.tester.HasText("You have not added a background effect yet.") {
		t.Fatalf("the list does not say it is empty: %q", strings.Join(h.texts(), "|"))
	}
}
