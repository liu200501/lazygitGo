package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func runJJIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("jj", append([]string{"--quiet"}, args...)...)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("jj %v: %v\n%s", args, err, output)
	}
}

func openJJApp(t *testing.T, prepare func(string)) *harness {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("LAZYGITGO_TEST_REQUIRE_JJ") == "1" {
			t.Fatalf("jj is required: %v", err)
		}
		t.Skip("jj is not installed")
	}
	config := filepath.Join(t.TempDir(), "jj.toml")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JJ_CONFIG", config)
	t.Setenv("JJ_USER", "Desktop Test")
	t.Setenv("JJ_EMAIL", "desktop@example.com")
	dir := t.TempDir()
	t.Cleanup(func() {
		// A jj command that the shutdown stopped may still write as it ends.
		for range 100 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	runJJIn(t, dir, "git", "init", "--colocate")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runJJIn(t, dir, "commit", "-m", "first")
	runJJIn(t, dir, "bookmark", "create", "main", "-r", "@-")

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed in the working copy\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if prepare != nil {
		prepare(dir)
	}
	repository.SetJJEnabled(true)
	t.Cleanup(func() { repository.SetJJEnabled(false) })
	a := newApp(repository.Opener{})
	a.pathUserData = t.TempDir()
	a.workspaceTab = sectionHistory
	updated := newUpdates()
	a.update = updated.update
	a.path = dir
	h := &harness{app: a, updates: updated, tester: ui.NewTester(a.view, 1280, 800)}
	t.Cleanup(h.tester.Close)
	t.Cleanup(a.shutdown)
	openFixture(t, h.tester)
	h.settle(t)
	// The pages are laid out anew once the details are read, which closes a menu
	// opened on a row before.
	h.waitFor(t, "the jj history and the rest of the repository", func() bool {
		return len(a.snapshot.Commits) >= 2 && a.snapshot.Commits[0].WorkingCopy && !a.repositoryDetailsLoading
	})
	h.tester.Frame()
	return h
}

func TestJJRepositoryOpensWithJJHistory(t *testing.T) {
	h := openJJApp(t, nil)
	a := h.app
	if a.errMessage != "" || a.snapshot.Branch != "main" {
		t.Fatalf("error %q, branch %q; want no error and the bookmark main", a.errMessage, a.snapshot.Branch)
	}
	for _, label := range []string{"Jujutsu-repo", "Working copy", "(no description set)", "first"} {
		if !h.tester.HasText(label) {
			t.Errorf("History has no %q: %q", label, h.texts())
		}
	}
	for _, section := range []int{sectionStash, sectionWorktrees, sectionSubmodules} {
		if a.sectionVisible(section) {
			t.Errorf("the sidebar shows %s in a jj repository", workspaceSections[section])
		}
	}
	for section, want := range map[int]string{sectionBranches: "Bookmarks", sectionReflog: "Operation log"} {
		if got := a.sectionLabel(section); got != want {
			t.Errorf("the %s page is called %q in a jj repository; want %q", workspaceSections[section], got, want)
		}
	}
	a.setWorkspaceTab(sectionGraph)
	h.tester.Frame()
	h.waitFor(t, "the jj graph", func() bool {
		rows := a.visibleCommits()
		return len(rows) > 0 && rows[0].WorkingCopy
	})
	a.setWorkspaceTab(sectionChanges)
	h.tester.Frame()
	h.waitFor(t, "the jj working-copy diff", func() bool { return a.diffPatch != "" })
	if !strings.Contains(a.diffPatch, "+changed in the working copy") || h.tester.HasText("Staged Changes") {
		t.Fatalf("expected a working-copy diff without a staging section, got %q; text: %q", a.diffPatch, h.texts())
	}

	if !h.tester.HasText("Describe") || h.tester.HasText("Commit message") {
		t.Errorf("Changes has no description box for jj: %q", h.texts())
	}
	a.editJJMessage("described in the window\n\nDetails")
	a.jjWrite(false)
	h.waitFor(t, "the new description", func() bool {
		return len(a.snapshot.Commits) > 0 && a.snapshot.Commits[0].Subject == "described in the window"
	})
	if a.jjDraft.head != "" || a.jjMessage() != "described in the window\n\nDetails" {
		t.Errorf("description was not reloaded: %q", a.jjMessage())
	}

	h.waitFor(t, "the jj operation log", func() bool { return len(a.snapshot.Reflog) > 0 })
	a.setWorkspaceTab(sectionReflog)
	h.tester.Frame()
	h.waitFor(t, "the jj operation detail", func() bool {
		return a.operationDetail.view != nil || a.operationDetail.text != "" || a.operationDetail.failure != ""
	})
	h.tester.Frame()
	if a.operationDetail.failure != "" || !h.tester.HasText(jjOperationText(a.snapshot.Reflog[a.selectedReflog])) {
		t.Fatalf("operation detail failed: %+v; text: %q", a.operationDetail, h.texts())
	}
	if a.operationCommitsAbove || !h.hasNamed("Search files") {
		t.Errorf("the commits start above their files (%v), or the files have no search", a.operationCommitsAbove)
	}
	h.clickButton(t, "Switch layout (Top/Bottom)")
	if !a.operationCommitsAbove || a.settings.CommitDetailsLayout != commitDetailsLeftRight {
		t.Error("the layout did not switch, or took the other pages along")
	}
	h.clickButton(t, "Switch layout (Left/Right)")
	if a.operationCommitsAbove {
		t.Error("the layout did not switch back")
	}
}

// jjFakeSession is a session that says jj reads its repository.
type jjFakeSession struct{ repository.Session }

func (jjFakeSession) JJ() bool { return true }

// History is jj's own list. The branch filter that commit pages open with would
// give it to Git, which has neither the working copy nor the change IDs; the
// Graph, which Git reads, keeps it.
func TestJJHistoryOpensWithoutABranchFilter(t *testing.T) {
	for _, allBranches := range []bool{false, true} {
		for _, jj := range []bool{false, true} {
			testJJHistoryFilter(t, jj, allBranches)
		}
	}
}

func testJJHistoryFilter(t *testing.T, jj, allBranches bool) {
	t.Helper()
	h := menuTestApp(t)
	h.app.settings.GraphAllBranches = allBranches
	if jj {
		h.app.session = jjFakeSession{h.app.session}
	}
	// Opening the fixture already gave both pages their default.
	h.app.commitQueryFor(sectionHistory).reset()
	h.app.commitQueryFor(sectionGraph).reset()
	h.app.applyDefaultCommitFilters(h.app.snapshot)
	if history := h.app.commitQueryFor(sectionHistory).narrows(); history == jj {
		t.Errorf("jj %v, all branches %v: History opened with a branch filter = %v", jj, allBranches, history)
	}
	if graph := h.app.commitQueryFor(sectionGraph); graph.narrows() != true || graph.all != allBranches {
		t.Errorf("jj %v, all branches %v: the Graph opened with all = %v, narrows = %v", jj, allBranches, graph.all, graph.narrows())
	}
}

// A page that manages Git-only state leaves the sidebar of a jj repository,
// and the one on screen gives way to another.
func TestJJHidesPagesWithoutAJJCounterpart(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionStash)
	if h.app.workspaceTab != sectionStash {
		t.Fatalf("a Git repository does not show the Stash page")
	}
	h.app.session = jjFakeSession{h.app.session}
	h.app.ensureVisibleSection()
	for _, section := range []int{sectionStash, sectionWorktrees, sectionSubmodules} {
		if h.app.sectionVisible(section) {
			t.Errorf("%s is shown in a jj repository", workspaceSections[section])
		}
	}
	if h.app.workspaceTab == sectionStash {
		t.Errorf("the Stash page stays on screen in a jj repository")
	}
}

