package app

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func hookGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitHookFixture is a repository with a remote, and a data directory holding
// the settings the Git hooks read.
func gitHookFixture(t *testing.T, list []hooks.Hook) (repo, data string) {
	t.Helper()
	base := t.TempDir()
	repo = filepath.Join(base, "repo")
	origin := filepath.Join(base, "origin.git")
	data = filepath.Join(base, "data")
	hookGit(t, base, "init", "-q", "--bare", "-b", "main", origin)
	hookGit(t, base, "init", "-q", "-b", "main", repo)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hookGit(t, repo, "add", ".")
	hookGit(t, repo, "commit", "-q", "-m", "first")
	hookGit(t, repo, "remote", "add", "origin", origin)
	t.Setenv(datadir.DataDirEnvironment, data)
	t.Setenv(repository.GitHookJudgedEnv, "")
	t.Setenv(repository.GitHookProbeEnv, "")
	t.Setenv(hookAllowEnv, "")
	settings := defaultSettings()
	settings.Hooks = list
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := saveAppSettings(data, settings); err != nil {
		t.Fatal(err)
	}
	previous := openHookTerminal
	openHookTerminal = func() (io.ReadWriter, func()) { return nil, func() {} }
	t.Cleanup(func() { openHookTerminal = previous })
	return repo, data
}

func wordsHook(sev hooks.Severity, event hooks.Event, words ...string) hooks.Hook {
	return hooks.Hook{ID: "t", Name: "No " + words[0], Enabled: true, Severity: sev, Events: []hooks.Event{event},
		Rules: []hooks.Rule{{Targets: []string{hooks.TargetSubject}, Words: words, Message: "Subject says " + words[0]}}}
}

func runHookIn(t *testing.T, dir, name string, stdin string, args ...string) (int, string) {
	t.Helper()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	var out, errOut bytes.Buffer
	code := runGitHook(context.Background(), name, args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String() + errOut.String()
}

func TestGitCommitHookBlocksAndPasses(t *testing.T) {
	repo, data := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPreCommit, "wip")})
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip: half done\n\n# Please enter the commit message\n"), 0o644)
	code, out := runHookIn(t, repo, "commit-msg", "", msg)
	if code != 1 || !strings.Contains(out, "wip") {
		t.Fatalf("a message with wip: code %d\n%s", code, out)
	}
	os.WriteFile(msg, []byte("finish the thing\n"), 0o644)
	if code, out = runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("a clean message: code %d\n%s", code, out)
	}
	// The block was kept for the app's history, the pass too.
	runs := readGitHookRuns(data)
	if len(runs) != 2 || runs[1].Outcome != "Blocked" || runs[1].Source != "Git commit" || runs[0].Outcome != "Passed" {
		t.Fatalf("history = %+v", runs)
	}
}

func TestGitHookStandsAsideForTheAppAndAnswersTheProbe(t *testing.T) {
	repo, _ := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPreCommit, "wip")})
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip\n"), 0o644)
	t.Setenv(repository.GitHookJudgedEnv, "1")
	if code, out := runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("a commit the app ran itself: code %d\n%s", code, out)
	}
	t.Setenv(repository.GitHookJudgedEnv, "")
	t.Setenv(repository.GitHookProbeEnv, "1")
	if code, out := runHookIn(t, repo, "commit-msg", "", msg); code != 0 || !strings.Contains(out, repository.GitHookProbeReply) {
		t.Fatalf("probe: code %d\n%s", code, out)
	}
}

func TestGitCommitHookSkipsRebasesAndMerges(t *testing.T) {
	repo, _ := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPreCommit, "wip")})
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip\n"), 0o644)
	head := hookGit(t, repo, "rev-parse", "HEAD")
	os.WriteFile(filepath.Join(repo, ".git", "MERGE_HEAD"), []byte(head+"\n"), 0o644)
	if code, out := runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("a merge commit: code %d\n%s", code, out)
	}
}

func TestGitHookThatOnlyAsksStopsWhenNoOneIsThere(t *testing.T) {
	repo, _ := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Warn, hooks.EventPreCommit, "wip")})
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip\n"), 0o644)
	code, out := runHookIn(t, repo, "commit-msg", "", msg)
	if code != 1 || !strings.Contains(out, "allow-warnings") {
		t.Fatalf("no terminal: code %d\n%s", code, out)
	}
	t.Setenv(hookAllowEnv, "allow-warnings")
	if code, _ = runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("allowed warnings: code %d", code)
	}
}

func TestGitHooksDoNothingWhenHooksAreOffOrAbsent(t *testing.T) {
	repo, data := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPreCommit, "wip")})
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip\n"), 0o644)
	settings := loadAppSettings(data)
	settings.HooksOff = true
	saveAppSettings(data, settings)
	if code, _ := runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("hooks off: code %d", code)
	}
	// A hook of another stage never opens the repository for a commit.
	settings.HooksOff = false
	settings.Hooks = []hooks.Hook{wordsHook(hooks.Block, hooks.EventPrePush, "wip")}
	saveAppSettings(data, settings)
	if code, _ := runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("only push hooks: code %d", code)
	}
}

func TestGitPrePushHookJudgesTheBranchesAPushSends(t *testing.T) {
	repo, _ := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPrePush, "wip")})
	os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644)
	hookGit(t, repo, "add", ".")
	hookGit(t, repo, "commit", "-q", "-m", "wip stuff")
	head := hookGit(t, repo, "rev-parse", "HEAD")
	url := hookGit(t, repo, "config", "--get", "remote.origin.url")
	line := "refs/heads/main " + head + " refs/heads/main " + zeroHash + "\n"
	code, out := runHookIn(t, repo, "pre-push", line, "origin", url)
	if code != 1 || !strings.Contains(out, "wip") {
		t.Fatalf("push of a wip commit: code %d\n%s", code, out)
	}
	// Deleting a branch and pushing a tag are not judged.
	del := "(delete) " + zeroHash + " refs/heads/old " + head + "\n"
	tag := "refs/tags/v1 " + head + " refs/tags/v1 " + zeroHash + "\n"
	if code, out = runHookIn(t, repo, "pre-push", del+tag, "origin", url); code != 0 {
		t.Fatalf("delete and tag: code %d\n%s", code, out)
	}
}

func TestAHookThatCannotBeReadNeverLocksTheDoor(t *testing.T) {
	repo, data := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPreCommit, "wip")})
	if err := os.WriteFile(filepath.Join(data, settingsFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	msg := filepath.Join(t.TempDir(), "MSG")
	os.WriteFile(msg, []byte("wip\n"), 0o644)
	// Damaged settings fall back to the built-in hooks, which this message passes.
	if code, out := runHookIn(t, repo, "commit-msg", "", msg); code != 0 {
		t.Fatalf("damaged settings: code %d\n%s", code, out)
	}
	if code, _ := runHookIn(t, repo, "commit-msg", ""); code != 0 {
		t.Fatalf("no message file: code %d", code)
	}
}
