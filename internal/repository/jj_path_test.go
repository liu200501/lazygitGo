package repository

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// A given jj wins while it works, and detection takes over when it does not.
func TestGivenJJPath(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { SetJJPath("") })
	name := "jj"
	if runtime.GOOS == "windows" {
		name = "jj.exe"
	}
	command := filepath.Join(dir, name)
	if _, err := CheckJJPath(dir); !errors.Is(err, ErrJJPathEmptyFolder) {
		t.Errorf("an empty folder: %v", err)
	}
	if _, err := CheckJJPath("jj"); !errors.Is(err, ErrJJPathMissing) {
		t.Errorf("a bare name: %v", err)
	}
	if err := os.WriteFile(command, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{dir, command, `"` + command + `"`} {
		SetJJPath(entry)
		if got := jjProgram(); got != command {
			t.Errorf("given %q: %q", entry, got)
		}
	}
	SetJJPath(filepath.Join(dir, "gone"))
	want, ok := DetectJJ()
	if !ok {
		want = "jj"
	}
	if got := jjProgram(); got != want {
		t.Errorf("a path that is gone: %q, want %q", got, want)
	}
}

// Windows package managers are searched, and nothing under an unset variable.
func TestWindowsToolDirectories(t *testing.T) {
	home := t.TempDir()
	env := func(name string) string {
		if name == "ProgramData" {
			return ""
		}
		return filepath.Join(home, name)
	}
	got := hostingToolDirectories("windows", home, env)
	want := []string{
		filepath.Join(home, "LOCALAPPDATA", "Microsoft", "WinGet", "Links"),
		filepath.Join(home, "scoop", "shims"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
