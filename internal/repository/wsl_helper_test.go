package repository

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestWSLReadOnlyGit(t *testing.T) {
	for line, want := range map[string]bool{
		"status --porcelain":                  true,
		"-c core.quotepath=false log -p":      true,
		"--no-optional-locks diff -- --stdin": true,
		"config --get user.name":              true,
		"symbolic-ref --quiet HEAD":           true,
		"stash list":                          true,
		"worktree list --porcelain":           true,
		"cat-file blob HEAD:a":                true,
		"tag --list -n":                       true,
		"tag v1":                              false,
		"cat-file --batch":                    false,
		"diff --output=x":                     false,
		"config user.name Test":               false,
		"symbolic-ref HEAD refs/heads/x":      false,
		"stash":                               false,
		"stash push":                          false,
		"worktree add x":                      false,
		"remote add a b":                      false,
		"branch -D x":                         false,
		"commit -m status":                    false,
		"push":                                false,
		"-c":                                  false,
	} {
		if got := wslReadOnlyGit(strings.Fields(line)); got != want {
			t.Errorf("read only %q = %v, want %v", line, got, want)
		}
	}
}

// Nothing but a repository inside WSL may start a shell there: not an ordinary
// folder, and no folder at all on macOS or Linux.
func TestWSLHelperOnlyForWSL(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("git", "status")
	cmd.Dir = dir
	routeWSLGit(cmd)
	if _, ran := runWSLCommand(context.Background(), cmd, false); ran {
		t.Fatal("an ordinary folder ran in WSL")
	}
	if _, _, ok := WSLLocation(`\\wsl.localhost\Ubuntu\home`); ok != (runtime.GOOS == "windows") {
		t.Fatalf("a WSL path is one = %v on %s", ok, runtime.GOOS)
	}
}
