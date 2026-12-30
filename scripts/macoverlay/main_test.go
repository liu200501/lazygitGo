package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// The overlay still applies to the toolchain in use: a new Go that changed the
// release fails here rather than building without it.
func TestTheOverlayAppliesToThisToolchain(t *testing.T) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Skip("no go command:", err)
	}
	overlay, err := write(strings.TrimSpace(string(out)), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listing, err := os.ReadFile(overlay)
	if err != nil || !strings.Contains(string(listing), "mem_darwin.go") {
		t.Fatalf("overlay = %q, %v (%s)", listing, err, runtime.Version())
	}
}

func TestAnUnknownRuntimeIsRefused(t *testing.T) {
	if _, err := patch("func sysUnusedOS() {}"); err == nil {
		t.Fatal("a runtime without the replaced code was accepted")
	}
}
