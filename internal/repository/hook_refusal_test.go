package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestHook(t *testing.T, gitDir, name, body string) {
	t.Helper()
	dir := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A hook may print any words; they are not Git's.
func TestHookOutputIsNotTakenForGitsOwnFailure(t *testing.T) {
	t.Parallel()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, filepath.Dir(remote), "init", "--bare", remote)
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-u", "origin", "main")
	writeHistoryCommit(t, dir, "more.txt", "more\n", "more")
	ctx, gitDir := context.Background(), filepath.Join(dir, ".git")

	for _, said := range []string{"dial tcp 127.0.0.1:5432: connection refused", "want ok, got authentication failed", "! repository not found"} {
		writeTestHook(t, gitDir, "pre-push", "echo '"+said+"' >&2; exit 1")
		err := session.Push(ctx)
		refused, ok := AsHookRefused(err)
		if !ok || !refused.Push || !strings.Contains(err.Error(), said) {
			t.Errorf("%q: not told as a hook's refusal: %v", said, err)
		}
		for _, kind := range []error{ErrAuthentication, ErrRemoteUnreachable, ErrRemoteNotFound} {
			if errors.Is(err, kind) {
				t.Errorf("%q was taken for %v", said, kind)
			}
		}
	}
	// Git LFS signs in from the hook, so that failure is a real one.
	writeTestHook(t, gitDir, "pre-push", "echo 'batch response: Authentication required: sign in' >&2; exit 1")
	if err := session.Push(ctx); !errors.Is(err, ErrAuthentication) {
		t.Errorf("an LFS sign-in failure is lost: %v", err)
	}
	// A hook that passes does not hide what the server says, nor its hook's words.
	writeTestHook(t, gitDir, "pre-push", "echo 'connection refused, retried' >&2; exit 0")
	writeTestHook(t, remote, "pre-receive", "echo 'authentication failed for ticket ABC-1' >&2; exit 1")
	if err := session.Push(ctx); !errors.Is(err, ErrPushRefused) {
		t.Errorf("a server's refusal is not told as one: %v", err)
	}
	// A remote that is gone fails before the hook runs.
	runGit(t, dir, "remote", "set-url", "origin", remote+".gone")
	if err := session.Push(ctx); !errors.Is(err, ErrRemoteNotFound) {
		t.Errorf("a missing remote is not told as one: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "new.txt")
	writeTestHook(t, gitDir, "pre-commit", "echo 'a.go:3: error: Foo already exists' >&2; exit 1")
	for _, amend := range []bool{false, true} {
		if err := session.Commit(ctx, "new", "", amend); err == nil {
			t.Fatal("the hook did not run")
		} else if refused, ok := AsHookRefused(err); !ok || refused.Push {
			t.Errorf("amend %v: not told as a hook's refusal: %v", amend, err)
		}
	}
	// Git's own failure stays Git's although there is a hook.
	writeTestHook(t, gitDir, "pre-commit", "exit 0")
	runGit(t, dir, "config", "commit.gpgsign", "true")
	runGit(t, dir, "config", "gpg.program", "no-such-gpg")
	if err := session.Commit(ctx, "new", "", false); err == nil {
		t.Fatal("signing did not fail")
	} else if _, ok := AsHookRefused(err); ok {
		t.Errorf("a failed signature is told as a hook's refusal: %v", err)
	}
}

func TestPushStackSaysWhichBranchStoppedIt(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	runGit(t, base, "init", "--bare", remote)
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "base.txt", "base\n", "base")
	runGit(t, dir, "remote", "add", "origin", remote)
	for _, name := range []string{"one", "two"} {
		runGit(t, dir, "checkout", "-b", name)
		writeHistoryCommit(t, dir, name+".txt", "1\n", name)
		runGit(t, dir, "push", "-u", "origin", name)
	}
	// Someone else moved two on the server.
	theirs := strings.TrimSpace(gitOutput(t, dir, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "theirs"))
	runGit(t, dir, "push", "origin", theirs+":refs/heads/two")
	for _, name := range []string{"one", "two"} {
		runGit(t, dir, "checkout", name)
		writeHistoryCommit(t, dir, name+"-2.txt", "2\n", name+" 2")
	}
	err := session.PushStack(context.Background(), []string{"one", "two"})
	var stack *StackPushError
	if !errors.As(err, &stack) || stack.Branch != "two" || strings.Join(stack.Pushed, ",") != "one" || !errors.Is(err, ErrPushRejected) {
		t.Fatalf("got %#v: %v", stack, err)
	}
}

func TestCloneFailuresAreClassified(t *testing.T) {
	root := t.TempDir()
	address := func(path string) string { return "file:///" + strings.TrimPrefix(filepath.ToSlash(path), "/") }
	clone := func(options CloneOptions) error {
		t.Helper()
		err := cloneRepository(context.Background(), options, nil, true)
		var failed *CloneError
		if !errors.As(err, &failed) {
			t.Fatalf("not a CloneError: %v", err)
		}
		if failed.Output == "" || strings.Contains(failed.Output, "Cloning into") || strings.Contains(failed.Output, "Receiving objects") {
			t.Errorf("the output is not Git's reason alone: %q", failed.Output)
		}
		return err
	}
	if err := clone(CloneOptions{URL: address(filepath.Join(root, "none.git")), Destination: filepath.Join(root, "a")}); !errors.Is(err, ErrRemoteNotFound) {
		t.Errorf("missing repository: %v", err)
	}

	source, destination := filepath.Join(root, "source"), filepath.Join(root, "b")
	runGit(t, root, "init", "-b", "main", source)
	writeHistoryCommit(t, source, ".gitattributes", "*.txt filter=broken\n", "attributes")
	writeHistoryCommit(t, source, "a.txt", "a\n", "a")
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "filter.broken.smudge")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	t.Setenv("GIT_CONFIG_KEY_1", "filter.broken.required")
	t.Setenv("GIT_CONFIG_VALUE_1", "true")
	options := CloneOptions{URL: address(source), Destination: destination}
	if err := clone(options); !errors.Is(err, ErrCloneCheckout) {
		t.Fatalf("a clone without its files: %v", err)
	}
	if err := clone(options); errors.Is(err, ErrCloneCheckout) || !strings.Contains(err.Error(), "not an empty directory") {
		t.Errorf("the same clone again: %v", err)
	}
	// What the app tells the user to run brings the files, with nothing left over.
	t.Setenv("GIT_CONFIG_COUNT", "0")
	if output, err := exec.Command("git", "-C", destination, "restore", "--source=HEAD", "--staged", "--worktree", ":/").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if status := gitOutput(t, destination, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Errorf("the files are not back: %q", status)
	}
}

func TestServerAnswerIsWhatTheServerWrote(t *testing.T) {
	const end = "To https://example.com/x\n ! [remote rejected] main -> main (protected branch hook declined)\nerror: failed to push some refs to 'x'"
	for text, want := range map[string]string{
		"remote: Resolving deltas: 100% (1/1), done.\nremote: \x1b[1;31merror\x1b[m: GH006: Protected branch update failed.   \nremote: \nremote: - Open a pull request.\n" + end: "GH006: Protected branch update failed.\n- Open a pull request.",
		"remote: ====\nremote: GitLab: You may not push.\nremote: ====\n" + end:                                                                                                   "GitLab: You may not push.",
		end:                     "protected branch hook declined",
		"fatal: something else": "",
	} {
		if got := ServerAnswer(errors.New(text)); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
