package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Git setup lists the tools, says which path wins, and opens a dialog
// for each on top of itself.
func TestHostingToolRows(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	t.Cleanup(func() { repository.SetJJPath("") })
	h.app.openGitReady(gitReadyGit)
	h.refresh()
	h.refresh()
	for _, want := range []string{"GitHub CLI (gh)", "GitLab CLI (glab)", "git-lfs", "Jujutsu (jj)"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q: %q", want, h.texts())
		}
	}
	issueShot(t, h, "hosting-tools")

	name := "jj"
	if runtime.GOOS == "windows" {
		name = "jj.exe"
	}
	command := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.tester.Click("Set jj path"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	// It opens over the settings, which stay.
	if !h.app.jjPathDialog.open || !h.tester.HasText("Command-line tools") {
		t.Fatalf("the second dialog: %q", h.texts())
	}
	h.app.jjPathDialog.value = command
	h.refresh()
	issueShot(t, h, "hosting-jj-path")
	if err := h.tester.Click("Save"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if h.app.jjPathDialog.open || h.app.settings.JJPath != command {
		t.Fatalf("not saved: %q", h.app.settings.JJPath)
	}
	if !h.tester.HasText("Custom") || !h.tester.HasText(command) {
		t.Errorf("the row does not show the chosen path: %q", h.texts())
	}
	issueShot(t, h, "hosting-tools-custom")
}

// A tool installed while the app runs is found without a restart: by the button,
// and when the window comes back to the front.
func TestToolsAreFoundAfterTheyAreInstalled(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	name := "glab"
	if runtime.GOOS == "windows" {
		name = "glab.exe"
	}
	// Nothing on this computer counts.
	folder := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	for _, variable := range []string{"LOCALAPPDATA", "ProgramData", "USERPROFILE", "HOME"} {
		t.Setenv(variable, t.TempDir())
	}
	refresh := refreshToolPath
	t.Cleanup(func() { refreshToolPath = refresh })
	refreshToolPath = func() { _ = os.Setenv("PATH", folder) }
	h.app.openGitReady(gitReadyGit)
	h.refresh()
	h.refresh()
	command := filepath.Join(folder, name)
	if _, err := repository.ResolveHostingProgramWith("glab", nil); err == nil {
		t.Skip("glab is in a fixed folder of this computer")
	}
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if h.tester.HasText(command) {
		t.Fatal("glab is there before it was looked for")
	}
	if err := h.tester.Click("Look for the tools again"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "glab", func() bool { return !h.app.gitReady.toolsReading })
	h.refresh()
	if !h.tester.HasText(command) || !h.tester.HasText("Command-line tools checked again") {
		t.Fatalf("glab is not found: %q", h.texts())
	}
	if h.tester.HasText("Git action failed") {
		t.Fatal("pull requests nobody opened are loaded")
	}
	issueShot(t, h, "hosting-tools-refreshed")

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}
	h.app.gitReady.read, h.app.gitReady.reading = true, false
	h.app.recheckGitReady()
	h.waitFor(t, "the look on return", func() bool { return !h.app.gitReady.toolsReading })
	h.refresh()
	if h.tester.HasText(command) {
		t.Fatal("coming back to the window does not look again")
	}
}

// Many configurations scroll with the tab; adding one stays in sight.
func TestHostingListWithManyConfigurations(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	for i := range 20 {
		h.app.settings.HostingAccounts = append(h.app.settings.HostingAccounts, hostingAccount{
			ID: fmt.Sprintf("host-%d", i), Name: fmt.Sprintf("team-%02d", i), Provider: hostingProviderGitHub,
			URL: fmt.Sprintf("https://github.com/team/repo-%02d", i),
		})
	}
	h.app.openHostingAccess()
	h.refresh()
	h.refresh()
	issueShot(t, h, "hosting-many")
	for _, want := range []string{"Add server", "SSH keys", "Close Git setup"} {
		if !testControlFullyVisible(h.tester, want) {
			t.Errorf("%q is out of reach", want)
		}
	}
}
