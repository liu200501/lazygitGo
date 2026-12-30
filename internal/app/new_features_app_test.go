package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/editor"
)

// Command settings must not fall back to English when the
// app language changes. Exercise the rendered controls, not just the maps:
// broken catalog registration is invisible to a plain key-count assertion.
func TestNewFeatureSurfacesRenderInEveryLanguage(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	previousLanguage := currentLanguage
	t.Cleanup(func() { currentLanguage = previousLanguage })

	for _, language := range []string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
		h.app.settings.Language = language
		h.app.settingsUI.open = false
		h.refresh()

		h.app.openSettingsSection(settingsPageCommands)
		h.refresh()
		label := tr("Custom commands")
		if !strings.Contains(strings.Join(h.texts(), " "), label) {
			t.Errorf("%s Commands settings did not use the localized heading %q", language, label)
		}
		h.app.settingsUI.open = false
	}
}

// The Git hosting button belongs to the bottom status island, at the status
// bar's compact button height. Shell commands live in the command palette.
func TestCommandMenusShareTheBottomIsland(t *testing.T) {
	for _, spec := range staticCommandSpecs() {
		if spec.ID == "branches/pr-create" || spec.ID == "branches/pr-checks" {
			t.Errorf("command palette still includes %q", spec.ID)
		}
	}
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.refresh()
	if _, ok := h.tester.Find("Commands"); ok {
		t.Fatal("the bottom island still has a separate Commands menu")
	}
	hosting, ok := h.tester.Find("Git setup")
	if !ok {
		t.Fatal("Git hosting menu is missing")
	}
	commandLog, ok := h.tester.Find("Command log")
	if !ok {
		t.Fatal("bottom command log is missing")
	}
	if absFloat32(hosting.Y+hosting.H/2-commandLog.Y-commandLog.H/2) > 1 {
		t.Fatalf("Git hosting is not on the bottom island: hosting=%+v log=%+v", hosting, commandLog)
	}
	if hosting.H > 27 {
		t.Fatalf("bottom menus do not use compact buttons: hosting=%+v", hosting)
	}

	if err := h.tester.Click("Git setup"); err != nil {
		t.Fatalf("open Git hosting menu: %v", err)
	}
	h.refresh()
	if !h.app.hostingAccess.open || !h.tester.HasText("Connect your own Git server") {
		t.Fatal("the status bar did not open the Git setup dialog")
	}
	for _, label := range []string{"Create pull request", "Open pull request in browser", "View pull request checks"} {
		if _, found := h.tester.Find(label); found {
			t.Errorf("Git setup still has %q", label)
		}
	}
	h.app.chooseGitReadyTab(gitReadyGit)
	h.refresh()
	h.refresh()
	if err := h.tester.Click("Set glab path"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.hostingToolPaths.open || h.app.hostingToolPaths.program != "glab" {
		t.Fatal("Git setup did not open the glab path dialog")
	}
	if err := h.tester.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.hostingToolPaths.open || !h.app.gitReady.open || !h.tester.HasText("Command-line tools") {
		t.Fatal("closing the glab path dialog did not return to Git setup")
	}
}

func TestOpenPullRequestUsesLocalBrowserForBranch(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	opened := ""
	h.app.openExternalURL = func(url string) { opened = url }
	h.app.confirmOpenPullRequestReady()
	h.confirmAttentionForTest(t)
	h.waitFor(t, "open local PR", func() bool { return opened != "" && calls.has("open-pr:main") && !h.app.actionBusy })
	if got := opened; got != "https://example.com/pull/42" {
		t.Fatalf("opened %q, want the exact resolved PR URL", got)
	}
}

func TestCustomCtrlSPrecedesCodeSaveAndDoesNotSave(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.workspaceTab = sectionCode
	path := filepath.Join(t.TempDir(), "original.txt")
	h.app.snapshot.Root = filepath.Dir(path)
	state := &editor.State{Buffer: editor.NewBuffer("original")}
	state.Insert("dirty")
	h.app.code.documents = map[string]*codeDocument{"original.txt": {path: path, state: state}}
	h.app.code.active = "original.txt"
	h.app.code.tabs = []string{"original.txt"}
	binding := "ctrl+s"
	if ui.Cmd != ui.Ctrl {
		binding = "super+s"
	}
	h.app.settings.CustomCommands = []customCommandSetting{{
		Name: "custom save key", Command: "echo marker>custom-ctrl-s", Key: binding, Contexts: []string{"everywhere"},
	}}
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyS)
	h.refresh()
	marker := filepath.Join(h.app.snapshot.Root, "custom-ctrl-s")
	h.waitFor(t, "custom Ctrl+S", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	if !state.Buffer.Modified() {
		t.Fatal("the built-in save consumed Ctrl+S before the custom binding")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the built-in save wrote the dirty document: %v", err)
	}
}
