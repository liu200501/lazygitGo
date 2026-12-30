package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func lastToast(t *testing.T, a *app) appToast {
	t.Helper()
	if len(a.pendingToasts) == 0 {
		t.Fatal("nothing was said")
	}
	return a.pendingToasts[len(a.pendingToasts)-1]
}

func TestHookOutputIsNotExplainedAsGitsFailure(t *testing.T) {
	h := menuTestApp(t)
	for said, push := range map[string]bool{
		"error: method Foo already exists": false, "CONFLICT (content): in a fixture": false, "test.lock: file exists": false,
		"error: Foo already exists": true, "connection refused": true,
	} {
		h.app.pendingToasts = nil
		h.app.notifyError(fmt.Errorf("the action: %w", &repository.HookRefusedError{Push: push, Err: errors.New(said)}))
		want := "A Git hook refused the commit"
		if push {
			want = "The push was stopped"
		}
		if toast := lastToast(t, h.app); toast.title != want || !push && !strings.Contains(toast.description, said) {
			t.Errorf("%q (push %v): %q %q", said, push, toast.title, toast.description)
		}
	}
}

func TestFinishedCommitIsNotCalledAFailureWhenTheReadAfterItFails(t *testing.T) {
	a, _, updated := realCommandHarness(t)
	root := a.snapshot.Root
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, root, "add", "file.txt")
	a.commitSummary = "typed"
	head := filepath.Join(root, ".git", "HEAD")
	a.pendingToasts = nil
	a.beginRepositoryActionMessage("Committed typed", "", func(ctx context.Context, session repository.Session) error {
		if err := requireChangesSession(session).Commit(ctx, "typed", "", false); err != nil {
			return err
		}
		return os.Rename(head, head+".away")
	}, func() { a.commitSummary = "" })
	for a.actionBusy {
		updated.waitForUpdate(t)
	}
	if err := os.Rename(head+".away", head); err != nil {
		t.Fatal(err)
	}
	if a.commitSummary != "" {
		t.Error("the message of a commit that was made is still there to commit again")
	}
	toast := lastToast(t, a)
	if toast.kind != "warning" || toast.title != "It worked, but the page could not be updated" || !strings.Contains(toast.description, "Committed typed") ||
		!strings.Contains(toast.description, "not a git repository") || toast.action != "Refresh" {
		t.Errorf("got %+v", toast)
	}
	if a.actionError == "" {
		t.Error("the status bar says nothing")
	}
}

func TestCloneFailuresSayWhyAndWhatToDo(t *testing.T) {
	wrap := func(kind error) error { return fmt.Errorf("%w: git said so", kind) }
	for _, c := range []struct {
		err           error
		title, action string
	}{
		{wrap(repository.ErrAuthentication), "Could not sign in to the remote", "Git setup"},
		{wrap(repository.ErrRemoteNotFound), "The remote repository was not found", "Git setup"},
		{wrap(repository.ErrRemoteUnreachable), "Could not reach the remote", ""},
		{wrap(repository.ErrHostKeyVerification), "The SSH host could not be verified", ""},
		{errors.New("fatal: destination path 'x' already exists and is not an empty directory."), "The destination folder is not empty", "Choose folder"},
		{errors.New("fatal: Remote branch nope not found in upstream origin"), "The remote has no such branch", ""},
		{errors.New("fatal: could not create leading directories of 'x': Permission denied"), "The destination folder could not be created", "Choose folder"},
		{errors.New("error: invalid path 'a:b'"), "This system does not allow a file name in the repository", ""},
		{errors.New("error: unable to create file x: Filename too long"), "A path is too long for this system", ""},
		{errors.New("fatal: something new"), "", ""},
	} {
		if got := cloneProblemOf(c.err); got.title != c.title || got.action != c.action || (got.run != nil) != (c.action != "") {
			t.Errorf("%v: got %q %q", c.err, got.title, got.action)
		}
	}

	options, _ := cloneOptionsFixture()
	opener := &cloneTestOpener{started: make(chan cloneAttempt, 1), cloneErr: wrap(repository.ErrRemoteNotFound)}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.app.cloneURL, h.app.cloneDestination = options.URL, options.Destination
	h.app.beginClone()
	<-opener.started
	h.waitFor(t, "the failed clone form", func() bool { return h.app.cloneOpen })
	h.refresh()
	for _, text := range []string{"The remote repository was not found", "Git setup"} {
		if !h.tester.HasText(text) {
			t.Errorf("the form lacks %q: %q", text, h.tester.Texts())
		}
	}
	if !strings.Contains(strings.Join(h.tester.Texts(), "\n"), "git said so") {
		t.Error("Git's own words are gone")
	}
	// The form is taller than a small window, and its fields scroll: the reason
	// stays in sight, however much Git wrote.
	h.app.cloneError = strings.Repeat("remote: one more line\n", 40)
	h.tester.Resize(1024, 690)
	h.refresh()
	for _, name := range []string{"The remote repository was not found", "Git setup", "Clone and open"} {
		info, ok := h.tester.AccessNamed(name)
		if !ok || info.Offscreen || info.Bounds.Y+info.Bounds.H > 690 {
			t.Errorf("%q is out of sight: %v %+v", name, ok, info.Bounds)
		}
	}
}

