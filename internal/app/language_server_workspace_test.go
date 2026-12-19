package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestRustWorkspaceLinksNestedProjectsAndLooseFiles(t *testing.T) {
	root := t.TempDir()
	for _, relative := range []string{"apps/native/Cargo.toml", "apps/native/src/main.rs", "samples/loose.rs"} {
		full := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	options := rustLanguageServerInitializationOptions(root, nil, []string{"apps/native/src/main.rs", "samples/loose.rs"})
	want := []string{filepath.Join(root, "apps", "native", "Cargo.toml"), filepath.Join(root, "samples", "loose.rs")}
	if !reflect.DeepEqual(options["linkedProjects"], want) {
		t.Fatalf("Rust projects=%#v, want %v", options, want)
	}
	loose := rustLanguageServerInitializationOptions(root, nil, []string{"samples/loose.rs"})
	if loose["checkOnSave"] != false {
		t.Fatal("standalone Rust requires nightly cargo checks")
	}
}

func TestRustWorkspaceDeduplicatesCargoMembersBesideAnIndependentWorkspace(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("Cargo is not installed")
	}
	root := t.TempDir()
	openFiles := writeRustCargoWorkspaceFixture(t, root)
	want := []string{filepath.Join(root, "Cargo.toml"), filepath.Join(root, "exercises", "Cargo.toml")}
	got := rustLanguageServerInitializationOptions(root, nil, openFiles)["linkedProjects"]
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("linked Cargo workspaces = %v, want %v", got, want)
	}
}

func TestRustWorkspaceResolutionToleratesSlowCargoCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the delayed Cargo fixture is a shell script")
	}
	cargo, err := exec.LookPath("cargo")
	if err != nil {
		t.Skip("Cargo is not installed")
	}
	root := t.TempDir()
	openFiles := writeRustCargoWorkspaceFixture(t, root)
	t.Setenv("LAZYGITGO_TEST_REAL_CARGO", cargo)
	slowCargo := filepath.Join(t.TempDir(), "cargo")
	if err := os.WriteFile(slowCargo, []byte("#!/bin/sh\nsleep 1.1\nexec \"$LAZYGITGO_TEST_REAL_CARGO\" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := languageServerLookPath
	languageServerLookPath = func(program string) (string, error) {
		if program == "cargo" {
			return slowCargo, nil
		}
		return previous(program)
	}
	defer func() { languageServerLookPath = previous }()

	want := []string{filepath.Join(root, "Cargo.toml"), filepath.Join(root, "exercises", "Cargo.toml")}
	got := rustLanguageServerInitializationOptions(root, nil, openFiles)["linkedProjects"]
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("linked Cargo workspaces with slow Cargo = %v, want %v", got, want)
	}
}

func writeRustCargoWorkspaceFixture(t *testing.T, root string) []string {
	t.Helper()
	writeCodeTestFile(t, root, "Cargo.toml", "[workspace]\nmembers = [\"one\", \"two\"]\n")
	for _, crate := range []string{"one", "two", "exercises"} {
		manifest := "[package]\nname = \"" + crate + "\"\nversion = \"0.1.0\"\n"
		if crate == "exercises" {
			manifest += "[workspace]\n"
		}
		writeCodeTestFile(t, root, crate+"/Cargo.toml", manifest)
		writeCodeTestFile(t, root, crate+"/src/lib.rs", "pub fn example() {}\n")
	}
	return []string{"one/src/lib.rs", "two/src/lib.rs", "exercises/src/lib.rs"}
}

func TestManagedLanguageServerDeduplicatesWorkspaceErrors(t *testing.T) {
	h := menuTestApp(t)
	profile, _ := languageServerProfileByID("rust")
	server := &managedLanguageServer{profile: profile, sequence: 1}
	h.app.lsp.additional = map[string]*managedLanguageServer{"rust": server}
	raw, _ := json.Marshal(map[string]any{"type": 1, "message": "Failed to discover workspace. Failed to load workspaces."})
	for range 2 {
		h.app.handleManagedLanguageServerNotification(server, 1, "window/showMessage", raw)
		h.updates.waitForUpdate(t)
	}
	if len(h.app.pendingToasts) != 1 {
		t.Fatalf("duplicate workspace notifications=%d", len(h.app.pendingToasts))
	}
}