// A jj directory with no Git beside it is a jj repository this app cannot read.
func TestPlainFolderHasJJ(t *testing.T) {
	dir := t.TempDir()
	if plainFolderHasJJ(dir) {
		t.Fatal("an empty folder is not a jj repository")
	}
	if err := os.Mkdir(filepath.Join(dir, ".jj"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !plainFolderHasJJ(dir) {
		t.Fatal("a folder with .jj is a jj repository")
	}
}

func TestJJBookmarkControls(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		src := t.TempDir()
		runJJIn(t, src, "git", "init", "--colocate")
		if e := os.WriteFile(filepath.Join(src, "b.txt"), []byte("b"), 0600); e != nil {
			t.Fatal(e)
		}
		runJJIn(t, src, "commit", "-m", "topic")
		runJJIn(t, src, "bookmark", "create", "topic", "-r", "@-")
		runJJIn(t, dir, "git", "remote", "add", "origin", src)
		runJJIn(t, dir, "git", "fetch", "--remote", "origin")
		runJJIn(t, dir, "bookmark", "create", `"name with space"`, "-r", "@")
	})
	a := h.app
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	h.waitFor(t, "branch data", func() bool { return len(a.snapshot.Branches) > 0 && len(a.snapshot.Remotes) > 0 })
	h.refresh()
	h.settle(t)
	if !h.tester.HasText("topic@origin") || !h.tester.HasText("Untracked") || len(a.snapshot.Branches) != 2 {
		t.Fatalf("bookmarks %v, UI %q", a.snapshot.Branches, h.texts())
	}
	h.rightClick(t, "topic@origin")
	h.requireMenuLabels(t, "Fetch remote", "Copy branch name")
	for _, label := range []string{"(no branch)", "New branch", "Sync stack", "Rename", "Checkout", "Fetch and check out", "Fetch to local", "Rebase onto this", "Merge into current", "Set as upstream", "Delete remote branch", "Select for batch actions"} {
		if h.tester.HasText(label) {
			t.Errorf("unexpected Git action in jj: %s", label)
		}
	}
}

