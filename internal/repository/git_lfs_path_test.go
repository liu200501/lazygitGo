package repository

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetGitLFSPathPutsTheChosenFolderFirstAndRestores(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-less fake executable")
	}
	t.Setenv("PATH", "/usr/bin"+string(os.PathListSeparator)+"/bin")
	resetToolPath(t)

	dir := t.TempDir()
	program := filepath.Join(dir, "git-lfs")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{program, dir} {
		if err := SetGitLFSPath(entry); err != nil {
			t.Fatalf("SetGitLFSPath(%q): %v", entry, err)
		}
		if got, err := exec.LookPath("git-lfs"); err != nil || got != program {
			t.Fatalf("after %q LookPath = %q, %v", entry, got, err)
		}
		if !strings.HasPrefix(os.Getenv("PATH"), dir+string(os.PathListSeparator)) {
			t.Fatalf("PATH = %q", os.Getenv("PATH"))
		}
	}
	if err := SetGitLFSPath("/definitely/missing"); !errors.Is(err, ErrGitLFSPathMissing) {
		t.Fatalf("missing path error = %v", err)
	}
	if got := os.Getenv("PATH"); strings.Contains(got, dir) {
		t.Fatalf("a bad entry must restore PATH, got %q", got)
	}
	other := filepath.Join(dir, "other")
	_ = os.WriteFile(other, []byte("#!/bin/sh\n"), 0o755)
	if _, err := CheckGitLFSPath(other); !errors.Is(err, ErrGitLFSPathWrongName) {
		t.Fatalf("wrong name error = %v", err)
	}
}
