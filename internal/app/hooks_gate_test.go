package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/egoist/mygo/ui"
)

// hookRepo gives the real-session harness a remote and two commits to push.
func hookRepo(t *testing.T) (*app, *harness, func(args ...string) string) {
	t.Helper()
	a, tt, updated := realCommandHarness(t)
	h := &harness{app: a, tester: tt, updates: updated}
	root, remote := a.snapshot.Root, t.TempDir()
	a.stopRepositoryWatch()
	git := func(args ...string) string {
		t.Helper()
		out, err := gitRun(t, root, "", args...)
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q", "--bare", "--initial-branch=main", remote)
	git("remote", "add", "origin", remote)
	git("push", "-q", "-u", "origin", "main")
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-qm", "WIP "+name, "-m", "Co-authored-by: Bob <bob@example.com>")
	}
	a.beginRefresh()
	h.waitFor(t, "the commits", func() bool { return len(a.snapshot.Commits) == 3 && !a.actionBusy })
	return a, h, git
}

func only(kind hooks.Kind, severity hooks.Severity, params map[string]string) []hooks.Hook {
	h := hooks.Template(kind)
	h.ID, h.Severity, h.Enabled = "t-"+string(kind), severity, true
	if params != nil {
		h.Rules = hooks.Normalize([]hooks.Hook{{Name: "x", Kind: kind, Params: params, Enabled: true}})[0].Rules
	}
	return []hooks.Hook{h}
}

func TestGuardPushWithoutHooksProceedsAtOnce(t *testing.T) {
	a, _, _ := hookRepo(t)
	a.settings.HooksOff = true
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	if !ran || a.hooksRun.checking || a.confirm != nil {
		t.Fatalf("ran=%v checking=%v confirm=%v", ran, a.hooksRun.checking, a.confirm)
	}
	a.settings.HooksOff = false
	a.settings.Hooks = []hooks.Hook{}
	ran = false
	a.guardPush("main", false, false, func() { ran = true })
	if !ran {
		t.Fatal("an emptied list still held the push")
	}
}

