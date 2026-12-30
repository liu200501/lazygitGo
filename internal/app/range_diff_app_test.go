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

// Before a force push, the dialog shows what becomes of each remote commit.
func TestPushDialogComparesRewrittenCommits(t *testing.T) {
	remote, root := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(name, text, message string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-qm", message)
	}
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	git("remote", "add", "origin", remote)
	commit("a.txt", "one\n", "start")
	commit("b.txt", "one\ntwo\nthree\nfour\nfive\n", "numbers")
	commit("c.txt", "a change\nonly the remote will have\n", "theirs")
	git("push", "-qu", "origin", "main")
	git("reset", "-q", "--hard", "HEAD~2")
	commit("b.txt", "one\ntwo\nTHREE\nfour\nfive\n", "numbers")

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

	a.confirmForcePushWithLease()
	h.waitFor(t, "the push review", func() bool { return a.pushReview.open && !a.pushReview.loading })
	h.settle(t)
	if err := h.tester.Click(rangeDiffLabel); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the comparison", func() bool { return a.rangeDiff.open && !a.rangeDiff.loading })
	h.refresh()
	for _, want := range []string{"Changed", "Removed from remote"} {
		if !h.tester.HasText(want) {
			t.Errorf("no %q: %q %+v", want, a.rangeDiff.err, a.rangeDiff.pairs)
		}
	}
	if err := h.tester.Click("Show difference"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if dir := os.Getenv("ZZSHOTS"); dir != "" {
		saveScreenshot(t, dir, "rangediff", h.tester)
	}
	if err := h.tester.Click("Close comparison"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.rangeDiff.open || !a.pushReview.open {
		t.Errorf("closing: comparison %v, push dialog %v", a.rangeDiff.open, a.pushReview.open)
	}
}
