package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestHostingToolPathsDialogSavesAndApplies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture")
	}
	dir := filepath.Join(t.TempDir(), "Git Tools, local")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	quotedDir := `"` + dir + `"`
	gh := filepath.Join(dir, "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.SetHostingToolPaths(nil) })
	h, _ := menuTestAppWithCalls(t)
	h.app.pathUserData = t.TempDir()

	h.app.openHostingToolPaths()
	h.refresh()
	const help = "Enter executable or folder paths separated by commas. Use double quotes around paths containing commas. SSH workspaces use gh and glab on the remote machine."
	if h.tester.HasText(help) {
		t.Fatal("path instructions are shown before hovering")
	}
	badge, ok := h.tester.Find("gh and glab paths information")
	if !ok {
		t.Fatal("the path dialog has no information badge")
	}
	h.tester.MoveTo(ui.Point{X: badge.X + badge.W/2, Y: badge.Y + badge.H/2})
	h.tester.Advance(time.Second)
	h.refresh()
	if !h.tester.HasText(help) {
		t.Fatal("hovering the information badge did not show the path instructions")
	}
	h.tester.MoveTo(ui.Point{X: 0, Y: 0})
	h.refresh()
	h.tester.Type(`"` + filepath.Join(dir, "missing") + `", ` + quotedDir)
	h.refresh()
	h.refresh()
	if !h.tester.HasText(filepath.Join(dir, "missing") + " · Not found") {
		t.Fatal("the missing entry is not reported")
	}
	if !h.tester.HasText(dir + " · gh") {
		t.Fatal("the folder with gh is not recognized")
	}
	if !h.tester.HasText("gh: " + gh) {
		t.Fatal("the dialog does not show which gh will be used")
	}
	h.clickButton(t, "Save and reload")
	if !h.app.hostingToolPaths.open || h.app.settings.HostingToolPaths != "" {
		t.Fatalf("an invalid entry was saved: open=%v value=%q", h.app.hostingToolPaths.open, h.app.settings.HostingToolPaths)
	}

	h.app.hostingToolPaths.value = `"` + dir
	h.refresh()
	if !h.tester.HasText("Wrap each quoted path in a pair of double quotes.") {
		t.Fatal("the dialog did not report the missing closing quote")
	}
	h.clickButton(t, "Save and reload")
	if !h.app.hostingToolPaths.open || h.app.settings.HostingToolPaths != "" {
		t.Fatal("the dialog accepted an unclosed quoted path")
	}

	h.app.hostingToolPaths.value = quotedDir
	h.refresh()
	h.clickButton(t, "Save and reload")
	if h.app.hostingToolPaths.open || h.app.settings.HostingToolPaths != quotedDir {
		t.Fatalf("open=%v value=%q", h.app.hostingToolPaths.open, h.app.settings.HostingToolPaths)
	}
	if got, err := repository.ResolveHostingProgram("gh"); err != nil || got != gh {
		t.Fatalf("gh = %q, %v; want %q", got, err, gh)
	}
	applyHostingToolPaths(loadAppSettings(h.app.pathUserData))
	if got, err := repository.ResolveHostingProgram("gh"); err != nil || got != gh {
		t.Fatalf("reloaded gh = %q, %v; want %q", got, err, gh)
	}
}
