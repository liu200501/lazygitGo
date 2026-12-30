package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func gitHookTestApp(t *testing.T, verifyErr error) (*harness, *callRecorder) {
	t.Helper()
	previous := gitHookBinary
	gitHookBinary = func() (string, error) { return "/apps/lazygitGo", nil }
	t.Cleanup(func() { gitHookBinary = previous })
	h, calls := menuTestAppWithCalls(t)
	fake := h.app.session.(fakeSession)
	fake.gitHooksVerifyErr = verifyErr
	fake.gitPlan = &repository.GitHookPlan{}
	h.app.session = fake
	h.app.settings.Hooks = []hooks.Hook{
		{ID: "a", Name: "Push check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPrePush}},
		{ID: "b", Name: "Branch delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreDeleteBranch}},
		{ID: "c", Name: "Push and delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPrePush, hooks.EventPreDeleteBranch}},
		{ID: "d", Name: "Both stages", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPrePush, hooks.EventPreCommit}},
	}
	h.app.hooksRun.git = gitHooksState{}
	h.app.refreshGitHooks()
	h.waitFor(t, "the Git hooks status", func() bool { return h.app.hooksRun.git.loaded })
	return h, calls
}

func hookByID(h *harness, id string) hooks.Hook {
	for _, x := range h.app.settings.Hooks {
		if x.ID == id {
			return x
		}
	}
	panic(id)
}

// Each hook is put into Git on its own, after a question that says what stays
// behind, and the buttons follow where the hook stands.
func TestAHookIsPutIntoGitAndTakenOutOnItsOwn(t *testing.T) {
	h, calls := gitHookTestApp(t, nil)
	push, delete := hookByID(h, "a"), hookByID(h, "b")

	if !h.app.gitCanInstall(push) || h.app.gitCanRemove(push) {
		t.Fatal("a hook that is not in Git must be installable and not removable")
	}
	if h.app.gitCanInstall(delete) || h.app.gitCanRemove(delete) {
		t.Fatal("a hook Git cannot run must offer neither button")
	}
	h.app.confirmInstallHookInGit(delete)
	if h.app.confirm != nil {
		t.Fatal("a question was asked for a hook that cannot work in Git")
	}

	both := hookByID(h, "d")
	h.app.confirmInstallHookInGit(both)
	if h.app.confirm == nil {
		t.Fatal("no question was asked")
	}
	if recorded := strings.Join(calls.all(), "\n"); strings.Contains(recorded, "git-hooks-set") {
		t.Fatal("files were written before the question was accepted")
	}
	if !strings.Contains(h.app.confirm.detail, "--no-verify") {
		t.Fatalf("the question does not say what Git hooks cannot do:\n%s", h.app.confirm.detail)
	}
	h.app.confirm.run()
	h.waitFor(t, "the install", func() bool { return strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-verify") })
	h.waitFor(t, "the status to follow", func() bool { return h.app.gitFitOf(both) == gitFitIn })
	h.app.cancelConfirm()
	if recorded := strings.Join(calls.all(), "\n"); !strings.Contains(recorded, "git-hooks-set:/apps/lazygitGo:pre-push=d,commit-msg=d") {
		t.Fatalf("calls = %s", recorded)
	}
	if h.app.gitCanInstall(both) || !h.app.gitCanRemove(both) {
		t.Fatal("a hook that is in Git must be removable and not installable again")
	}
	if h.app.hooksRun.git.status.Count() != 1 {
		t.Fatalf("count = %d", h.app.hooksRun.git.status.Count())
	}

	// A second hook joins the file without disturbing the first; taking the
	// first out leaves the second.
	h.app.confirmInstallHookInGit(push)
	h.app.confirm.run()
	h.waitFor(t, "the second install", func() bool { return h.app.gitFitOf(push) == gitFitIn })
	h.app.cancelConfirm()
	h.app.confirmRemoveHookFromGit(both)
	h.app.confirm.run()
	h.waitFor(t, "the removal", func() bool { return h.app.gitFitOf(both) == gitFitCan })
	if h.app.gitFitOf(push) != gitFitIn || h.app.hooksRun.git.status.Count() != 1 {
		t.Fatalf("the other hook was disturbed: %+v", h.app.hooksRun.git.status)
	}
}

// A hook file that does not reach the app is put back as it was, and the user is told.
func TestGitHooksThatDoNotReachTheAppAreRolledBack(t *testing.T) {
	h, calls := gitHookTestApp(t, errors.New("pre-push did not reach lazygitGo"))
	push := hookByID(h, "a")
	h.app.confirmInstallHookInGit(push)
	h.app.confirm.run()
	h.waitFor(t, "the files to be put back", func() bool {
		return strings.Count(strings.Join(calls.all(), "\n"), "git-hooks-set") == 2
	})
	h.waitFor(t, "the state to settle", func() bool { return !h.app.hooksRun.git.busy })
	if h.app.gitFitOf(push) != gitFitCan {
		t.Fatal("a hook that did not take effect is shown as in Git")
	}
}

func TestInstallingAllRefusesWhenNoEnabledHookCanRunInGit(t *testing.T) {
	h, calls := gitHookTestApp(t, nil)
	h.app.settings.Hooks = []hooks.Hook{{ID: "b", Name: "Branch delete check", Enabled: true, Severity: hooks.Warn, Events: []hooks.Event{hooks.EventPreDeleteBranch}}}
	h.app.confirmInstallAllInGit()
	if h.app.confirm != nil {
		t.Fatal("a question was asked although nothing could run in Git")
	}
	if strings.Contains(strings.Join(calls.all(), "\n"), "git-hooks-set") {
		t.Fatal("files were written for hooks that cannot run in Git")
	}
}
