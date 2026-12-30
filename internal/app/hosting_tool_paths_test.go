package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gh and glab have a dialog each; what one saves leaves the other alone.
func TestHostingToolPathDialogSavesAndApplies(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Git Tools, local")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	gh, glab := filepath.Join(dir, "gh"+suffix), filepath.Join(dir, "glab"+suffix)
	for _, path := range []string{gh, glab} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { repository.SetHostingToolPaths(nil) })
	h, _ := menuTestAppWithCalls(t)
	h.app.pathUserData = t.TempDir()

	h.app.openHostingToolPath("gh")
	h.refresh()
	h.tester.Type(filepath.Join(dir, "missing"))
	h.refresh()
	h.refresh()
	if !h.tester.HasText("gh path") || !h.tester.HasText("Not found") {
		t.Fatalf("the missing entry is not reported: %q", h.texts())
	}
	h.clickButton(t, "Save and reload")
	if !h.app.hostingToolPaths.open || h.app.settings.HostingToolPaths != "" {
		t.Fatalf("an invalid entry was saved: %q", h.app.settings.HostingToolPaths)
	}
	h.app.hostingToolPaths.value = glab
	h.refresh()
	h.refresh()
	if !h.tester.HasText("The file is not named gh") {
		t.Fatalf("glab is taken for gh: %q", h.texts())
	}

	save := func(program, value string) {
		t.Helper()
		h.app.openHostingToolPath(program)
		h.refresh()
		h.app.hostingToolPaths.value = value
		h.refresh()
		h.clickButton(t, "Save and reload")
		if h.app.hostingToolPaths.open {
			t.Fatalf("%s = %q was not saved: %q", program, value, h.texts())
		}
	}
	runs := func(program, want string) {
		t.Helper()
		if got := h.app.hostingToolEntry(program); !strings.EqualFold(got, want) {
			t.Fatalf("%s = %q; want %q (%q)", program, got, want, h.app.settings.HostingToolPaths)
		}
	}
	// A path copied from the file manager comes in quotes.
	save("gh", `"`+gh+`"`)
	runs("gh", gh)
	runs("glab", "")
	save("glab", dir)
	runs("gh", gh)
	runs("glab", glab)
	applyHostingToolPaths(loadAppSettings(h.app.pathUserData))
	if got, err := repository.ResolveHostingProgram("glab"); err != nil || !strings.EqualFold(got, glab) {
		t.Fatalf("reloaded glab = %q, %v; want %q", got, err, glab)
	}
	save("gh", "")
	runs("gh", "")
	runs("glab", glab)
}
