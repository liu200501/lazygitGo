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

// The dialog groups the changes, lets a file move to another commit and a
// commit join the one above, and makes the commits from what is shown.
func TestCommitSplitDialogMakesTheShownCommits(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	write("README.md", "one\n")
	git("add", ".")
	git("commit", "-qm", "Start")
	write("README.md", "two\n")
	write("cart/price.go", "package cart\n")
	write("cart/price_test.go", "package cart\n")
	write("login/session.go", "package login\n")
	write("login/session_test.go", "package login\n")
	write("notes.txt", "mine\n")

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

	a.openCommitSplit()
	state := &a.commitSplit
	h.waitFor(t, "the preview", func() bool { return !state.loading })
	h.refresh()
	if len(state.parts) != 4 || !h.tester.HasText("6 files into 4 commits") || !h.tester.HasText("cart/price_test.go") {
		t.Fatalf("preview: error %q, plan %+v", state.err, state.plan)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "commit-split", h.tester)
	}
	file := func(name string) int {
		for i, f := range state.plan.Files {
			if f.Path == name {
				return i
			}
		}
		t.Fatalf("%s is not in the plan", name)
		return -1
	}
	// The note stays out; the documents go with the first commit.
	state.move(file("notes.txt"), -1)
	state.move(file("README.md"), 0)
	h.refresh()
	if len(state.parts) != 2 || !h.tester.HasText("5 files into 2 commits") || !h.tester.HasText("Not committed") {
		t.Fatalf("%d commits after moving files", len(state.parts))
	}
	state.parts[0].summary.Set("")
	h.refresh()
	if state.ready() {
		t.Fatal("a commit without a message can be made")
	}
	state.parts[0].summary.Set("Add prices")
	state.parts[1].summary.Set("Add sessions")
	h.refresh()
	if err := h.tester.Click("Make 2 commits"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the commits", func() bool { return !state.open && !a.actionBusy })
	if got := git("log", "--format=%s"); got != "Add sessions\nAdd prices\nStart" {
		t.Fatalf("log: %q", got)
	}
	if got := git("show", "--format=", "--name-only", "HEAD~1"); got != "README.md\ncart/price.go\ncart/price_test.go" {
		t.Fatalf("first commit: %q", got)
	}
	if got := git("status", "--porcelain"); got != "?? notes.txt" {
		t.Fatalf("left: %q", got)
	}
}

func TestCommitSplitJoinAndMove(t *testing.T) {
	state := commitSplitUIState{parts: []*commitSplitPart{
		newCommitSplitPart("", []int{2}), newCommitSplitPart("b", []int{0, 3}), newCommitSplitPart("c", []int{1}),
	}}
	state.join(1)
	if len(state.parts) != 2 || state.parts[0].summary.Peek() != "b" || len(state.parts[0].files) != 3 {
		t.Fatalf("after joining: %+v", state.parts[0])
	}
	state.move(1, 2) // the last file of a commit into a new one
	if len(state.parts) != 2 || state.place(1) != 1 || state.parts[1].summary.Peek() != "" {
		t.Fatalf("after moving to a new commit: %d commits, file in %d", len(state.parts), state.place(1))
	}
	state.move(1, -1)
	state.move(1, 0)
	if len(state.parts) != 1 || len(state.out) != 0 || len(state.parts[0].files) != 4 {
		t.Fatalf("after leaving out and taking back: %+v", state)
	}
	state.swap(0, 1)
	if len(state.parts) != 1 {
		t.Fatal("swapping past the end changed the commits")
	}
}