func TestJJRefreshKeepsDraftOnOriginalVersion(t *testing.T) {
	h := openJJApp(t, nil)
	a := h.app
	a.editJJMessage("draft")
	a.snapshot.HeadHash = "different"
	if a.canJJWrite() || !a.jjDraftMoved() || a.jjMessage() != "draft" {
		t.Fatal("a quiet refresh retargeted or lost a draft")
	}
}

func TestJJNewAndUndoInWindow(t *testing.T) {
	h := openJJApp(t, nil)
	a := h.app
	old := a.snapshot.HeadHash
	h.rightClick(t, "first")
	h.requireMenuLabels(t, "Edit description", "New change on top", "Create bookmark")
	h.chooseMenuItem(t, "New change on top")
	if a.confirm == nil || a.actionBusy {
		t.Fatal("expected an explicit target before changing the workspace")
	}
	h.clickButton(t, "New change on top")
	h.waitFor(t, "new change", func() bool {
		return a.snapshot.HeadHash != old && !a.actionBusy && !a.repositoryDetailsLoading && len(a.snapshot.Reflog) > 0 && a.snapshot.CurrentJJOperation(a.snapshot.Reflog[0].OperationID())
	})
	a.setWorkspaceTab(sectionReflog)
	h.refresh()
	undone := a.snapshot.Reflog[0].Subject
	h.clickButton(t, "Undo")
	if a.confirm == nil || !strings.Contains(a.confirm.message, a.snapshot.Reflog[0].ShortHash) {
		t.Fatal("undo did not identify the operation")
	}
	h.clickButton(t, "Undo")
	h.waitFor(t, "original working copy", func() bool { return !a.actionBusy && a.snapshot.HeadHash == old })
	// Redo names the operation the undo took back, and brings it back.
	h.waitFor(t, "something to redo", func() bool { return a.jjStep(true).known && !a.repositoryDetailsLoading })
	if got := a.jjStep(true).entry.Subject; got != undone {
		t.Errorf("Redo names %q, want %q", got, undone)
	}
	if got := a.jjStep(false).entry.Subject; got == undone || strings.HasPrefix(got, "undo") {
		t.Errorf("a second Undo names %q", got)
	}
	h.refresh()
	h.clickButton(t, "Redo")
	h.clickButton(t, "Redo")
	h.waitFor(t, "the new change again", func() bool { return !a.actionBusy && a.snapshot.HeadHash != old })
}

func TestJJPushRequiresPreview(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		remote := t.TempDir()
		runJJIn(t, remote, "git", "init", "--colocate")
		runJJIn(t, dir, "git", "remote", "add", "origin", remote)
	})
	a := h.app
	a.previewJJPush("origin", "main")
	if a.confirm == nil || !a.confirm.disabled {
		t.Fatal("push ready before dry run")
	}
	a.acceptConfirm()
	if a.confirm == nil || a.actionBusy {
		t.Fatal("accepted unfinished preview")
	}
	h.waitFor(t, "push preview", func() bool { return a.confirm != nil && !a.confirm.disabled })
	h.refresh()
	if a.confirm.notice == nil || !strings.Contains(a.confirm.notice().text(), "first") || !h.tester.HasText("Commits added to this bookmark") {
		t.Fatalf("missing commit list: %q", h.texts())
	}
	if !strings.Contains(a.confirm.detail, "main") {
		t.Fatalf("missing preview: %s", a.confirm.detail)
	}
	a.cancelConfirm()
}

func TestJJChooseBookmarkTargetInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		runJJIn(t, dir, "bookmark", "create", "review", "-r", "main")
		runJJIn(t, dir, "describe", "-m", "left")
		runJJIn(t, dir, "bookmark", "create", "left", "-r", "@")
		runJJIn(t, dir, "new", "main", "-m", "right")
		runJJIn(t, dir, "bookmark", "move", "review", "--to", "left")
		runJJIn(t, dir, "--at-operation=@-", "bookmark", "move", "review", "--to", "@")
	})
	a := h.app
	a.setWorkspaceTab(sectionBranches)
	h.refresh()
	h.waitFor(t, "conflicted bookmark", func() bool { return h.tester.HasText("Conflict") })
	h.rightClick(t, "review")
	const group = "Choose bookmark target"
	h.requireMenuLabels(t, group)
	label := shortJJHead(a.snapshot) + " · right"
	if h.tester.SystemMenu() != nil {
		if err := h.tester.ChooseMenuItem(group, label); err != nil {
			t.Fatal(err)
		}
	} else if !clickDrawnItem(h.tester, group) || !clickDrawnItem(h.tester, label) {
		t.Fatalf("missing target %q in %q", label, h.texts())
	}
	h.refresh()
	if a.confirm == nil || !strings.Contains(a.confirm.message, label) {
		t.Fatal("confirmation did not identify the target")
	}
	h.clickButton(t, group)
	h.waitFor(t, "resolution", func() bool {
		for _, b := range a.snapshot.Branches {
			if b.Name == "review" {
				return !a.actionBusy && b.JJBookmark.WorkingCopy && b.JJBookmark.ConflictTargets == ""
			}
		}
		return false
	})
}