func TestGuardPushAsksWithTheAuthorsAndPushesOnYes(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.settings.Hooks = nil // the built-in authors check
	ran := 0
	a.guardPush("main", false, false, func() { ran++ })
	if ran != 0 {
		t.Fatal("the push did not wait for the check")
	}
	h.waitFor(t, "the question", func() bool { return a.confirm != nil && !a.confirm.disabled })
	c := a.confirm
	if c.confirmLabel != "Push anyway" || c.run == nil || c.notice == nil {
		t.Fatalf("confirm = %+v", c)
	}
	text := strings.Join(c.notice().items, "\n")
	for _, want := range []string{"Log Test <log@example.com>", "Bob <bob@example.com>", "co-authored 2", "authored 2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	a.acceptConfirm()
	if ran != 1 || a.hooksRun.checking {
		t.Fatalf("ran=%d checking=%v", ran, a.hooksRun.checking)
	}
	if len(a.hooksRun.log) != 1 || a.hooksRun.log[0].outcome != "Pushed after asking" {
		t.Fatalf("log = %+v", a.hooksRun.log)
	}
}

func TestGuardPushDeclinedDoesNotPush(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.settings.Hooks = nil
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the question", func() bool { return a.confirm != nil && !a.confirm.disabled })
	a.cancelConfirm()
	if ran {
		t.Fatal("pushed after cancel")
	}
	// The gate is open again for the next try.
	a.guardPush("main", false, false, func() {})
	h.waitFor(t, "the question again", func() bool { return a.confirm != nil && !a.confirm.disabled })
}

func TestGuardPushBlockCannotBeAccepted(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.settings.Hooks = only(hooks.KindWIP, hooks.Block, nil)
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
	c := a.confirm
	if !c.disabled || !c.warning || c.confirmLabel != "Blocked by a hook" || c.alternative == nil {
		t.Fatalf("confirm = %+v", c)
	}
	a.acceptConfirm()
	if ran {
		t.Fatal("a blocked push went through")
	}
	if got := a.hooksRun.log[0].outcome; got != "Blocked" {
		t.Fatalf("outcome %q", got)
	}
}

func TestGuardPushNotifyOnlyPushesWithoutAsking(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.settings.Hooks = only(hooks.KindWIP, hooks.Info, nil)
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the push", func() bool { return ran })
	if a.confirm != nil {
		t.Fatalf("asked: %+v", a.confirm)
	}
}

func TestGuardPushCleanCheckProceeds(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.settings.Hooks = only(hooks.KindProtected, hooks.Block, map[string]string{hooks.ParamPatterns: "release/*"})
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the push", func() bool { return ran })
	if a.confirm != nil || a.hooksRun.log[0].outcome != "Passed" {
		t.Fatalf("confirm=%v log=%+v", a.confirm, a.hooksRun.log)
	}
}

func TestHooksSettingsPageManagesTheList(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.openSettingsSection(settingsPageHooks)
	h.refresh()
	for _, want := range []string{"Hooks", "Run hooks", "Add hook", "Show authors and co-authors"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q in %q", want, h.tester.Texts())
		}
	}

	// A new hook of a kind: the form is filled from the template, then saved.
	a.openHookForm(-1, hooks.KindCount)
	a.settingsUI.hookForm.rules[0].value = "total >"
	a.submitHookForm()
	if a.settingsUI.hookForm.err == "" || !a.settingsUI.hookForm.open {
		t.Fatal("a broken expression was accepted")
	}
	a.settingsUI.hookForm.rules[0].value, a.settingsUI.hookForm.name = "total > 5", "Small pushes"
	a.submitHookForm()
	list := a.settings.Hooks
	if a.settingsUI.hookForm.open || len(list) != len(hooks.Defaults())+1 {
		t.Fatalf("saved %d hooks, form open %v", len(list), a.settingsUI.hookForm.open)
	}
	added := list[len(list)-1]
	if added.Name != "Small pushes" || !added.Enabled || added.Rules[0].Expr != "total > 5" || added.ID == "" {
		t.Fatalf("added = %+v", added)
	}
	h.refresh()
	if !h.tester.HasText("Small pushes") {
		t.Fatalf("the new hook is not listed: %q", h.tester.Texts())
	}

	// Edit it, turn it off and on, remove it.
	a.openHookForm(len(list)-1, "")
	if len(a.settingsUI.hookForm.rules) != 1 || a.settingsUI.hookForm.rules[0].value != "total > 5" {
		t.Fatalf("form = %+v", a.settingsUI.hookForm)
	}
	a.settingsUI.hookForm.rules[0].value, a.settingsUI.hookForm.severity = "total > 9", hooks.Block
	a.submitHookForm()
	got := a.settings.Hooks[len(a.settings.Hooks)-1]
	if got.ID != added.ID || got.Rules[0].Expr != "total > 9" || got.Severity != hooks.Block || len(a.settings.Hooks) != len(list) {
		t.Fatalf("edited = %+v", got)
	}
	a.setHookEnabled(added.ID, false)
	if a.settings.Hooks[len(a.settings.Hooks)-1].Enabled {
		t.Fatal("still on")
	}
	if got := a.activePushHooks("main"); len(got) != 1 {
		t.Fatalf("active = %d, want only the built-in authors check", len(got))
	}
	a.removeHook(added.ID)
	if len(a.settings.Hooks) != len(hooks.Defaults()) {
		t.Fatalf("hooks after removal: %d", len(a.settings.Hooks))
	}
	// Removing every hook keeps the list empty rather than restoring the defaults.
	for _, hk := range slices.Clone(a.settings.Hooks) {
		a.removeHook(hk.ID)
	}
	if a.settings.Hooks == nil || len(a.settings.Hooks) != 0 || len(a.activePushHooks("main")) != 0 {
		t.Fatalf("emptied list = %#v", a.settings.Hooks)
	}
	h.refresh()
	if !h.tester.HasText("No hooks yet") {
		t.Fatalf("empty state missing: %q", h.tester.Texts())
	}
}

