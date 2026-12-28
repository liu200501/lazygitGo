package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Git itself says each of these, so that a change of its words is noticed.
func TestGitsRefusalsAreExplained(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("LC_ALL", "C")
	t.Setenv("GIT_EDITOR", "true")
	root := t.TempDir()
	dir := filepath.Join(root, "r")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) { t.Helper(); runGitIn(t, dir, args...) }
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(name, text string) {
		t.Helper()
		write(name, text)
		git("add", name)
		git("commit", "-qm", name+" "+strings.TrimSpace(text))
	}
	h := menuTestApp(t)
	expect := func(title string, args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", dir}, args...)...)
		output, err := command.CombinedOutput()
		if err == nil {
			t.Errorf("git %v did not fail: %s", args, output)
			return
		}
		toast, ok := h.app.gitFailureToast(fmt.Errorf("the action: %w", errors.New(string(output))), func() {})
		if !ok || toast.title != title {
			t.Errorf("git %v: got %q, want %q, for:\n%s", args, toast.title, title, output)
		}
	}
	const (
		dirty, untracked = "Uncommitted changes are in the way", "Untracked files are in the way"
		conflicts, busy  = "Resolve the conflicts first", "Another operation is not finished"
		gone, taken      = "Git cannot find it any more", "That name is already taken"
	)
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "t@example.com")
	expect("There is no commit yet", "stash")
	commit("a.txt", "1\n")
	git("checkout", "-qb", "other")
	commit("a.txt", "2\n")
	commit("n.txt", "x\n")
	git("checkout", "-q", "main")
	commit("a.txt", "3\n")

	write("a.txt", "dirty\n")
	for _, args := range [][]string{{"checkout", "other"}, {"merge", "other"}, {"cherry-pick", "other~1"}, {"revert", "HEAD"}, {"rebase", "other"}, {"reset", "--keep", "other"}} {
		expect(dirty, args...)
	}
	git("checkout", "-qf")
	write("n.txt", "mine\n")
	expect(untracked, "checkout", "other")
	expect(untracked, "merge", "other")
	if err := os.Remove(filepath.Join(dir, "n.txt")); err != nil {
		t.Fatal(err)
	}

	_ = exec.Command("git", "-C", dir, "merge", "other").Run()
	for _, args := range [][]string{{"commit", "-m", "x"}, {"checkout", "other"}, {"merge", "other"}, {"rebase", "other"}, {"cherry-pick", "other"}, {"stash"}} {
		expect(conflicts, args...)
	}
	git("merge", "--abort")
	_ = exec.Command("git", "-C", dir, "rebase", "other").Run()
	expect(busy, "rebase", "other")
	expect(busy, "switch", "other")
	git("rebase", "--abort")

	expect("Nothing to commit", "commit", "-m", "x")
	expect("This commit changes nothing here", "cherry-pick", "HEAD")
	git("cherry-pick", "--abort")
	git("tag", "v1")
	expect(taken, "tag", "v1")
	expect(taken, "branch", "other")
	expect("Git does not allow that name", "branch", "a..b")
	expect("The name clashes with another branch", "branch", "main/x")
	worktree := filepath.Join(root, "wt")
	git("worktree", "add", "-q", worktree, "other")
	expect("Another worktree uses this branch", "checkout", "other")
	expect("Another worktree uses this branch", "branch", "-D", "other")
	if err := os.WriteFile(filepath.Join(worktree, "z"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	expect("The worktree has uncommitted work", "worktree", "remove", worktree)
	git("worktree", "lock", worktree)
	expect("The worktree is locked", "worktree", "remove", worktree)
	expect("The branches have diverged", "merge", "--ff-only", "other")
	expect("Git does not know who you are", "-c", "user.useConfigOnly=true", "-c", "user.name=", "-c", "user.email=", "commit", "--allow-empty", "-m", "x")
	expect("Git could not sign it", "-c", "gpg.program=no-such-gpg", "commit", "-S", "--allow-empty", "-m", "x")
	for _, args := range [][]string{{"checkout", "nope"}, {"merge", "nope"}, {"cherry-pick", "deadbeef"}} {
		expect(gone, args...)
	}
	expect("The branch has commits found nowhere else", "branch", "-d", func() string { git("branch", "spare", "other"); return "spare" }())
	git("merge", "-q", "-s", "ours", "other", "-m", "m")
	expect("This is a merge commit", "revert", "HEAD")
	write(".git/info/exclude", "ignored\n")
	write("ignored", "")
	expect("The file is ignored", "add", "ignored")
	write("patch", "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-zzz\n+y\n")
	expect("The change no longer fits the file", "apply", "patch")
	expect("This Git is too old for that", "pull", "--no-such-option")
	remote := filepath.Join(root, "remote")
	git("init", "-q", "--bare", remote)
	git("remote", "add", "origin", remote)
	expect("The branch is gone from the remote", "fetch", "origin", "nope")
	expect("The branch is gone from the remote", "push", "origin", ":nope")
}

func TestGitFailuresThatNeedAServerOrASystemAreExplained(t *testing.T) {
	h := menuTestApp(t)
	for message, title := range map[string]string{
		"pull: error: RPC failed; curl 56 Recv failure\nfatal: early EOF":                                              "The connection to the remote broke off",
		"fetch: fatal: unable to access 'https://x/': SSL certificate problem: unable to get local issuer certificate": "The server's certificate is not trusted",
		"checkout: error: unable to create file a/b: Filename too long":                                                "A path is too long for this system",
		"checkout: error: unable to unlink old 'a.dll': Invalid argument":                                              "A file is in use",
		"commit: fatal: sha1 file 'x' write error: No space left on device":                                            "Git could not write to the disk",
		"status: error: object file .git/objects/aa/bb is empty\nfatal: loose object aabb is corrupt":                  "The repository's data is damaged",
		"checkout: git-lfs filter-process: git-lfs: command not found":                                                 "Git LFS is missing",
		"push: a linter said\nerror: failed to push some refs to 'x'":                                                  "The push was stopped",
		"apply stash: CONFLICT (content): Merge conflict in a.txt":                                                     "The stash conflicts with your files",
	} {
		if toast, ok := h.app.gitFailureToast(errors.New(message), func() {}); !ok || toast.title != title {
			t.Errorf("%q: got %q, want %q", message, toast.title, title)
		}
	}
	for err, title := range map[error]string{
		repository.ErrPushLeaseRejected: "The remote changed since your last fetch",
		repository.ErrNoUpstream:        "This branch follows no remote branch",
		repository.ErrPromptCancelled:   "Sign-in was cancelled",
		context.DeadlineExceeded:        "Git took too long",
		fmt.Errorf("%w: remote: error: File big.bin is 120.00 MB; this exceeds GitHub's file size limit of 100.00 MB", repository.ErrPushRefused): "A file is too large for the server",
		fmt.Errorf("%w: remote: - Push cannot contain secrets\nremote: GITHUB PUSH PROTECTION", repository.ErrPushRefused):                        "The server found a secret in the commits",
	} {
		if toast, ok := h.app.gitFailureToast(fmt.Errorf("push: %w", err), func() {}); !ok || toast.title != title {
			t.Errorf("%v: got %q, want %q", err, toast.title, title)
		}
	}
	// What is not known, and a conflict to work in, are left to their own notices.
	for _, message := range []string{"run hook: 3 tests failed", "merge branch: CONFLICT (content): Merge conflict in a.txt", "a file that already exists was linted"} {
		if toast, ok := h.app.gitFailureToast(errors.New(message), func() {}); ok {
			t.Errorf("%q was explained as %q", message, toast.title)
		}
	}
}

// A notice names the files in the way, and leads on.
func TestGitFailureNamesTheFiles(t *testing.T) {
	h := menuTestApp(t)
	h.app.notifyError(errors.New("merge branch: error: Your local changes to the following files would be overwritten by merge:\n\ta.txt\n\tb.txt\nPlease commit your changes or stash them before you merge."))
	toast := h.app.pendingToasts[len(h.app.pendingToasts)-1]
	if !strings.HasSuffix(toast.description, "\na.txt\nb.txt") || toast.action != "Stash changes" || len(toast.moreActions) != 2 {
		t.Fatalf("notice = %+v", toast)
	}
}

func TestGitFailuresAreTranslated(t *testing.T) {
	previous := currentLanguage
	t.Cleanup(func() { currentLanguage = previous })
	for _, language := range []string{"zh-Hans", "zh-Hant", "ja", "es", "fr", "ko"} {
		currentLanguage = language
		for _, failure := range slices.Concat(gitFailures(), pushRefusals()) {
			for _, words := range []string{failure.title, failure.description} {
				if tr(words) == words {
					t.Errorf("%s: %q is not translated", language, words)
				}
			}
		}
	}
}