type pendingJJPush struct {
	jjFakeSession
	stopped chan struct{}
}

func (p *pendingJJPush) PreviewJJPush(ctx context.Context, remote, name string) (repository.JJPushPreview, error) {
	<-ctx.Done()
	close(p.stopped)
	return repository.JJPushPreview{}, ctx.Err()
}
func (p *pendingJJPush) PreviewJJPushDeletion(ctx context.Context, remote, name string) (repository.JJPushPreview, error) {
	return p.PreviewJJPush(ctx, remote, name)
}
func (p *pendingJJPush) PreviewJJPushChange(ctx context.Context, remote, commit string) (repository.JJPushPreview, error) {
	return p.PreviewJJPush(ctx, remote, commit)
}
func (p *pendingJJPush) PreviewJJPushBookmarks(ctx context.Context, remote string, _ bool) (repository.JJPushPreview, error) {
	return p.PreviewJJPush(ctx, remote, "")
}
func (p *pendingJJPush) PushJJBookmark(context.Context, repository.JJPushPreview) error {
	panic("unexpected push")
}

func TestJJCancelPendingPushPreview(t *testing.T) {
	h := menuTestApp(t)
	p := &pendingJJPush{jjFakeSession{h.app.session}, make(chan struct{})}
	h.app.session = p
	h.app.previewJJPush("origin", "topic")
	if h.app.confirm == nil || !h.app.confirm.disabled {
		t.Fatal("no pending preview")
	}
	h.app.cancelConfirm()
	h.app.askConfirm(confirmRequest{title: "Undo"})
	next := h.app.confirm
	select {
	case <-p.stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not stop the pending preview")
	}
	h.settle(t)
	if h.app.confirm != next || h.app.actionBusy {
		t.Fatal("canceled preview interfered with a new dialog")
	}
}

// A rewrite waits for what it touches to be read, then runs what was chosen.
func TestJJSplitInWindow(t *testing.T) {
	h := openJJApp(t, func(dir string) {
		for _, name := range []string{"one.txt", "two.txt"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runJJIn(t, dir, "describe", "-m", "both files")
	})
	a := h.app
	h.rightClick(t, "both files")
	h.chooseMenuItem(t, "Split change")
	if a.confirm == nil || !a.confirm.disabled {
		t.Fatal("split ready before its files were read")
	}
	h.waitFor(t, "files", func() bool { return a.confirm != nil && h.tester.HasText("Changes this rewrites") })
	if !a.confirm.disabled {
		t.Fatal("split ready with nothing chosen")
	}
	if err := h.tester.Click("A  one.txt"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if !a.confirm.disabled {
		t.Fatal("split ready without a description")
	}
}

func TestJJBadgeMenuInWindow(t *testing.T) {
	h := openJJApp(t, func(string) {})
	a := h.app
	if err := h.tester.Click("Jujutsu-repo"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.tester.Frame()
	h.chooseMenuItem(t, "Add workspace")
	h.waitFor(t, "workspace form", func() bool { return a.confirm != nil && h.tester.HasText("Workspace name") })
	a.cancelConfirm()
	h.refresh()
	if err := h.tester.Click("Jujutsu-repo"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.tester.Frame()
	h.chooseMenuItem(t, "jj diagnostics")
	h.waitFor(t, "diagnostics", func() bool { return a.confirm != nil && h.tester.HasText("Version and settings") })
}

func TestJJCommitFormSplitsTitleAndDetails(t *testing.T) {
	h := openJJApp(t, func(dir string) { runJJIn(t, dir, "describe", "-m", "add wip file") })
	a := h.app
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.clickButton(t, "Write a longer commit message")
	if !a.showCommitForm || !h.tester.HasText("Summary") {
		t.Fatalf("no form: %q", h.texts())
	}
	if a.jjTitle() != "add wip file" || a.jjBody() != "" {
		t.Fatalf("parts = %q, %q", a.jjTitle(), a.jjBody())
	}
	a.editJJBody("first\nsecond")
	a.editJJTitle("add a wip file")
	if a.jjMessage() != "add a wip file\n\nfirst\nsecond" || a.commitSummary != "" {
		t.Fatalf("message = %q, git summary %q", a.jjMessage(), a.commitSummary)
	}
}
