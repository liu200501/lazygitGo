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

func historyToolsApp(t *testing.T, root string) *harness {
	t.Helper()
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
	return h
}

// A conflict resolved from memory says so, and can be shown again.
func TestReplayedConflictBanner(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	name := filepath.Join(root, "f.txt")
	write := func(line string) {
		t.Helper()
		if err := os.WriteFile(name, []byte("one\n"+line+"\nthree\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	conflict := func() {
		t.Helper()
		if out, err := exec.Command("git", "-C", root, "merge", "side").CombinedOutput(); err == nil {
			t.Fatalf("no conflict: %s", out)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("config", "rerere.enabled", "true")
	write("two")
	git("add", ".")
	git("commit", "-qm", "start")
	git("checkout", "-qb", "side")
	write("side")
	git("commit", "-qam", "side")
	git("checkout", "-q", "main")
	write("main")
	git("commit", "-qam", "main")
	git("branch", "again")
	conflict()
	write("both")
	git("commit", "-qam", "merged")
	git("checkout", "-q", "again")
	conflict()

	h := historyToolsApp(t, root)
	a := h.app
	banner := "Not what you want this time? You can resolve it afresh."
	h.waitFor(t, "the banner", func() bool { return h.tester.HasText(banner) })
	if dir := os.Getenv("ZZSHOTS"); dir != "" {
		saveScreenshot(t, dir, "rerere", h.tester)
	}
	if err := h.tester.Click("Show the conflict again"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	a.acceptConfirm()
	h.waitFor(t, "the conflict", func() bool {
		data, err := os.ReadFile(name)
		return err == nil && !a.actionBusy && strings.Contains(string(data), "<<<<<<<")
	})
	h.settle(t)
	if h.tester.HasText(banner) {
		t.Error("the banner stayed")
	}
}

// Without a language server, the function named at the cursor is found by Git.
func TestFunctionHistoryWithoutALanguageServer(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(value string) {
		t.Helper()
		text := "int first(void)\n{\n\treturn 1;\n}\n\nint second(void)\n{\n\treturn " + value + ";\n}\n"
		if err := os.WriteFile(filepath.Join(root, "f.c"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-qm", "return "+value)
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	write("2")
	write("3")

	h := historyToolsApp(t, root)
	a := h.app
	a.openNamedFunctionHistory("f.c", "second")
	h.waitFor(t, "the history", func() bool { return a.lineHistory.open && !a.lineHistory.loading && len(a.lineHistory.changes) == 2 })
	if a.lineHistory.first != 6 || a.lineHistory.last != 9 {
		t.Errorf("lines %d-%d", a.lineHistory.first, a.lineHistory.last)
	}
}
