package repository

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func gitHooksTestSession(t *testing.T) (string, GitHookSession) {
	t.Helper()
	root, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, root, "a.txt", "a\n", "initial")
	return root, session.(GitHookSession)
}

func TestGitHooksCarryTheIdsOfTheHooksTheyRun(t *testing.T) {
	t.Parallel()
	root, s := gitHooksTestSession(t)
	ctx := context.Background()
	bin := "/apps/it's here/lazygitGo"

	st, err := s.GitHooksStatus(ctx, bin)
	if err != nil || st.Count() != 0 || len(st.Files) != 2 {
		t.Fatalf("fresh status = %+v, %v", st, err)
	}
	if err := s.SetGitHooks(ctx, bin, GitHookPlan{"pre-push": {"hook-1", "hook-2"}, "commit-msg": {"hook-2"}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".git", "hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{`bin='/apps/it'\''s here/lazygitGo'`, "# lazygitGo-hooks: hook-1,hook-2", "export LAZYGITGO_HOOK_IDS='hook-1,hook-2'", `hook run pre-push "$@"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("pre-push lacks %q:\n%s", want, text)
		}
	}
	if info, _ := os.Stat(filepath.Join(root, ".git", "hooks", "pre-push")); runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Fatal("pre-push is not runnable")
	}
	st, _ = s.GitHooksStatus(ctx, bin)
	if st.Count() != 2 || !st.Runs("pre-push", "hook-1") || st.Runs("commit-msg", "hook-1") || !st.Runs("commit-msg", "hook-2") || st.Stale() {
		t.Fatalf("status after the plan = %+v", st)
	}

	// Taking one hook out rewrites the file; taking the last one out removes it.
	if err := s.SetGitHooks(ctx, bin, GitHookPlan{"pre-push": {"hook-2"}}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.GitHooksStatus(ctx, bin)
	if st.Count() != 1 || st.Runs("pre-push", "hook-1") || st.Files[1].State != GitHookMissing {
		t.Fatalf("status after taking hooks out = %+v", st)
	}
	// The app moved: the file is still ours, but stale.
	if st, _ = s.GitHooksStatus(ctx, "/elsewhere/lazygitGo"); !st.Stale() || st.Count() != 1 {
		t.Fatalf("moved app status = %+v", st)
	}
	if err := s.SetGitHooks(ctx, bin, GitHookPlan{}); err != nil {
		t.Fatal(err)
	}
	if st, _ = s.GitHooksStatus(ctx, bin); st.Count() != 0 || st.Files[0].State != GitHookMissing {
		t.Fatalf("status after removing everything = %+v", st)
	}
}

func TestGitHooksNeverTouchAnotherToolsFiles(t *testing.T) {
	t.Parallel()
	root, s := gitHooksTestSession(t)
	ctx := context.Background()
	hooksDir := filepath.Join(root, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(hooksDir, "commit-msg")
	if err := os.WriteFile(foreign, []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := s.SetGitHooks(ctx, "/bin/app", GitHookPlan{"pre-push": {"hook-1"}, "commit-msg": {"hook-1"}})
	if err == nil || !strings.Contains(err.Error(), "commit-msg") {
		t.Fatalf("a plan over a foreign hook = %v", err)
	}
	// Nothing was half written: the other file is not there either.
	if _, err := os.Stat(filepath.Join(hooksDir, "pre-push")); err == nil {
		t.Fatal("pre-push was written although commit-msg is someone else's")
	}
	// A plan that leaves the foreign file alone goes through, and removing everything keeps it.
	if err := s.SetGitHooks(ctx, "/bin/app", GitHookPlan{"pre-push": {"hook-1"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGitHooks(ctx, "/bin/app", GitHookPlan{}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(foreign); !strings.Contains(string(data), "echo mine") {
		t.Fatal("a hook lazygitGo did not write was removed")
	}
}

func TestGitHooksRefuseAManagedHooksPathAndOddIds(t *testing.T) {
	t.Parallel()
	root, s := gitHooksTestSession(t)
	if err := s.SetGitHooks(context.Background(), "/bin/app", GitHookPlan{"pre-push": {"a b; rm -rf"}}); err == nil {
		t.Fatal("an id that would be read by the shell was written")
	}
	runGit(t, root, "config", "core.hooksPath", ".husky")
	err := s.SetGitHooks(context.Background(), "/bin/app", GitHookPlan{"pre-push": {"hook-1"}})
	if err == nil || !strings.Contains(err.Error(), "core.hooksPath") {
		t.Fatalf("a plan under core.hooksPath = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".husky")); statErr == nil {
		t.Fatal("a folder another tool owns was written to")
	}
}
