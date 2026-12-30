package app

import (
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo/ui"
)

func TestNewSSHProfileDefaultsAndContentHeight(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settingsLoaded = true
	a.openSSHWorkspacePicker()
	a.openSSHProfileForm("")
	draft := a.ssh.profileDraft
	if draft.Username != "root" || draft.AuthMode != sshAuthPassword || draft.DefaultRoot != "/home" || draft.Port != "22" {
		t.Fatalf("new profile defaults=%+v", draft)
	}
	tester := ui.NewTester(a.view, 1280, 1100)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	panel, ok := tester.Find("SSH profiles")
	if !ok {
		t.Fatal("SSH profile form modal missing")
	}
	save, ok := tester.Find("Save SSH profile")
	if !ok {
		t.Fatal("save button missing")
	}
	if gap := panel.Y + panel.H - save.Y - save.H; gap > 50 {
		t.Fatalf("SSH modal leaves %v pixels below content", gap)
	}
	if _, ok := tester.Find("SSH password"); !ok {
		t.Fatal("password field missing for default authentication")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "ssh-profile-content-height", tester)
	}
	small := ui.NewTester(a.view, 800, 500)
	t.Cleanup(small.Close)
	small.Frame()
	bounds, ok := small.Find("Open remote workspace")
	if !ok || bounds.Y < 0 || bounds.Y+bounds.H > 500 {
		t.Fatalf("small-window modal overflows: %+v", bounds)
	}

}

// With no profile yet the picker offers one action, and it sits in the middle
// of the dialog: not in a corner under a line of text.
func TestEmptySSHPickerCentersItsAction(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settingsLoaded = true
	a.openSSHWorkspacePicker()
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	panel, ok := tester.Find("Open remote workspace")
	if !ok {
		t.Fatal("SSH picker missing")
	}
	button, ok := tester.Find("New SSH profile")
	if !ok {
		t.Fatal("New SSH profile button missing")
	}
	panelMiddleX, panelMiddleY := panel.X+panel.W/2, panel.Y+panel.H/2
	buttonMiddleX, buttonMiddleY := button.X+button.W/2, button.Y+button.H/2
	if dx := buttonMiddleX - panelMiddleX; dx < -20 || dx > 20 {
		t.Errorf("button is %v px off the dialog's horizontal centre: panel=%+v button=%+v", dx, panel, button)
	}
	if dy := buttonMiddleY - panelMiddleY; dy < -panel.H/4 || dy > panel.H/4 {
		t.Errorf("button is %v px off the dialog's vertical centre: panel=%+v button=%+v", dy, panel, button)
	}
}

// Open SSH always starts at the profiles. The remote folders come only after
// one is chosen, and Back returns to the list.
func TestSSHPickerChoosesAProfileBeforeItsFolders(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settingsLoaded = true
	a.settings.SSHProfiles = []sshworkspace.Profile{{ID: "server", Name: "Server", Host: "example.test", Username: "git", AuthMode: sshworkspace.AuthAgent, DefaultRoot: "~"}}
	a.openSSHWorkspacePicker()
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if !tester.HasText("Server") || tester.HasText("Remote folder") {
		t.Fatalf("step one must list profiles only: %q", tester.Texts())
	}
	a.selectSSHWorkspaceProfileAndBrowse("server", false)
	redraw()
	tester.Frame()
	if !tester.HasText("Remote folder") {
		t.Fatalf("choosing a profile must show its folders: %q", tester.Texts())
	}
	panel, _ := tester.Find("Open remote workspace")
	back, ok := tester.Find("Back")
	if !ok || back.Y > panel.Y+40 || back.X > panel.X+60 {
		t.Fatalf("Back must sit at the dialog's top-left: panel=%+v back=%+v", panel, back)
	}
	if err := tester.Click("Back"); err != nil {
		t.Fatalf("go back to the profiles: %v", err)
	}
	redraw()
	tester.Frame()
	if tester.HasText("Remote folder") || a.ssh.workspaceProfileID != "" {
		t.Fatalf("Back must return to the profile list: id=%q %q", a.ssh.workspaceProfileID, tester.Texts())
	}
}
