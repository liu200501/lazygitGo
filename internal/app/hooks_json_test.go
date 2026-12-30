package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/hooks"
)

// The JSON tab applies a valid hook and refuses a broken one, and a broken one
// does not stop the form from coming back as it was.
func TestHookFormJSONTabAppliesOnlyValidJSON(t *testing.T) {
	a, h, _ := hookRepo(t)
	a.openSettingsSection(settingsPageHooks)
	h.refresh()

	a.openHookForm(-1, hooks.KindCount)
	a.settingsUI.hookForm.name = "Small pushes"
	a.showHookFormTab(1)
	form := &a.settingsUI.hookForm
	if !form.jsonMode || !strings.Contains(form.jsonText, "Small pushes") {
		t.Fatalf("json = %v %q", form.jsonMode, form.jsonText)
	}

	before := len(a.hookList())
	form.jsonText = `{"name": "x", "kind": `
	a.submitHookJSON()
	if form.err == "" || !form.open || len(a.hookList()) != before {
		t.Fatalf("broken JSON was applied: err=%q open=%v", form.err, form.open)
	}
	form.jsonText = `{"name":"Few","severity":"warn","enabled":true,"events":["pre-push"],"rules":[{"expr":"total >"}]}`
	a.submitHookJSON()
	if form.err == "" || len(a.hookList()) != before {
		t.Fatalf("a value the form refuses was applied: err=%q", form.err)
	}

	// Back on Form with broken text: the fields are as they were.
	form.jsonText = "nope"
	a.showHookFormTab(0)
	if form.jsonMode || form.name != "Small pushes" || form.err != "" {
		t.Fatalf("form = %+v", *form)
	}

	a.showHookFormTab(1)
	a.settingsUI.hookForm.jsonText = "```json\n" + `{"name":"Few","severity":"block","enabled":false,"events":["pre-push"],"rules":[{"expr":"total > 3"}]}` + "\n```"
	a.submitHookJSON()
	list := a.hookList()
	got := list[len(list)-1]
	if a.settingsUI.hookForm.open || got.Name != "Few" || got.Severity != hooks.Block || got.Enabled || got.Rules[0].Expr != "total > 3" {
		t.Fatalf("saved = %+v", got)
	}
}

// A hook is tested alone, whether or not it is on, and the run is kept in the
// history that the command log lists.
func TestHookTestRunsOneHookAndIsRecorded(t *testing.T) {
	a, h, _ := hookRepo(t)
	one := hooks.Template(hooks.KindCount)
	one.ID, one.Enabled, one.Rules = "t1", false, []hooks.Rule{{Name: "Any", Expr: "total > 0"}}
	a.openSettingsSection(settingsPageHooks)
	a.openHookTest(&one)
	if !a.hooksRun.test.running {
		t.Fatal("the test did not start")
	}
	h.waitFor(t, "the hook test", func() bool { return !a.hooksRun.test.running })
	run := a.hooksRun.test
	if !run.done || run.err != "" || run.outcome == "" || len(a.hooksRun.log) == 0 || a.hooksRun.log[0].source != "Test" {
		t.Fatalf("run = %+v, log = %+v", run, a.hooksRun.log)
	}
	a.openCommandLog()
	a.commandLogHooks = true
	h.refresh()
	if !h.tester.HasText("Test") || a.commandLogTabEmpty() {
		t.Fatalf("history not shown: %q", h.tester.Texts())
	}
}

// A commit is checked over its staged changes and message before it is made:
// a conflict marker blocks it, a clean change goes on.
func TestGuardCommitReadsTheStagedChanges(t *testing.T) {
	a, h, git := hookRepo(t)
	conflict := hooks.TemplateFor(hooks.EventPreCommit, hooks.KindConflict)
	conflict.ID, conflict.Enabled = "c1", true
	a.settings.Hooks = []hooks.Hook{conflict}
	root := a.snapshot.Root

	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "new.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", "new.txt")
	}
	write("<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\n")
	ran := false
	a.guardCommit("fix: merge", "", func() { ran = true })
	h.waitFor(t, "the block", func() bool { return a.confirm != nil && a.confirm.settled })
	a.acceptConfirm()
	if ran || a.hooksRun.log[0].outcome != "Blocked" || a.hooksRun.log[0].source != "Commit" {
		t.Fatalf("ran=%v log=%+v", ran, a.hooksRun.log[0])
	}
	a.cancelConfirm()

	write("fine\n")
	a.guardCommit("fix: merge", "", func() { ran = true })
	h.waitFor(t, "the commit to go on", func() bool { return ran })
	if a.hooksRun.log[0].outcome != "Passed" {
		t.Fatalf("log = %+v", a.hooksRun.log[0])
	}
}

// A hook list kept from before the new built-ins gets them once, turned off.
func TestSettingsGiveOldHookListsTheNewHooks(t *testing.T) {
	s := defaultSettings()
	s.Hooks = []hooks.Hook{hooks.Template(hooks.KindCount)}
	s.HooksSeed = 0
	s = normalizeSettings(s)
	added := 0
	for _, h := range s.Hooks[1:] {
		added++
		if h.Enabled {
			t.Fatalf("%s arrived on", h.Name)
		}
	}
	if added == 0 || s.HooksSeed != 5 {
		t.Fatalf("added = %d, seed %d", added, s.HooksSeed)
	}
	// Removed afterwards, one stays removed.
	s.Hooks = s.Hooks[:1]
	s = normalizeSettings(s)
	if len(s.Hooks) != 1 {
		t.Fatalf("a removed hook came back: %d", len(s.Hooks))
	}
}
