package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The dialog shows where the staged change goes, and Absorb puts it there.
func TestAbsorbDialogRewritesTheChosenCommit(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	write("one\ntwo\nthree\nfour\nfive\n")
	git("add", ".")
	git("commit", "-qm", "start")
	write("one\nTWO\nthree\nfour\nfive\n")
	git("commit", "-qam", "shout two")
	write("one\nTwo!\nthree\nfour\nfive\n")
	git("add", ".")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	a.workspaceTab = sectionChanges
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)

	a.openAbsorb()
	h.waitFor(t, "the preview", func() bool { return !a.absorb.loading && len(a.absorb.picks) == 1 })
	h.refresh()
	if !h.tester.HasText("1 of 1 changes go into 1 commits") || !h.tester.HasText("a.txt:2") {
		t.Fatalf("preview: error %q, plan %+v", a.absorb.err, a.absorb.plan.Hunks)
	}
	height := func() float32 {
		t.Helper()
		for _, info := range h.tester.AccessAll() {
			if info.Role == ui.RoleDialog {
				return info.Bounds.H
			}
		}
		t.Fatal("no dialog")
		return 0
	}
	shot := func(name string) {
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, name, h.tester)
		}
	}
	shot("absorb")
	if got := height(); got != listDialogHeight {
		t.Errorf("height with a list = %g", got)
	}
	plan := a.absorb.plan
	a.absorb.plan, a.absorb.err = repository.AbsorbPlan{}, tr("No commit here can take the changes. Commits already pushed are left out unless you include them.")
	a.absorb.token++
	h.refresh()
	shot("absorb-none")
	if got := height(); got != listDialogHeight {
		t.Errorf("height without a list = %g", got)
	}
	a.absorb.plan, a.absorb.err = plan, ""
	a.absorb.token++
	h.refresh()
	if err := h.tester.Click("Absorb"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the rewrite", func() bool { return !a.actionBusy && len(a.snapshot.Files) == 0 })
	if got := git("show", "HEAD:a.txt"); !strings.Contains(got, "Two!") || git("log", "-1", "--format=%s") != "shout two" || git("rev-list", "--count", "HEAD") != "2" {
		t.Fatalf("after absorbing: %q, %s", got, git("log", "--oneline"))
	}
}
