package app

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

func languageServerOfferTestFile(profile languageServerProfile) string {
	if filenames := slices.Sorted(maps.Keys(profile.Filenames)); len(filenames) > 0 {
		return filenames[0]
	}
	return "main" + slices.Sorted(maps.Keys(profile.Extensions))[0]
}

func TestEditorOffersEachBuiltInLanguageServer(t *testing.T) {
	originalLookPath := languageServerLookPath
	t.Cleanup(func() { languageServerLookPath = originalLookPath })
	languageServerLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	h := menuTestApp(t)
	for _, profile := range languageServerProfiles {
		t.Run(profile.ID, func(t *testing.T) {
			h.app.settings.LanguageServers = nil
			if profile.OfferWhenConfigured {
				h.app.settings.LanguageServers = map[string]languageServerSettings{profile.ID: {}}
			}
			h.app.pendingToasts, h.app.lsp.installPrompted = nil, nil
			path := languageServerOfferTestFile(profile)
			h.app.offerLanguageServerInstall(path)
			// Only a server that can be downloaded for this system is offered.
			offered, want := hasToastTitle(h.app.pendingToasts, "Install "+profile.Name+"?"), languageServerInstallable(profile.ID)
			if offered != want {
				t.Fatalf("%s offered to download %s = %v, want %v: %#v", path, profile.Name, offered, want, h.app.pendingToasts)
			}
		})
	}
}

func TestEditorOffersToEnableInstalledLanguageServers(t *testing.T) {
	originalLookPath := languageServerLookPath
	t.Cleanup(func() { languageServerLookPath = originalLookPath })
	for _, id := range []string{"ty", "clangd", "rust"} {
		t.Run(id, func(t *testing.T) {
			profile := mustLanguageServerProfile(t, id)
			languageServerLookPath = func(program string) (string, error) {
				if program == profile.Program {
					return program, nil
				}
				return "", exec.ErrNotFound
			}
			h := menuTestApp(t)
			h.app.pathUserData = t.TempDir()
			// Keep this test focused on the prompt and the persisted setting.
			h.app.snapshot.Root = ""
			h.app.offerLanguageServerInstall(languageServerOfferTestFile(profile))
			if len(h.app.pendingToasts) != 1 {
				t.Fatalf("expected a single enable prompt: %#v", h.app.pendingToasts)
			}
			toast := h.app.pendingToasts[0]
			if toast.title != "Enable "+profile.Name+"?" || toast.action != "Enable" || toast.onAction == nil ||
				len(toast.moreActions) != 1 || toast.moreActions[0].label != "Download" || toast.moreActions[0].onAction == nil {
				t.Fatalf("unexpected enable prompt: %#v", toast)
			}
			h.refresh()
			h.tester.Advance(4 * time.Second)
			if !h.tester.HasText(toast.title) {
				t.Fatalf("the notification for %s disappeared before it could be read", profile.Name)
			}
			if err := h.tester.Click("Enable"); err != nil {
				t.Fatal(err)
			}
			if !languageServerProfileEnabled(loadAppSettings(h.app.pathUserData).LanguageServers, profile) {
				t.Fatalf("%s was not enabled in settings", profile.Name)
			}
			h.app.toggleLanguageServerProfile(profile, false)
			h.app.settings = loadAppSettings(h.app.pathUserData)
			h.app.pendingToasts, h.app.lsp.installPrompted = nil, nil
			h.app.offerLanguageServerInstall(languageServerOfferTestFile(profile))
			if hasToastTitle(h.app.pendingToasts, toast.title) {
				t.Fatalf("explicitly disabling %s did not suppress the offer", profile.Name)
			}
		})
	}
}

