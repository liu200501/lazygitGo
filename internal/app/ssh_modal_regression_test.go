package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

func TestSSHHostKeyModalKeepsParentOpen(t *testing.T) {
	for _, parent := range []string{"workspace", "settings"} {
		for _, action := range []string{"trust", "cancel", "escape"} {
			t.Run(parent+"/"+action, func(t *testing.T) {
				a := newApp(fakeOpener{})
				a.settingsLoaded = true
				a.settings.SSHProfiles = []sshworkspace.Profile{{ID: "server", Name: "Server", Host: "example.test", Username: "git", AuthMode: sshworkspace.AuthAgent, DefaultRoot: "~"}}
				if parent == "workspace" {
					a.openSSHWorkspacePicker()
				} else {
					a.openSettings()
					a.settingsUI.page = settingsPageSSHProfiles
				}
				prompt := &sshHostKeyPrompt{info: sshworkspace.HostKeyInfo{Address: "example.test:22", FingerprintSHA256: "SHA256:test"}, response: make(chan bool, 1)}
				a.ssh.hostKeyPrompt = prompt
				tester := ui.NewTester(a.view, 1280, 800)
				t.Cleanup(tester.Close)
				redraw()
				tester.Frame()
				switch action {
				case "trust":
					if err := tester.Click("Trust new host"); err != nil {
						t.Fatal(err)
					}
				case "cancel":
					if err := tester.Click("Cancel connection"); err != nil {
						t.Fatal(err)
					}
				case "escape":
					tester.Key(0, ui.KeyEscape)
				}
				redraw()
				tester.Frame()
				select {
				case accepted := <-prompt.response:
					if accepted != (action == "trust") {
						t.Fatalf("accepted = %v for %s", accepted, action)
					}
				default:
					t.Fatal("host-key response was not delivered")
				}
				// The child disappears and the parent's controls return on later builds.
				redraw()
				tester.Frame()
				redraw()
				tester.Frame()
				if a.ssh.hostKeyPrompt != nil {
					t.Fatal("host-key dialog remained open")
				}
				if parent == "workspace" && !a.ssh.workspaceOpen {
					t.Fatal("host-key action closed the workspace picker")
				}
				if parent == "settings" && !a.settingsUI.open {
					t.Fatal("host-key action closed Settings")
				}
			})
		}
	}
}

// A remote folder known to hold no Git repository opens in the Editor from the
// first frame: its opening view has no sidebar of repository pages and shows the
// Editor's placeholders. A repository keeps the usual opening view.
func TestOpeningPlainRemoteFolderShowsTheEditorOnly(t *testing.T) {
	a := newApp(fakeOpener{})
	a.openPlainNext = true
	preview := a.newOpeningPreview("ssh://server/home/test")
	if !preview.plain {
		t.Fatalf("a folder known not to be Git did not open as a plain one: %+v", preview)
	}
	if a.openPlainNext {
		t.Fatal("the hint outlived the open it was for")
	}
	if a.openingSection(preview) != sectionCode {
		t.Fatal("the opening view of a plain folder is not the Editor's")
	}
	if other := a.newOpeningPreview("ssh://server/home/test"); other.plain {
		t.Fatal("an ordinary open was treated as a plain folder")
	}
}
