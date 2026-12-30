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

// The toolbar folds the diff of a changed file by function. A click on one
// shows its changes, without starting to edit; editing shows every line.
func TestChangesDiffFoldsByFunction(t *testing.T) {
	was := diffFoldFunctions.Load()
	t.Cleanup(func() { diffFoldFunctions.Store(was) })
	diffFoldFunctions.Store(false)
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	code := func(last string) string {
		text := "package cart\n\n"
		for _, name := range []string{"total", "discount", "shipping"} {
			text += "func " + name + "() int {\n" + strings.Repeat("\tstep()\n", 12) + "\treturn " + last + "\n}\n\n"
		}
		return text
	}
	path := filepath.Join(root, "cart.go")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("config", "core.autocrlf", "false")
	write(code("1"))
	git("add", ".")
	git("commit", "-qm", "Start")
	write(code("2"))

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
	h.waitFor(t, "the diff", func() bool { return a.diffState != nil })
	h.refresh()
	bars := func() (n int) {
		for _, name := range []string{"total", "discount", "shipping"} {
			if _, ok := h.tester.Find(name); ok {
				n++
			}
		}
		return n
	}
	if bars() != 0 {
		t.Fatalf("folded before it was asked for: %q", h.tester.Texts())
	}
	if err := h.tester.Click("Fold diffs by function"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if bars() != 3 || !a.settings.DiffFoldFunctions {
		t.Fatalf("functions shown = %d: %q", bars(), h.tester.Texts())
	}
	height := func() float32 {
		first, _ := h.tester.Find("total")
		last, _ := h.tester.Find("shipping")
		return last.Y - first.Y
	}
	folded := height()
	if err := h.tester.Click("discount"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if height() <= folded+40 {
		t.Fatalf("the function did not open: %v, was %v", height(), folded)
	}
	if a.diffEdit.diff != nil {
		t.Fatal("opening a function started to edit the file")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "fold-functions", h.tester)
	}
	a.startDiffEdit()
	h.waitFor(t, "the editor", func() bool { return a.diffEdit.diff != nil })
	h.refresh()
	h.refresh()
	if bars() != 0 {
		t.Fatal("a diff being edited stays folded")
	}
}
