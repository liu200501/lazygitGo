package container

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A given path wins while it works, and detection takes over when it does not.
func TestGivenEnginePath(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { SetPath(Docker, "") })
	command := filepath.Join(dir, commandName(Docker))
	if _, err := CheckPath(Docker, dir); !errors.Is(err, ErrPathEmptyFolder) {
		t.Errorf("an empty folder: %v", err)
	}
	if _, err := CheckPath(Docker, "docker"); !errors.Is(err, ErrPathMissing) {
		t.Errorf("a bare name: %v", err)
	}
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{dir, command, `"` + command + `"`} {
		SetPath(Docker, entry)
		if found, ok := Find(Docker); !ok || found != command {
			t.Errorf("given %q: %q, %v", entry, found, ok)
		}
	}
	SetPath(Docker, filepath.Join(dir, "gone"))
	found, ok := Find(Docker)
	detected, detectedOK := Detect(Docker)
	if found != detected || ok != detectedOK {
		t.Errorf("a path that is gone: %q, %v; detected %q, %v", found, ok, detected, detectedOK)
	}
}

// Every system is searched in absolute folders only, its usual ones among them.
func TestInstallFolders(t *testing.T) {
	home := t.TempDir()
	env := func(name string) string {
		if name == "ProgramData" {
			return ""
		}
		return filepath.Join(home, name)
	}
	perUser := filepath.Join(home, "LOCALAPPDATA", "Programs", "DockerDesktop", "resources", "bin")
	if !slices.Contains(installFolders("windows", home, env), perUser) {
		t.Errorf("windows: Docker Desktop for one user is not searched")
	}
	for goos, want := range map[string]string{
		"darwin":  "/Applications/Docker.app/Contents/Resources/bin",
		"linux":   "/snap/bin",
		"windows": filepath.Join(home, "scoop", "shims"),
	} {
		folders := installFolders(goos, home, env)
		// Fixed folders keep their slashes on Windows; joined ones do not.
		same := func(folder string) bool { return filepath.ToSlash(folder) == filepath.ToSlash(want) }
		if !slices.ContainsFunc(folders, same) {
			t.Errorf("%s: no %s in %q", goos, want, folders)
		}
		for _, folder := range folders {
			if strings.Contains(folder, "chocolatey") {
				t.Errorf("%s: a folder under an unset variable: %q", goos, folder)
			}
		}
	}
}
