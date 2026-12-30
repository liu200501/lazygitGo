package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo/ui"
)

// A new worktree takes the changes and local files asked for, and removing it
// can take its branch.
func TestWorktreeSetupAndRemovalOnARealRepository(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(dir, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--initial-branch=main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.com")
	write(root, ".gitignore", ".env\n")
	write(root, "a.txt", "one\n")
	git("add", ".")
	git("commit", "-qm", "start")
	write(root, "a.txt", "two\n")
	write(root, ".env", "KEY=1\n")

	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.path = root
	a.workspaceTab = sectionWorktrees
	updated := newUpdates()
	a.update = updated.update
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)

	other := filepath.Join(filepath.Dir(a.snapshot.Root), "project-topic")
	a.beginNewWorktree()
	a.worktreePath, a.worktreeBase, a.worktreeBranch = other, "HEAD", "topic"
	a.worktreeCarry = worktreeChangesMove
	a.beginCreateWorktree()
	h.waitFor(t, "the new worktree", func() bool { return !a.actionBusy && !a.showWorktreeForm })
	read := func(dir, name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		return string(data)
	}
	if read(other, "a.txt") != "two\n" || read(other, ".env") != "KEY=1\n" || read(root, "a.txt") != "one\n" {
		t.Fatalf("new: a=%q env=%q; here: a=%q", read(other, "a.txt"), read(other, ".env"), read(root, "a.txt"))
	}

	// A commit only this branch has is named before the branch can go.
	runGitIn(t, other, "commit", "-qam", "topic work")
	var row repository.Worktree
	h.waitFor(t, "the worktree row", func() bool {
		for _, worktree := range a.snapshot.Worktrees {
			if worktree.Branch == "topic" {
				row = worktree
				return true
			}
		}
		return false
	})
	a.confirmMergeWorktree(row)
	if a.confirm == nil || a.confirm.title != tr("Merge Branch") {
		t.Fatalf("merge was not offered for %+v", row)
	}
	a.cancelConfirm()
	a.confirmRemoveWorktree(row, false)
	h.waitFor(t, "the branch check", func() bool {
		h.refresh()
		return h.tester.HasText("1 commits on it are neither merged here nor pushed; deleting the branch drops them.")
	})
	if err := h.tester.Click("Also delete branch topic"); err != nil {
		t.Fatal(err)
	}
	a.acceptConfirm()
	h.waitFor(t, "the removal", func() bool { return !a.actionBusy })
	if _, err := os.Stat(other); !os.IsNotExist(err) || git("branch", "--list", "topic") != "" {
		t.Fatalf("left behind: %v, branch %q, error %q", err, git("branch", "--list", "topic"), a.actionError)
	}
}

// Over SSH a shell belongs to its folder's own tab, so a new worktree with a
// command opens one even when nothing else asked to open it.
func TestSSHWorktreeOpensItsOwnTabForTheCommand(t *testing.T) {
	a := newApp(fakeOpener{})
	a.location = workspace.Location{Kind: workspace.SSH, ProfileID: "dev", Root: "/srv/project"}
	var opened, ran string
	a.openTab = func(path string, _ openPolicy) { opened = path }
	a.openTabRunning = func(path, command string) { opened, ran = path, command }
	want := a.worktreeOpenPath("/srv/project-topic")
	worktree := repository.Worktree{Path: "/srv/project-topic", Branch: "topic"}

	a.openPreparedWorktree(worktree, "npm install", false)
	if opened != want || ran != "npm install" || want == worktree.Path {
		t.Fatalf("opened %q, ran %q, want %q", opened, ran, want)
	}
	opened, ran = "", ""
	a.openPreparedWorktree(worktree, "", true)
	if opened != want || ran != "" {
		t.Fatalf("opened %q, ran %q", opened, ran)
	}
}

// The command is typed into a real shell started in the new worktree.
func TestWorktreeCommandRunsInItsTerminal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command below is for a POSIX shell")
	}
	dir := t.TempDir()
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.openPreparedWorktree(repository.Worktree{Path: dir}, "echo ready > ran.txt", false)
	t.Cleanup(a.shutdown)
	// A shell writing a file sends the app no update, so look for the file
	// itself. The first terminal on a machine may download its library.
	deadline := time.Now().Add(90 * time.Second)
	for {
		h.updates.flushPending()
		h.refresh()
		data, _ := os.ReadFile(filepath.Join(dir, "ran.txt"))
		if strings.TrimSpace(string(data)) == "ready" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not run")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
