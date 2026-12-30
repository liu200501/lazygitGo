package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// A squash merge leaves the changes staged with a message ready, and a branch
// with nothing left to merge cannot be confirmed.
func TestSquashMergeFillsTheCommitBoxAndMergedBranchesCannotMerge(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(name, subject string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(subject), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-qm", subject)
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	commit("a.txt", "start")
	git("switch", "-qc", "topic")
	commit("b.txt", "add b")
	commit("c.txt", "add c")
	git("switch", "-q", "main")
	git("branch", "old")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	branch := func(name string) repository.Branch {
		for _, b := range a.snapshot.Branches {
			if b.Name == name {
				return b
			}
		}
		t.Fatalf("no branch %s", name)
		return repository.Branch{}
	}

	h.waitFor(t, "the branches", func() bool { return len(a.snapshot.Branches) == 3 })
	a.confirmMergeBranch(branch("old"))
	h.waitFor(t, "the preview of a merged branch", func() bool { return a.confirm != nil && a.confirm.disabled })
	a.acceptConfirm()
	if a.actionBusy || a.confirm == nil {
		t.Fatal("a branch with nothing to merge could be merged")
	}
	a.cancelConfirm()

	a.confirmMergeBranch(branch("topic"))
	*a.confirm.choice = int(repository.MergeSquash)
	a.acceptConfirm()
	h.waitFor(t, "the squash", func() bool { return !a.actionBusy && a.commitSummary != "" })
	if a.commitSummary != "Squash merge topic" || a.commitBody != "- add c\n- add b" || git("rev-list", "--count", "HEAD") != "1" {
		t.Fatalf("summary %q body %q", a.commitSummary, a.commitBody)
	}
}
