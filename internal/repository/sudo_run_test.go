//go:build !windows

package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A stand-in for sudo: it reads the password from standard input, as `sudo -S`
// does, refuses a wrong one, and otherwise runs the command after "--".
const fakeSudo = `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_SUDO_ARGS"
read password
if [ "$password" != "secret" ]; then
  echo "Sorry, try again." >&2
  exit 1
fi
while [ "$1" != "--" ]; do shift; done
shift
exec "$@"
`

func TestRunGitWithSudoSendsThePasswordOnlyToStandardInput(t *testing.T) {
	dir, session := mergeMethodFixture(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte(fakeSudo), 0o755); err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(bin, "args")
	t.Setenv("FAKE_SUDO_ARGS", argsFile)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := session.RunGitWithSudo(ctx, []string{"clean", "-fd"}, "wrong"); !errors.Is(err, ErrSudoPassword) {
		t.Fatalf("a wrong password error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.txt")); err != nil {
		t.Fatal("a wrong password must not run the command")
	}
	if _, err := session.RunGitWithSudo(ctx, []string{"clean", "-fd"}, "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.txt")); !os.IsNotExist(err) {
		t.Fatal("the command did not run with the right password")
	}
	recorded, _ := os.ReadFile(argsFile)
	if strings.Contains(string(recorded), "secret") {
		t.Fatalf("the password reached sudo's arguments: %q", recorded)
	}
	if _, err := session.RunGitWithSudo(ctx, []string{"-c", "core.pager=evil", "status"}, "secret"); err == nil {
		t.Fatal("an option in place of a git subcommand must be refused")
	}
}