func TestCloneWithoutItsFilesIsOpened(t *testing.T) {
	options, destination := cloneOptionsFixture()
	opener := &cloneTestOpener{
		fakeOpener: fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: destination, Branch: "topic"}}},
		started:    make(chan cloneAttempt, 1), cloneErr: fmt.Errorf("%w: Filename too long", repository.ErrCloneCheckout),
	}
	h := cloneTestApp(t, opener)
	h.app.openCloneForm()
	h.app.cloneURL, h.app.cloneDestination = options.URL, options.Destination
	h.app.beginClone()
	<-opener.started
	// Without a frame, which would hand the notice over to the window.
	for len(h.app.pendingToasts) == 0 {
		h.updates.waitForUpdate(t)
	}
	toast := lastToast(t, h.app)
	for _, text := range []string{cloneCheckoutCommand, "A path is too long for this system"} {
		if !strings.Contains(toast.description, text) {
			t.Errorf("%q is not said: %q", text, toast.description)
		}
	}
	if toast.title != "Cloned, but without its files" || toast.action != "Run in terminal" {
		t.Errorf("got %q, %q", toast.title, toast.action)
	}
	h.waitFor(t, "the clone to open", func() bool { return h.app.state == stateReady })
	if h.app.cloneOpen || h.app.path != destination {
		t.Fatalf("form open %v, path %q", h.app.cloneOpen, h.app.path)
	}
}

func TestStackPushNamesTheBranchThatStoppedIt(t *testing.T) {
	h := menuTestApp(t)
	rejected := func(branch string, pushed ...string) appToast {
		h.app.pendingToasts = nil
		h.app.notifyError(&repository.StackPushError{Branch: branch, Pushed: pushed, Err: fmt.Errorf("push: %w", repository.ErrPushRejected)})
		return lastToast(t, h.app)
	}
	offers := func(toast appToast) []string {
		labels := []string{toast.action}
		for _, more := range toast.moreActions {
			labels = append(labels, more.label)
		}
		return labels
	}
	// Pull and force push are for the branch that is checked out.
	toast := rejected("lower", "base")
	if !strings.Contains(toast.description, "The push stopped at lower. Already pushed: base.") ||
		slices.Contains(offers(toast), "Pull now") || slices.Contains(offers(toast), "Force push with lease") || toast.action != "Open Branches" {
		t.Errorf("another branch: %q offers %q", toast.description, offers(toast))
	}
	toast = rejected(h.app.snapshot.Branch, "lower")
	if !strings.Contains(toast.description, "Already pushed: lower.") || !slices.Contains(offers(toast), "Pull now") {
		t.Errorf("the current branch: %q offers %q", toast.description, offers(toast))
	}
	h.app.pendingToasts = nil
	h.app.notifyError(&repository.StackPushError{Branch: "lower", Err: repository.ErrPushRefused})
	if toast = lastToast(t, h.app); toast.title != "The server refused the push" || !strings.HasPrefix(toast.description, "The push stopped at lower.") {
		t.Errorf("another failure: %q %q", toast.title, toast.description)
	}
}

type unrestoredBisectSession struct{ fakeSession }

func (unrestoredBisectSession) BisectStart(context.Context, string, string) error {
	return errors.New("bad revision")
}

func (unrestoredBisectSession) ApplyStash(context.Context, int, bool) error {
	return errors.New("the stash would not apply")
}

