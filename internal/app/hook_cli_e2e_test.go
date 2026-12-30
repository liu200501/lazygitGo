package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// TestInstalledGitHooksStopRealGitCommands runs real git against hook files the
// installer wrote and a built lazygitGo. It needs the binary, so it only runs
// when LAZYGITGO_E2E_BIN names one:
//
//	go build -o /tmp/lazygitgo ./cmd/lazygitGo && LAZYGITGO_E2E_BIN=/tmp/lazygitgo go test ./internal/app -run InstalledGitHooks
func TestInstalledGitHooksStopRealGitCommands(t *testing.T) {
	bin := os.Getenv("LAZYGITGO_E2E_BIN")
	if bin == "" {
		t.Skip("LAZYGITGO_E2E_BIN is not set")
	}
	repo, data := gitHookFixture(t, []hooks.Hook{
		wordsHook(hooks.Block, hooks.EventPreCommit, "wip"),
		{ID: "left-out", Name: "No other", Enabled: true, Severity: hooks.Block, Events: []hooks.Event{hooks.EventPreCommit},
			Rules: []hooks.Rule{{Targets: []string{hooks.TargetSubject}, Words: []string{"other"}}}},
		{ID: "p", Name: "No ship", Enabled: true, Severity: hooks.Block, Events: []hooks.Event{hooks.EventPrePush},
			Rules: []hooks.Rule{{Targets: []string{hooks.TargetSubject}, Words: []string{"ship"}}}},
	})
	hookGit(t, repo, "push", "-q", "-u", "origin", "main")
	session, err := repository.Opener{}.Open(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	git := session.(repository.GitHookSession)
	// Only the hooks that were put into Git run there; "left-out" stays in the app.
	if err := git.SetGitHooks(context.Background(), bin, repository.GitHookPlan{"commit-msg": {"t"}, "pre-push": {"p"}}); err != nil {
		t.Fatal(err)
	}
	if err := git.VerifyGitHooks(context.Background()); err != nil {
		t.Fatalf("the installed files did not reach the app: %v", err)
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "LAZYGITGO_AGENT_DATA_DIR="+data)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644)
	run("add", ".")
	if out, err := run("commit", "-m", "wip: half"); err == nil || !strings.Contains(out, "wip") {
		t.Fatalf("a wip commit went through: %v\n%s", err, out)
	}
	if out, err := run("commit", "--allow-empty", "-m", "other thing"); err != nil {
		t.Fatalf("a hook that was left out of Git stopped a commit: %v\n%s", err, out)
	}
	if out, err := run("commit", "--allow-empty", "-m", "ship it"); err != nil {
		t.Fatalf("a clean commit was stopped: %v\n%s", err, out)
	}
	if out, err := run("push", "origin", "main"); err == nil || !strings.Contains(out, "ship") {
		t.Fatalf("a push the hook blocks went through: %v\n%s", err, out)
	}
	if out, err := run("push", "--no-verify", "origin", "main"); err != nil {
		t.Fatalf("--no-verify did not skip the hook: %v\n%s", err, out)
	}
	// A commit the app runs itself is not judged twice.
	os.WriteFile(filepath.Join(repo, "c.txt"), []byte("c\n"), 0o644)
	run("add", ".")
	cmd := exec.Command("git", "commit", "-m", "wip from the app")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "LAZYGITGO_AGENT_DATA_DIR="+data, repository.GitHookJudgedEnv+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the app's own commit was judged again: %v\n%s", err, out)
	}
	if err := git.SetGitHooks(context.Background(), bin, repository.GitHookPlan{}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(repo, "d.txt"), []byte("d\n"), 0o644)
	run("add", ".")
	if out, err := run("commit", "-m", "wip again"); err != nil {
		t.Fatalf("a removed hook still stops commits: %v\n%s", err, out)
	}
}
