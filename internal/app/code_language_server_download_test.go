package app

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func openCodeLanguageServersPopover(t *testing.T, h *harness) {
	t.Helper()
	button, found := h.tester.Find("Language servers")
	if !found {
		t.Fatalf("the editor has no Language servers menu: %q", h.texts())
	}
	h.tester.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	h.refresh()
}

func TestEditorDownloadMenuRecommendsTheServerForEachSupportedFile(t *testing.T) {
	originalLookPath := languageServerLookPath
	t.Cleanup(func() { languageServerLookPath = originalLookPath })
	languageServerLookPath = func(program string) (string, error) {
		if program == "basedpyright-langserver" {
			// A copy on PATH does not change the Python default.
			return program, nil
		}
		return "", exec.ErrNotFound
	}
	a := newApp(fakeOpener{})
	a.code.documents = make(map[string]*codeDocument)
	h := &harness{app: a}
	h.tester = ui.NewTester(func() {
		newUI()
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(a.codeLanguageServersButton)
	}, 680, 320)
	t.Cleanup(h.tester.Close)
	for _, profile := range languageServerProfiles {
		if profile.OfferWhenConfigured {
			continue
		}
		t.Run(profile.ID, func(t *testing.T) {
			h.tester.MoveTo(ui.Point{X: 20, Y: 280})
			path := languageServerOfferTestFile(profile)
			a.code.documents[path] = &codeDocument{path: path, loaded: true}
			a.code.active = path
			h.refresh()
			// A server that cannot be downloaded and is not installed leaves
			// only the way into the settings.
			if !languageServerInstallable(profile.ID) {
				if _, found := h.tester.Find("Configure language servers"); !found {
					t.Fatalf("no settings button for %s: %q", profile.Name, h.texts())
				}
				if _, found := h.tester.Find("Language servers"); found {
					t.Fatalf("a menu appeared for %s, which cannot be downloaded", profile.Name)
				}
				return
			}
			openCodeLanguageServersPopover(t, h)
			if _, found := h.tester.Find("Download " + profile.Name); !found {
				t.Fatalf("no matching Download action for %s: %q", profile.Name, h.texts())
			}
			for _, other := range languageServerProfiles {
				if other.ID != profile.ID {
					if _, found := h.tester.Find("Download " + other.Name); found {
						t.Fatalf("download for %s appeared while editing a %s file", other.Name, profile.Name)
					}
				}
			}
			h.tester.Key(0, ui.KeyEscape)
			h.refresh()
		})
	}
	requireClean(t, h.tester)
}

func TestEditorDownloadMenuStartsTheTyInstaller(t *testing.T) {
	originalLookPath, originalInstall := languageServerLookPath, performLanguageServerInstall
	t.Cleanup(func() { languageServerLookPath, performLanguageServerInstall = originalLookPath, originalInstall })
	languageServerLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	started, finish := make(chan string, 1), make(chan struct{})
	finished := false
	t.Cleanup(func() {
		if !finished {
			close(finish)
		}
	})
	performLanguageServerInstall = func(profile languageServerProfile, dataDir string) (languageServerInstallation, error) {
		started <- profile.ID
		<-finish
		return languageServerInstallation{}, errors.New("test download failed")
	}
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"module.pyi": "value: int\n"})
	openRealCodeDocument(t, h, "module.pyi")
	h.tester.Advance(13 * time.Second)
	openCodeLanguageServersPopover(t, h)
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "editor-lsp-download-ty", h.tester)
	}
	if err := h.tester.Click("Download ty"); err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-started:
		if id != "ty" {
			t.Fatalf("the Download button started %s, want ty", id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the Download button did not start an installer")
	}
	h.refresh()
	if !h.tester.HasText("Installing…") {
		t.Fatalf("the menu did not show the installation in progress: %q", h.texts())
	}
	close(finish)
	finished = true
	h.waitFor(t, "the installer to finish", func() bool { return !h.app.lsp.installing["ty"] })
	h.tester.MoveTo(ui.Point{X: 5, Y: 5})
	openCodeLanguageServersPopover(t, h)
	if _, found := h.tester.Find("Download ty"); !found {
		t.Fatal("the download could not be retried after the installer failed")
	}
}

func TestEditorDownloadMenuCanUseTheInstalledPythonServer(t *testing.T) {
	originalLookPath, originalConnect := languageServerLookPath, connectLanguageServer
	t.Cleanup(func() { languageServerLookPath, connectLanguageServer = originalLookPath, originalConnect })
	languageServerLookPath = func(program string) (string, error) {
		if program == "ty" {
			return program, nil
		}
		return "", exec.ErrNotFound
	}
	connection := newFakeLanguageServerConnection()
	connectLanguageServer = func(languageServerLaunch) (languageServerConnection, error) {
		return connection, nil
	}
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	t.Cleanup(h.app.stopAdditionalLanguageServers)
	useRealCodeWorkspace(t, h, map[string]string{"main.py": "print(42)\n"})
	openRealCodeDocument(t, h, "main.py")
	h.tester.Advance(13 * time.Second)
	openCodeLanguageServersPopover(t, h)
	if _, found := h.tester.Find("Download ty"); !found {
		t.Fatal("the managed download option is missing for the installed system server")
	}
	if err := h.tester.Click("Enable ty"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the existing Python server to connect", func() bool {
		server := h.app.lsp.additional["ty"]
		return server != nil && server.connection == connection
	})
	if saved := loadAppSettings(h.app.pathUserData).LanguageServers["ty"]; saved.Disabled || saved.Managed != nil {
		t.Fatalf("enabling the system copy saved unexpected settings: %#v", saved)
	}
}