func TestBisectSaysWhenTheChangesStayInTheStash(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = unrestoredBisectSession{h.app.session.(fakeSession)}
	h.app.openBisectStartForm(h.app.snapshot.Commits[0])
	h.app.bisectGoodRef, h.app.bisectStash = "good", true
	h.app.pendingToasts = nil
	h.app.confirmBisectStart()
	for h.app.actionBusy {
		h.updates.waitForUpdate(t)
	}
	toast := lastToast(t, h.app)
	for _, text := range []string{bisectStashMessage, "bad revision", "the stash would not apply"} {
		if !strings.Contains(toast.description, text) {
			t.Errorf("%q is not said: %q", text, toast.description)
		}
	}
	if toast.title != "Bisect did not start, and your changes are in the stash" || toast.action != "Open Stash" {
		t.Errorf("got %q, %q", toast.title, toast.action)
	}
	if strings.Index(toast.description, "the stash would not apply") > strings.Index(toast.description, "bad revision") {
		t.Errorf("why the changes stayed comes last, where a long text is cut: %q", toast.description)
	}
	toast.onAction()
	if h.app.showBisectForm || h.app.workspaceTab != sectionStash {
		t.Error("the form still covers the stash")
	}
}

// The header tells of a fetch, pull or push; its button keeps its icon.
func TestSyncButtonsKeepTheirIcon(t *testing.T) {
	for _, still := range []bool{true, false} {
		pass := slowSpinnerClock(t)
		h := menuTestApp(t)
		release := make(chan struct{})
		run := func() {
			h.app.beginRepositoryActionMessage("Fetched", "", func(context.Context, repository.Session) error { <-release; return nil }, nil)
		}
		button := iconButton
		if still {
			button = syncIconButton
		}
		tester := ui.NewTester(func() { button("Fetch", "Fetch", fetchIcon, nil, run) }, 200, 100)
		tester.Frame()
		if err := tester.Click("Fetch"); err != nil {
			t.Fatal(err)
		}
		h.app.workingShown()
		pass(spinnerDelay)
		redraw()
		tester.Frame()
		if _, turns := tester.Find("Working"); turns == still {
			t.Errorf("still %v: turns %v", still, turns)
		}
		close(release)
		h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
		tester.Close()
	}
}

func TestHeaderSaysThatAPullAsksTheRemote(t *testing.T) {
	pass := slowSpinnerClock(t)
	h := menuTestApp(t)
	h.app.pushReview = pushReviewState{open: true, pull: true, loading: true, quiet: true}
	h.refresh()
	pass(spinnerDelay)
	h.refresh()
	if _, ok := h.tester.Find("Repository header: Checking the remote…"); !ok {
		t.Fatalf("nothing says that the remote is asked: %q", h.texts())
	}
}

type cloneWithoutFilesOpener struct{ repository.Opener }

func (cloneWithoutFilesOpener) Clone(context.Context, repository.CloneOptions, func(repository.CloneProgress)) error {
	return repository.ErrCloneCheckout
}

// The notice is drawn while the clone opens, and has to outlast that.
func TestCloneWithoutItsFilesIsStillToldOnceOpen(t *testing.T) {
	root := t.TempDir()
	runGitIn(t, root, "init", "-q", "-b", "main")
	s, tester, updated := newLiveShell(t, cloneWithoutFilesOpener{})
	t.Cleanup(s.shutdown)
	a := s.activeApp()
	a.openCloneForm()
	a.cloneURL, a.cloneDestination = "https://example.com/owner/project.git", root
	a.beginClone()
	for a.state != stateReady {
		updated.waitForUpdate(t)
		redraw()
		tester.Frame()
	}
	finishFrames(tester)
	if !slices.Contains(tester.Texts(), "Cloned, but without its files") {
		t.Fatalf("the notice is gone: %q", tester.Texts())
	}
}