func TestRealEditorLanguageServerLifecycle(t *testing.T) {
	if os.Getenv("LAZYGITGO_TEST_REAL_LSP_INSTALL") != "1" {
		t.Skip("set LAZYGITGO_TEST_REAL_LSP_INSTALL=1 to download and exercise every built-in language server")
	}
	useInstalledLanguageServers(t)
	originalLookPath := languageServerLookPath
	for _, profile := range languageServerProfiles {
		t.Run(profile.ID, func(t *testing.T) {
			// Force the missing-server path, even on a machine that already
			// has the tool. The managed binaries and runtime dependencies
			// still resolve normally.
			languageServerLookPath = func(program string) (string, error) {
				if program == profile.Program {
					return "", exec.ErrNotFound
				}
				return originalLookPath(program)
			}
			t.Cleanup(func() { languageServerLookPath = originalLookPath })
			h := menuTestApp(t)
			h.app.pathUserData = t.TempDir()
			t.Cleanup(func() {
				h.app.stopGoLanguageServer()
				h.app.stopAdditionalLanguageServers()
			})
			path := languageServerOfferTestFile(profile)
			if profile.ID == "ruby" {
				path = "main.rb"
			}
			files := map[string]string{path: "\n"}
			switch profile.ID {
			case "go":
				files["go.mod"] = "module example.test/lspqa\n\ngo 1.24\n"
				files[path] = "package lspqa\n"
			case "csharp":
				files["lspqa.csproj"] = "<Project Sdk=\"Microsoft.NET.Sdk\"><PropertyGroup><TargetFramework>net11.0</TargetFramework></PropertyGroup></Project>\n"
				files[path] = "class LspQa {}\n"
			case "ruby":
				files[path] = "answer = 42\n"
			case "rust":
				files["Cargo.toml"] = "[package]\nname = \"lspqa\"\nversion = \"0.1.0\"\n[[bin]]\nname = \"lspqa\"\npath = \"" + path + "\"\n"
				files[path] = "fn main() {}\n"
			}
			useRealCodeWorkspace(t, h, files)
			for _, other := range languageServerProfiles {
				h.app.settings.LanguageServers[other.ID] = languageServerSettings{Disabled: true}
			}
			if profile.OfferWhenConfigured {
				h.app.settings.LanguageServers[profile.ID] = languageServerSettings{}
			} else {
				delete(h.app.settings.LanguageServers, profile.ID)
			}
			openRealCodeDocument(t, h, path)
			h.refresh()
			if !h.tester.HasText("Install " + profile.Name + "?") {
				t.Fatalf("editor did not show the install prompt for %s", path)
			}
			if err := h.tester.Click("Download"); err != nil {
				t.Fatal(err)
			}
			if !h.app.lsp.installing[profile.ID] {
				t.Fatal("Download did not start the installer")
			}
			deadline := time.NewTimer(6 * time.Minute)
			defer deadline.Stop()
			for h.app.lsp.installing[profile.ID] {
				select {
				case <-h.updates.done:
					h.updates.runPending()
				case <-deadline.C:
					t.Fatal("timed out waiting for installation")
				}
			}
			installed := h.app.settings.LanguageServers[profile.ID]
			if installed.Disabled || !h.app.ownedManagedLanguageServer(profile.ID) {
				t.Fatalf("installation did not apply: %#v; notifications: %+v", installed, h.app.pendingToasts)
			}
			if saved := loadAppSettings(h.app.pathUserData).LanguageServers[profile.ID]; saved.Managed == nil {
				t.Fatalf("managed ownership was not persisted: %#v", saved)
			}
			h.refresh()
			h.waitFor(t, "language server startup", func() bool {
				if profile.ID == goLanguageServerID {
					_, opened := h.app.lsp.goDocs[path]
					return opened || h.app.lsp.goError != "" || h.app.lsp.goMissing
				}
				server := h.app.lsp.additional[profile.ID]
				if server == nil {
					return false
				}
				_, opened := server.documents[path]
				return opened || server.error != "" || server.missing
			})
			var startupError string
			var opened bool
			if profile.ID == goLanguageServerID {
				_, opened = h.app.lsp.goDocs[path]
				startupError = h.app.lsp.goError
			} else if server := h.app.lsp.additional[profile.ID]; server != nil {
				_, opened = server.documents[path]
				startupError = server.error
			}
			// Exercise removal even if the upstream process did not start.
			h.app.openSettingsSection(settingsPageLSP)
			h.app.lsp.catalogQuery = profile.Name
			h.refresh()
			remove := "Remove managed " + profile.Name
			scrollSettingIntoView(t, h.tester, h.refresh, remove)
			if err := h.tester.Click(remove); err != nil {
				t.Fatal(err)
			}
			if h.app.confirm == nil {
				t.Fatal("removal confirmation was not shown")
			}
			h.refresh()
			if err := h.tester.Click("Continue"); err != nil {
				t.Fatal(err)
			}
			h.waitFor(t, "managed removal", func() bool { return !h.app.lsp.uninstalling[profile.ID] })
			if _, err := os.Stat(installed.Managed.Root); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the managed directory was not removed: %v", err)
			}
			if saved := loadAppSettings(h.app.pathUserData).LanguageServers[profile.ID]; saved.Managed != nil || !saved.Disabled {
				t.Errorf("removal was not persisted: %#v", saved)
			}
			if !opened {
				t.Errorf("the editor did not open %s with %s: %s", path, profile.Name, startupError)
			}
		})
	}
}
