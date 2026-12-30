package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// protectRelease blocks deleting and pushing release branches.
func protectRelease(event hooks.Event) []hooks.Hook {
	list := only(hooks.KindProtected, hooks.Block, map[string]string{hooks.ParamPatterns: "release/*"})
	list[0].Events = []hooks.Event{event}
	return list
}

func hookBranches(t *testing.T, names ...string) (*app, *harness, func(args ...string) string, func(string) bool) {
	t.Helper()
	a, h, git := hookRepo(t)
	for _, name := range names {
		git("branch", name)
	}
	a.beginRefresh()
	h.waitFor(t, "the branches", func() bool { return len(a.snapshot.Branches) == len(names)+1 && !a.actionBusy })
	exists := func(name string) bool { return strings.Contains(git("branch", "--list", name), name) }
	return a, h, git, exists
}

func TestBatchDeleteKeepsTheBranchesAHookBlocks(t *testing.T) {
	a, h, _, exists := hookBranches(t, "release/1", "topic")
	a.settings.Hooks = protectRelease(hooks.EventPreDeleteBranch)
	a.toggleBranchForBatch("release/1")
	a.toggleBranchForBatch("topic")
	a.confirmDeleteSelectedBranches(true)
	a.acceptConfirm()
	h.waitFor(t, "the hook's answer", func() bool { return a.confirm != nil && a.confirm.confirmLabel == "Delete the others" })
	if text := strings.Join(a.confirm.notice().items, "\n"); !strings.Contains(text, "release/1") || strings.Contains(text, "topic") {
		t.Fatalf("found = %q", text)
	}
	if !exists("topic") {
		t.Fatal("deleted before the answer")
	}
	a.acceptConfirm()
	h.waitFor(t, "the other branch to go", func() bool { return !exists("topic") })
	if !exists("release/1") {
		t.Fatal("a blocked branch was deleted")
	}
}

func TestDeleteWithRemoteOrWorktreeOrFromHomeAsksTheHooks(t *testing.T) {
	a, h, git, exists := hookBranches(t, "release/1")
	git("push", "-q", "origin", "release/1")
	a.settings.Hooks = protectRelease(hooks.EventPreDeleteBranch)
	blocked := func(what string) {
		t.Helper()
		h.waitFor(t, "the block of "+what, func() bool { return a.confirm != nil && a.confirm.settled })
		if !a.confirm.disabled || !exists("release/1") {
			t.Fatalf("%s was not blocked", what)
		}
		a.cancelConfirm()
	}
	entry := remoteBranchEntry{remote: repository.Remote{Name: "origin"}, branch: repository.RemoteBranch{Name: "release/1"}}
	a.confirmDeleteLocalAndRemote(repository.Branch{Name: "release/1"}, entry, true)
	a.acceptConfirm()
	blocked("the pair")
	if git("ls-remote", "origin", "refs/heads/release/1") == "" {
		t.Fatal("the remote branch went")
	}
	a.guardWorkbenchDelete(a.snapshot.Root, "release/1", func() { t.Error("deleted from Home") })
	blocked("the deletion on Home")
}

func TestStackPushJudgesTheLowerBranches(t *testing.T) {
	a, h, _, _ := hookBranches(t, "release/1")
	a.settings.Hooks = protectRelease(hooks.EventPrePush)
	a.pushBranches([]string{"release/1"})
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
	if text := strings.Join(a.confirm.notice().items, "\n"); !strings.Contains(text, "release/1") {
		t.Fatalf("found = %q", text)
	}
}

func TestStackSyncPushesAreJudged(t *testing.T) {
	plan := repository.StackSyncPlan{Publish: true, Branches: []repository.StackSyncBranch{
		{Name: "lower", LocalOID: "l1"},
		{Name: "upper", Parent: "lower", LocalOID: "u1", Publish: true, PublishAllowed: true, Action: repository.StackSyncActionRebase,
			Upstream: repository.StackSyncUpstream{Remote: "origin", RemoteBranch: "up"}},
		{Name: "skipped", Publish: true, PublishAllowed: true, Error: "busy"},
	}}
	got := stackSyncPushes(plan)
	if len(got) != 2 || got[0].Head != "l1" || got[1].Head != "" || got[1].Branch != "upper" || got[1].Target != "up" || !got[1].Force {
		t.Fatalf("requests = %+v", got)
	}
	plan.Publish = false
	if got := stackSyncPushes(plan); len(got) != 0 {
		t.Fatalf("a sync that publishes nothing is judged: %+v", got)
	}

	a, h, git, _ := hookBranches(t, "release/1")
	a.settings.Hooks = protectRelease(hooks.EventPrePush)
	sync := repository.StackSyncPlan{SourceID: "x", Publish: true, Branches: []repository.StackSyncBranch{{Name: "release/1", LocalOID: git("rev-parse", "release/1"),
		Publish: true, PublishAllowed: true, Upstream: repository.StackSyncUpstream{Remote: "origin", RemoteBranch: "release/1"}}}}
	a.stackSync.open, a.stackSync.plan = true, &sync
	a.beginApplyStackSync()
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
	if a.stackSync.applying || git("ls-remote", "origin", "refs/heads/release/1") != "" {
		t.Fatal("the sync went on")
	}
}