func TestHooksImportExportAndCommandValidation(t *testing.T) {
	a, _, _ := hookRepo(t)
	a.openHookForm(-1, hooks.KindCommand)
	a.settingsUI.hookForm.rules[0].value = ""
	a.submitHookForm()
	if a.settingsUI.hookForm.err == "" {
		t.Fatal("a command hook without a command was saved")
	}
	a.settingsUI.hookForm.rules[0].value, a.settingsUI.hookForm.rules[0].timeout = "./check.sh", "9999"
	a.submitHookForm()
	if a.settingsUI.hookForm.err == "" {
		t.Fatal("an unreasonable time limit was saved")
	}
	a.settingsUI.hookForm.rules[0].timeout = "20"
	a.submitHookForm()
	last := a.settings.Hooks[len(a.settings.Hooks)-1]
	if last.Rules[0].Command != "./check.sh" || last.Rules[0].Timeout != 20 {
		t.Fatalf("command hook = %+v", last)
	}

	a.openHookForm(-1, hooks.KindWIP)
	a.settingsUI.hookForm.importing, a.settingsUI.hookForm.importText = true, "not json"
	a.importHooks()
	if a.settingsUI.hookForm.err == "" {
		t.Fatal("garbage was imported")
	}
	before := len(a.settings.Hooks)
	a.settingsUI.hookForm.importText = "```json\n" + `[{"id":"x","name":"Small pushes","events":["pre-push"],"enabled":true,"severity":"warn","rules":[{"expr":"total > 3"}]}]` + "\n```"
	a.importHooks()
	if len(a.settings.Hooks) != before+1 || a.settings.Hooks[before].Rules[0].Expr != "total > 3" || a.settings.Hooks[before].ID == "x" {
		t.Fatalf("imported = %+v, err %q", a.settings.Hooks[before:], a.settingsUI.hookForm.err)
	}
	a.settingsUI.hookForm.importText = `[{"id":"y","name":"Small pushes","events":["pre-push"],"enabled":true,"rules":[{"expr":"total > 3"}]}]`
	a.importHooks()
	if len(a.settings.Hooks) != before+2 {
		t.Fatalf("imported = %q", a.settingsUI.hookForm.err)
	}
	a.settingsUI.hookForm.importText = `[{"name":"Broken","enabled":true,"rules":[{"expr":"totl > 3"}]}]`
	a.importHooks()
	if a.settingsUI.hookForm.err == "" || len(a.settings.Hooks) != before+2 {
		t.Fatal("a hook with a misspelt name was imported")
	}
	a.settingsUI.hookForm.importText = `[{"id":"y","name":"Small pushes","events":["pre-push"],"enabled":true,"rules":[{"expr":"total > 3"}]}]`
	a.importHooks()
	if a.settings.Hooks[before+1].Name == "Small pushes" {
		t.Fatal("an imported hook took an existing name")
	}
}