// realRemoteHarness is a repository whose main follows a bare one, with the
// commands to work on both.
func realRemoteHarness(t *testing.T) (h *harness, remote string, git func(dir string, args ...string)) {
	t.Helper()
	a, tt, updated := realCommandHarness(t)
	a.stopRepositoryWatch()
	a.settings.PullWithoutAsking = false
	remote = filepath.Join(t.TempDir(), "remote.git")
	git = func(dir string, args ...string) {
		t.Helper()
		if out, err := gitRun(t, dir, "", args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git(a.snapshot.Root, "init", "-q", "--bare", "--initial-branch=main", remote)
	git(a.snapshot.Root, "remote", "add", "origin", remote)
	git(a.snapshot.Root, "push", "-q", "-u", "origin", "main")
	h = &harness{app: a, tester: tt, updates: updated}
	a.beginRefresh()
	h.waitFor(t, "the repository", func() bool { return !a.actionBusy })
	return h, remote, git
}

func refuseWithHook(t *testing.T, folder, name string, says ...string) {
	t.Helper()
	script := "#!/bin/sh\n"
	for _, line := range says {
		script += "echo '" + line + "'\n"
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name), []byte(script+"exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// finishAction waits without a frame, which would hand the notice over to the
// window.
func finishAction(t *testing.T, h *harness) appToast {
	t.Helper()
	// The hooks of the app are asked first, before the action begins.
	for h.app.actionBusy || len(h.app.pendingToasts) == 0 {
		h.updates.waitForUpdate(t)
	}
	return lastToast(t, h.app)
}

func TestPullSaysThatTheRemoteCouldNotBeAsked(t *testing.T) {
	h, remote, _ := realRemoteHarness(t)
	if err := os.Rename(remote, remote+".away"); err != nil {
		t.Fatal(err)
	}
	h.app.confirmPull()
	h.waitFor(t, "the answer", func() bool { return h.app.confirm != nil })
	request := h.app.confirm
	if request.title != "The remote repository was not found" || request.confirmLabel != "Pull anyway" || request.run == nil || request.informational ||
		request.alternativeLabel != "Set up access" || !strings.Contains(request.detail, "Whether there is something to pull is not known.") {
		t.Errorf("got %+v", request)
	}
	h.refresh()
	if h.tester.HasText("Nothing to pull") || !h.tester.HasText("Pull anyway") {
		t.Errorf("shows %q", h.tester.Texts())
	}
	h.app.cancelConfirm()
	h.app.sayRemoteUnchecked(repository.PushReview{Remote: "origin", Target: "main", Branch: "main"}, errors.New("fetch origin: something new"))
	if request = h.app.confirm; request.title != "The remote could not be checked" || !strings.Contains(request.message, "something new") {
		t.Errorf("an unknown failure: %+v", request)
	}
}

func TestPullAndPushSaysHowFarItCame(t *testing.T) {
	h, remote, git := realRemoteHarness(t)
	a, root := h.app, h.app.snapshot.Root
	other := filepath.Join(t.TempDir(), "other")
	git(root, "clone", "-q", remote, other)
	theirs := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(other, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git(other, "add", name)
		git(other, "-c", "user.name=Other", "-c", "user.email=o@x", "commit", "-q", "-m", "their "+name)
		git(other, "push", "-q")
	}
	mine := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git(root, "add", name)
		git(root, "commit", "-q", "-m", "my "+name)
	}
	run := func() appToast {
		t.Helper()
		a.pendingToasts = nil
		a.pushReview = pushReviewState{open: true, review: repository.PushReview{Branch: "main", Total: 1}}
		a.pullThenPush()
		return finishAction(t, h)
	}

	theirs("theirs.txt", "one\n")
	mine("mine.txt", "one\n")
	hooks := filepath.Join(remote, "hooks")
	refuseWithHook(t, hooks, "pre-receive", "A commit must name a ticket", "See the wiki")
	toast := run()
	if toast.title != "The server refused the push" || !strings.HasPrefix(toast.description, "The pull is done, but the push is not.\nThe server said:\nA commit must name a ticket\nSee the wiki\n") {
		t.Errorf("a refused push: %q %q", toast.title, toast.description)
	}
	if _, err := os.Stat(filepath.Join(root, "theirs.txt")); err != nil {
		t.Errorf("the pull was not done: %v", err)
	}

	if err := os.Remove(filepath.Join(hooks, "pre-receive")); err != nil {
		t.Fatal(err)
	}
	theirs("both.txt", "theirs\n")
	mine("both.txt", "mine\n")
	toast = run()
	if toast.title != "Paused on a conflict" || !strings.HasPrefix(toast.description, "The pull did not finish, so nothing was pushed.") {
		t.Errorf("a pull with conflicts: %q %q", toast.title, toast.description)
	}
}

func TestCommitByKeySaysWhatIsMissing(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	try := func() appToast {
		a.pendingToasts = nil
		a.beginCommit()
		return lastToast(t, a)
	}
	conflict := &repository.OperationState{Type: repository.OperationTypeMerge}
	staged := []repository.File{{Path: "a.txt", Staged: true}}
	for _, c := range []struct {
		what, summary string
		files         []repository.File
		state         *repository.OperationState
		busy          bool
		title         string
	}{
		{"no message", " ", staged, nil, false, "Write a commit message first"},
		{"nothing staged", "typed", []repository.File{{Path: "a.txt", Unstaged: true}}, nil, false, "No file is staged"},
		{"no change", "typed", nil, nil, false, "There is nothing to commit"},
		{"a conflict", "typed", append([]repository.File{{Path: "b.txt", HasMergeConflicts: true}}, staged...), conflict, false, "Resolve the conflicts first"},
		{"a merge without a message", "", nil, conflict, false, "Write a commit message first"},
		{"busy", "typed", staged, nil, true, "Another action is still running"},
	} {
		a.commitSummary, a.snapshot.Files, a.snapshot.OperationState, a.actionBusy = c.summary, c.files, c.state, c.busy
		if toast := try(); toast.title != c.title || toast.kind != "warning" {
			t.Errorf("%s: %q", c.what, toast.title)
		}
	}
	a.actionBusy = false
}

func TestCommitHookRefusalShowsWhatTheHookSaid(t *testing.T) {
	h, _, git := realRemoteHarness(t)
	a, root := h.app, h.app.snapshot.Root
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(root, "add", "file.txt")
	refuseWithHook(t, filepath.Join(root, ".git", "hooks"), "pre-commit", "lint: tabs are not allowed")
	a.beginRefresh()
	h.waitFor(t, "the staged file", func() bool { return !a.actionBusy && hasStagedFiles(a.snapshot.Files) })
	a.commitSummary, a.pendingToasts = "typed", nil
	a.beginCommit()
	toast := finishAction(t, h)
	if toast.title != "A Git hook refused the commit" || !strings.Contains(toast.description, "lint: tabs are not allowed") || toast.timeout < 15*time.Second {
		t.Errorf("got %q %q for %v", toast.title, toast.description, toast.timeout)
	}
	if a.commitSummary != "typed" {
		t.Error("the message is gone")
	}
}

func TestFailuresStayLongEnoughToRead(t *testing.T) {
	h := menuTestApp(t)
	stays := func(kind, text string) time.Duration {
		h.app.pendingToasts = nil
		h.app.notify(kind, "The request was not merged", text)
		return lastToast(t, h.app).timeout
	}
	short, long := stays("error", "no"), stays("error", strings.Repeat("a reason ", 30))
	if short < 8*time.Second || long <= short || long > 20*time.Second || stays("success", "done") != 4*time.Second {
		t.Errorf("a short failure %v, a long one %v", short, long)
	}
}

// The focus is in the message field when the key is pressed, as it is for
// someone who has just written the message.
func TestCommitKeyWorksInTheMessageField(t *testing.T) {
	h, _, git := realRemoteHarness(t)
	a, root := h.app, h.app.snapshot.Root
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.setWorkspaceTab(sectionChanges)
	a.beginRefresh()
	h.waitFor(t, "the changed file", func() bool { return !a.actionBusy && len(a.snapshot.Files) == 1 })
	h.refresh()
	if err := h.tester.Click("Commit message"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("typed")
	h.refresh()
	for range 2 {
		h.tester.Key(ui.Ctrl, ui.KeyEnter)
		h.refresh()
		if !h.tester.HasText("No file is staged") {
			t.Fatalf("nothing is said: %q", h.texts())
		}
		h.tester.Advance(6 * time.Second)
		h.refresh()
	}
	git(root, "add", "file.txt")
	a.beginRefresh()
	h.waitFor(t, "the staged file", func() bool { return !a.actionBusy && hasStagedFiles(a.snapshot.Files) })
	h.refresh()
	h.tester.Key(ui.Ctrl, ui.KeyEnter)
	h.waitFor(t, "the commit", func() bool { return !a.actionBusy && a.commitSummary == "" })
	if out, err := gitRun(t, root, "", "log", "-1", "--format=%s"); err != nil || strings.TrimSpace(out) != "typed" {
		t.Errorf("%v: the last commit is %q", err, out)
	}
}