// A key that was committed and then removed is still in the history a push sends.
func TestGuardPushBlocksAKeyALaterCommitRemoved(t *testing.T) {
	a, h, git := hookRepo(t)
	commit := func(text string) {
		if err := os.WriteFile(filepath.Join(a.snapshot.Root, "key.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-qm", "work")
	}
	commit("AKIAABCDEFGHIJKLMNOP\n")
	commit("clean\n")
	a.settings.Hooks = only(hooks.KindSecrets, hooks.Block, nil)
	a.guardPush("main", false, false, func() { t.Error("pushed") })
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
}

func TestACommandHasItsOwnTimeInAFullCheck(t *testing.T) {
	h := hooks.Template(hooks.KindCommand)
	h.Rules[0].Timeout = 600
	if got := hookTimeLimit([]hooks.Hook{h}, nil); got < 600*time.Second+hookCheckTimeout {
		t.Fatalf("limit = %s", got)
	}
	if got := hookTimeLimit(hooks.Defaults()); got != hookCheckTimeout {
		t.Fatalf("limit without commands = %s", got)
	}
}

func TestCommandsReadTheWholeFacts(t *testing.T) {
	var got struct {
		Event, Added string
		Paths        []string
		Commits      []struct{ Subject, Body string }
	}
	data := hookFactsJSON(hooks.Facts{Added: "+++ b/a\n+x\n", Paths: []string{"a"}, Commits: []hooks.Commit{{Subject: "s", Body: "b"}}})
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Event != "pre-push" || got.Added == "" || len(got.Paths) != 1 || got.Commits[0].Body != "b" {
		t.Fatalf("%s", data)
	}
}

// One branch that cannot be read does not carry a blocked one through.
func TestGitPushOfSeveralBranchesStopsForTheBlockedOne(t *testing.T) {
	repo, _ := gitHookFixture(t, []hooks.Hook{wordsHook(hooks.Block, hooks.EventPrePush, "wip")})
	hookGit(t, repo, "commit", "-q", "--allow-empty", "-m", "wip stuff")
	head := hookGit(t, repo, "rev-parse", "HEAD")
	url := hookGit(t, repo, "config", "--get", "remote.origin.url")
	blocked := "refs/heads/main " + head + " refs/heads/main " + zeroHash + "\n"
	broken := "refs/heads/gone " + head + " refs/heads/gone " + zeroHash + "\n"
	for _, input := range []string{blocked + broken, broken + blocked} {
		if code, out := runHookIn(t, repo, "pre-push", input, "origin", url); code != 1 || !strings.Contains(out, "gone") || !strings.Contains(out, "wip") {
			t.Fatalf("code %d\n%s", code, out)
		}
	}
	if code, out := runHookIn(t, repo, "pre-push", broken, "origin", url); code != 0 || !strings.Contains(out, "gone") {
		t.Fatalf("only the unreadable branch: code %d\n%s", code, out)
	}
}

func TestGitHookNamesAHookThatCannotRunOnce(t *testing.T) {
	bad := wordsHook(hooks.Block, hooks.EventPreCommit, "wip")
	bad.Name, bad.Rules = "Broken", []hooks.Rule{{Targets: []string{hooks.TargetSubject}, Regex: "("}}
	repo, _ := gitHookFixture(t, []hooks.Hook{bad})
	msg := filepath.Join(t.TempDir(), "MSG")
	if err := os.WriteFile(msg, []byte("fine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, out := runHookIn(t, repo, "commit-msg", "", msg); strings.Count(out, "Broken could not") != 1 {
		t.Fatalf("out = %s", out)
	}
}