func TestGuardPushRunsACommandHookWithTheFacts(t *testing.T) {
	a, h, _ := hookRepo(t)
	hk := hooks.Template(hooks.KindCommand)
	hk.ID, hk.Enabled, hk.Severity = "cmd", true, hooks.Block
	branchCommand, slowCommand := `echo "branch=$LAZYGITGO_BRANCH"; cat >/dev/null; exit 2`, `sleep 5`
	if runtime.GOOS == "windows" {
		branchCommand = `echo branch=%LAZYGITGO_BRANCH%& exit /b 2`
		slowCommand = `ping -n 6 127.0.0.1 >nul`
	}
	hk.Rules = []hooks.Rule{{Name: "cmd", Timeout: 10, Command: branchCommand}}
	a.settings.Hooks = []hooks.Hook{hk}
	ran := false
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
	if ran || !strings.Contains(strings.Join(a.confirm.notice().items, "\n"), "branch=main") {
		t.Fatalf("ran=%v notice=%v", ran, a.confirm.notice().items)
	}
	// A command that does not finish in time did not pass: it blocks as well.
	a.cancelConfirm()
	hk.Rules = []hooks.Rule{{Name: "cmd", Timeout: 1, Command: slowCommand}}
	a.settings.Hooks = []hooks.Hook{hk}
	a.guardPush("main", false, false, func() { ran = true })
	h.waitFor(t, "the answer", func() bool { return a.confirm != nil && a.confirm.settled })
	if ran || !strings.Contains(strings.Join(a.confirm.notice().items, "\n"), "did not finish") {
		t.Fatalf("notice=%v", a.confirm.notice().items)
	}
}

func TestHooksAddButtonOpensTheGallery(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.openSettingsSection(settingsPageHooks)
	h.refresh()
	if err := h.tester.Click("Add hook"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !a.settingsUI.hookForm.gallery {
		t.Fatal("the click did not reach the button")
	}
	if !h.tester.HasText("Add a hook") || !h.tester.HasText("Commit message format") {
		t.Fatalf("the list of checks did not show: %q", h.tester.Texts())
	}
	if err := h.tester.Click("Close"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.settingsUI.hookForm.gallery || !a.settingsUI.open {
		t.Fatalf("closing the list: gallery=%v settings open=%v", a.settingsUI.hookForm.gallery, a.settingsUI.open)
	}
	// Escape closes the dialog first and Settings only on the next press.
	a.settingsUI.hookForm.gallery = true
	h.refresh()
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if a.settingsUI.hookForm.gallery || !a.settingsUI.open {
		t.Fatalf("escape: gallery=%v settings open=%v", a.settingsUI.hookForm.gallery, a.settingsUI.open)
	}
	// A click outside the dialog closes it alone.
	a.settingsUI.hookForm.gallery = true
	h.refresh()
	h.tester.ClickAt(ui.Point{X: 5, Y: 5})
	h.refresh()
	if a.settingsUI.hookForm.gallery || !a.settingsUI.open {
		t.Fatalf("outside: gallery=%v settings open=%v", a.settingsUI.hookForm.gallery, a.settingsUI.open)
	}
}

// With the push window off, the push still goes through its hooks: a blocking
// hook stops it, and a hook that asks is still answered before anything is sent.
func TestPushWithoutItsWindowStillRunsItsHooks(t *testing.T) {
	a, h, git := hookRepo(t)
	a.settings.PushWithoutAsking = true
	head := git("rev-parse", "HEAD")
	remoteHead := func() string { return git("ls-remote", "origin", "refs/heads/main") }

	a.settings.Hooks = only(hooks.KindWIP, hooks.Block, nil)
	a.confirmPush()
	h.waitFor(t, "the blocking hook's answer", func() bool { return a.confirm != nil && a.confirm.settled })
	if c := a.confirm; !c.disabled || c.confirmLabel != "Blocked by a hook" {
		t.Fatalf("the hook did not block: %+v", c)
	}
	if strings.Contains(remoteHead(), head) {
		t.Fatal("a blocked push reached the remote")
	}
	a.cancelConfirm()

	a.settings.Hooks = nil // the built-in authors check asks first
	a.confirmPush()
	h.waitFor(t, "the question", func() bool { return a.confirm != nil && !a.confirm.disabled })
	if a.confirm.confirmLabel != "Push anyway" {
		t.Fatalf("the hook did not ask: %+v", a.confirm)
	}
	if strings.Contains(remoteHead(), head) {
		t.Fatal("the push went out before the hook was answered")
	}
	a.acceptConfirm()
	h.waitFor(t, "the push", func() bool { return strings.Contains(remoteHead(), head) })
}
