package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCustomCommandKeyParsingRoundTrip(t *testing.T) {
	for _, input := range []string{"ctrl+g", "shift+f2", "alt+left", "super+comma", "f9", "space"} {
		mods, key, ok := parseCustomCommandKey(input)
		if !ok {
			t.Fatalf("parseCustomCommandKey(%q) rejected a valid key", input)
		}
		if mods != 0 && mods&(ui.Ctrl|ui.Alt|ui.Shift|ui.Super) == 0 {
			t.Fatalf("invalid modifier mask for %q", input)
		}
		if key == 0 {
			t.Fatalf("invalid key for %q", input)
		}
		if got := customCommandDisplayKey(input); got == "" {
			t.Fatalf("empty display for %q", input)
		}
	}
	for _, input := range []string{"ctrl+", "hyper+a", "f13", "unknown", "notakey"} {
		if _, _, ok := parseCustomCommandKey(input); ok {
			t.Fatalf("parseCustomCommandKey(%q) accepted an invalid key", input)
		}
	}
}

func TestNormalizeCustomCommandsFiltersAndScopes(t *testing.T) {
	commands := normalizeCustomCommands([]customCommandSetting{
		{Name: "", Command: "make build", Key: "F5", Contexts: []string{"history", "graph"}},
		{Name: "ignored", Command: " ", Key: "ctrl+x"},
		{Name: "publish", Command: "make publish", Key: "not a key", Contexts: []string{"everywhere", "history", "changes"}},
	})
	if len(commands) != 2 {
		t.Fatalf("got %d commands, want 2", len(commands))
	}
	if commands[0].Name != "make build" || commands[0].Key != "f5" {
		t.Fatalf("first command = %+v", commands[0])
	}
	if commands[1].Key != "" || len(commands[1].Contexts) != 1 || commands[1].Contexts[0] != "everywhere" {
		t.Fatalf("invalid normalization: %+v", commands[1])
	}
	if !customCommandInContext(commands[0], "History and graph") {
		t.Fatal("history context must cover the History and graph command group")
	}
	if customCommandInContext(commands[0], "Branches") {
		t.Fatal("history-only command leaked into Branches")
	}
	if !customCommandInContext(commands[1], "Changes") {
		t.Fatal("everywhere command must cover Changes")
	}
}

func TestCustomCommandPlaceholdersAreQuoted(t *testing.T) {
	values := map[string]string{"branch": "topic with spaces", "file": "a'b;rm -rf /"}
	got := customCommandPlaceholders("echo {{branch}} {{file}}", values)
	if !strings.ContainsRune(got, '\'') {
		t.Fatalf("unquoted shell value: %q", got)
	}
	if !containsShellWord(got, "topic with spaces") || !containsShellWord(got, "a'b;rm -rf /") {
		t.Fatalf("values changed instead of quoted: %q", got)
	}
}

// A value carrying quotes, operators and %NAME% reaches the program as it is.
func TestPlaceholderValuesStayLiteralInTheShell(t *testing.T) {
	value := `100%PATH% say "hi" & echo injected %CMDCMDLINE:~-1% in C:\a dir\`
	line := customCommandPlaceholders("git -c a.b={{value}} config a.b", map[string]string{"value": value})
	output, err := runTrustedShellCommandStream(context.Background(), t.TempDir(), line, nil)
	if err != nil || strings.TrimRight(output, "\r\n") != value {
		t.Fatalf("%s = %q, %v; want %q", line, output, err, value)
	}
}

func containsShellWord(command, value string) bool {
	return strings.Contains(command, shellQuote(value))
}

func TestOneOffCommandRunsAndRecordsOutput(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	dir := t.TempDir()
	h.app.snapshot.Root = dir
	h.app.commandLog = repository.NewCommandLog()
	h.app.commandPromptText = "printf completed > result.txt; cat result.txt"
	if runtime.GOOS == "windows" {
		h.app.commandPromptText = `echo completed> "result.txt" && type "result.txt"`
	}
	line := h.app.commandPromptText
	h.app.submitCommandPrompt()
	result := filepath.Join(dir, "result.txt")
	h.waitFor(t, "custom command execution and output recording", func() bool {
		if _, err := os.Stat(result); err != nil {
			return false
		}
		// The output file appears before the process-exit callback appends its
		// command-log entry. Wait for both so this test does not race the callback.
		for _, entry := range h.app.commandLog.Entries() {
			if entry.Command == line && strings.TrimSpace(entry.Output) == "completed" {
				return true
			}
		}
		return false
	})
	if h.app.commandPromptOpen {
		t.Fatal("prompt must close after execution")
	}
	entries := h.app.commandLog.Entries()
	found := false
	for _, entry := range entries {
		if entry.Command == line && strings.TrimSpace(entry.Output) == "completed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom command did not reach the command log: %+v", entries)
	}
}

func TestAutoFetchFollowsItsInterval(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	// Opening a repository fetches at once.
	h.app.fetchAfterOpen()
	h.waitFor(t, "the fetch on opening", func() bool { return !h.app.lastFetched.IsZero() })
	h.settle(t)
	opened := countOf(calls.all(), "fetch")
	h.app.settings.AutoFetchInterval = 5
	h.app.fetchInBackground()
	if n := countOf(calls.all(), "fetch"); n != opened {
		t.Fatalf("fetched again within the interval: %v", calls.all())
	}
	for _, off := range []func(){
		func() { h.app.settings.AutoFetchInterval = 0 },
		func() { h.app.settings.AutoFetchInterval, h.app.autoFetchStopped = 5, true },
	} {
		off()
		h.app.lastAutoFetch = time.Time{}
		h.app.fetchInBackground()
		if !h.app.lastAutoFetch.IsZero() {
			t.Fatal("a fetch ran while automatic fetching was off or stopped")
		}
	}
	h.app.beginFetch()
	h.waitFor(t, "a fetch by hand", func() bool { return !h.app.autoFetchStopped })
}

func TestAutoFetchPrunes(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.settings.AutoFetchInterval = 1
	h.app.settings.AutoFetchConfigured = true
	h.app.settings.FetchPrune = true
	h.app.fetchInBackground()
	h.waitFor(t, "fetch prune", func() bool { return calls.has("fetch-prune") })
}

func countOf(calls []string, wanted string) int {
	count := 0
	for _, call := range calls {
		if call == wanted {
			count++
		}
	}
	return count
}

type stackedPushSession struct {
	fakeSession
}

func (s *stackedPushSession) StackedBranches(context.Context) ([]string, error) {
	return []string{"one", "two"}, nil
}

func TestPushOffersStackedBranches(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.session = &stackedPushSession{fakeSession: fakeSession{calls: calls, snapshot: h.app.snapshot}}
	h.app.confirmPush()
	h.waitFor(t, "push confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.app.acceptConfirm()
	h.waitFor(t, "stacked push", func() bool { return calls.has("push-stack:one,two") })
}

func TestBisectStartAndMarksReachSession(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.openBisectStartForm(h.app.snapshot.Commits[0])
	h.app.bisectGoodRef = "v1-good"
	h.app.confirmBisectStart()
	if h.app.confirm != nil {
		t.Fatal("the form asked again before starting")
	}
	h.waitFor(t, "bisect start", func() bool {
		return calls.has("bisect-start:c2c2c2c2:v1-good") && !h.app.actionBusy
	})
	h.app.snapshot.Bisect = &repository.BisectState{Active: true}
	h.app.confirmBisectMark("good", "")
	h.waitFor(t, "bisect mark", func() bool {
		return calls.has("bisect-mark:good:") && !h.app.actionBusy
	})
	h.app.snapshot.Bisect = &repository.BisectState{Active: true}
	h.app.confirmBisectReset()
	h.app.acceptConfirm()
	h.waitFor(t, "bisect reset", func() bool { return calls.has("bisect-reset") })
}

func TestEditCommitAction(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.confirmEditCommit(h.app.snapshot.Commits[0])
	if h.app.confirm == nil {
		t.Fatal("no edit confirmation")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "edit commit", func() bool { return calls.has("edit-commit:c2c2c2c2") })
}

func TestRemoteTagDeletionAndPushAll(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.openDeleteRemoteTag(h.app.snapshot.Tags[0])
	h.app.confirmDeleteRemoteTag()
	h.app.acceptConfirm()
	h.waitFor(t, "remote tag deletion", func() bool {
		return calls.has("delete-remote-tag:origin:v2.0.0") && !h.app.actionBusy
	})
	h.app.beginPushAllTags()
	h.app.acceptConfirm()
	h.waitFor(t, "push all tags", func() bool { return calls.has("push-all-tags") })
}

func TestSubmoduleBulkActionsReachSession(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.updateSubmodules(nil, true, false)
	h.waitFor(t, "bulk recursive update", func() bool {
		return calls.has("update-submodules::recursive=true:remote=false") && !h.app.actionBusy
	})
	h.app.updateSubmodules([]string{"libs/one"}, false, true)
	h.waitFor(t, "remote submodule update", func() bool {
		return calls.has("update-submodules:libs/one:recursive=false:remote=true") && !h.app.actionBusy
	})
	h.app.syncSubmodules([]string{"libs/one"})
	h.waitFor(t, "submodule sync", func() bool { return calls.has("sync-submodules:libs/one") })
}

func TestMoveUnpushedCommitsAction(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.openMoveCommitsForm()
	h.app.moveCommitsName = "topic"
	h.app.beginMoveCommitsToNewBranch()
	h.app.acceptConfirm()
	h.waitFor(t, "move commits", func() bool { return calls.has("move-unpushed:topic") })
}

func TestMailboxImportConfirmation(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.confirmMailboxPatchImport("0001-test.patch", []byte("patch"))
	h.app.acceptConfirm()
	h.waitFor(t, "mailbox apply", func() bool { return calls.has("am-patch:0001-test.patch") })
}

func absFloat32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

type hostingFeedbackSession struct {
	fakeSession
	setupErr error
}

func (s *hostingFeedbackSession) CheckPullRequestReady(context.Context) error {
	return s.setupErr
}

func TestHelpingWithHostingSetupDoesNotRequireAuthFirst(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.session = &hostingFeedbackSession{
		fakeSession: fakeSession{snapshot: h.app.snapshot, calls: calls},
		setupErr:    repository.ErrPullRequestSetup,
	}
	h.app.confirmOpenPullRequest()
	h.waitFor(t, "setup guidance", func() bool {
		return h.tester.HasText("Set up gh for pull requests")
	})
	if h.app.confirm != nil {
		t.Fatal("browser confirmation opened without authenticated CLI")
	}
	if !h.tester.HasText("Install gh or sign in with 'gh auth login', then retry. The CLI output is in the command log.") {
		t.Fatalf("missing actionable auth setup text: %q", h.texts())
	}
	if !h.tester.HasText("View log") {
		t.Fatalf("missing command-log action: %q", h.texts())
	}
}

type missingPullRequestSession struct {
	fakeSession
}

func (s *missingPullRequestSession) OpenPullRequest(context.Context, string) (string, error) {
	return "", repository.ErrPullRequestMissing
}

func TestMissingPullRequestShowsInfoInsteadOfSetup(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.session = &missingPullRequestSession{fakeSession{snapshot: h.app.snapshot, calls: calls}}
	h.app.confirmOpenPullRequestReady()
	h.app.acceptConfirm()
	h.waitFor(t, "missing-PR feedback", func() bool {
		return h.tester.HasText("No pull request for this branch")
	})
	if h.tester.HasText("Set up gh for pull requests") {
		t.Fatal("missing PR was incorrectly described as a CLI setup failure")
	}
	if h.tester.HasText("Create pull request") || !h.tester.HasText("View log") {
		t.Fatal("missing PR notification should offer the log")
	}
}

func TestPlaceholderExpansionDoesNotReexpandValues(t *testing.T) {
	got := customCommandPlaceholders("echo {{branch}}", map[string]string{
		"branch": "{{file}}",
		"file":   "$(printf INJECTED)",
	})
	want := "echo " + shellQuote("{{file}}")
	if got != want {
		t.Fatalf("branches were expanded again after substitution: got %q, want %q", got, want)
	}
}

func TestCommandPlaceholdersPreserveLiteralSubstitution(t *testing.T) {
	cmd := customCommandPlaceholders("printf '%s' {{branch}}", map[string]string{
		"branch": "prefix$(printf INJECTED)",
	})
	if cmd != "printf '%s' "+shellQuote("prefix$(printf INJECTED)") {
		t.Fatalf("did not preserve literal branch text: %q", cmd)
	}
}

func TestCustomShortcutOverridesBuiltInBinding(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	root := t.TempDir()
	h.app.snapshot.Root = root
	h.app.settings.CustomCommands = []customCommandSetting{{
		Name: "local marker", Command: "touch local-marker", Key: "p", Contexts: []string{"everywhere"},
	}}
	h.press(t, ui.KeyP)
	marker := filepath.Join(root, "local-marker")
	h.waitFor(t, "custom p shortcut", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	if h.app.confirm != nil {
		t.Fatal("built-in pull handled p instead of the custom command")
	}
}

type blockingStackDiscoverySession struct {
	fakeSession
	release chan struct{}
}

func (s *blockingStackDiscoverySession) StackedBranches(ctx context.Context) ([]string, error) {
	select {
	case <-s.release:
		return []string{"base"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestStackDiscoveryDoesNotBlockUIShowingConfirmation(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	release := make(chan struct{}, 1)
	h.app.session = &blockingStackDiscoverySession{fakeSession: fakeSession{snapshot: h.app.snapshot, calls: calls}, release: release}
	started := time.Now()
	h.app.confirmPush()
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		close(release)
		t.Fatalf("stack discovery blocked the UI for %v", elapsed)
	}
	select {
	case release <- struct{}{}:
	default:
	}
	h.waitFor(t, "push confirmation", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.confirmAttentionForTest(t)
	h.waitFor(t, "stack push", func() bool { return calls.has("push-stack:base") && !h.app.actionBusy })
}

func TestGitCommandLogOnErrorDoesNotStartInUserSection(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.commandLogOpen = false
	h.app.notifyError(errors.New("git refused operation"))
	if len(h.app.pendingToasts) == 0 {
		t.Fatal("expected actionable error toast")
	}
	h.app.pendingToasts[0].onAction()
	if h.app.commandLogUser {
		t.Fatal("Git error opens the wrong command-log tab")
	}
	if !h.app.commandLogVisible.Load() {
		t.Fatal("live log listener was not marked visible")
	}
}

func TestOpeningCLILogIsSeparateFromUserCommands(t *testing.T) {
	a := newApp(fakeOpener{})
	logger := repository.NewCommandLog()
	a.commandLog = logger
	logger.BeginOrigin("custom external command", repository.CommandOriginUser)("custom", false)
	logger.BeginOrigin("git fetch", repository.CommandOriginGit)("fetch", false)
	a.openCommandLog()
	a.commandLogUser = true
	userEntries := a.commandLogVisibleEntries()
	a.openGitCommandLog()
	gitEntries := a.commandLogVisibleEntries()
	if len(userEntries) != 1 || userEntries[0].Command != "custom external command" {
		t.Fatalf("user entries = %+v", userEntries)
	}
	if len(gitEntries) != 1 || gitEntries[0].Command != "git fetch" {
		t.Fatalf("git entries = %+v", gitEntries)
	}
}

func TestCustomF5OverridesGlobalRefresh(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	root := t.TempDir()
	h.app.snapshot.Root = root
	h.app.settings.CustomCommands = []customCommandSetting{{
		Name: "custom refresh key", Command: "touch custom-f5", Key: "f5", Contexts: []string{"everywhere"},
	}}
	before := h.app.refreshToken
	h.press(t, ui.KeyF5)
	marker := filepath.Join(root, "custom-f5")
	h.waitFor(t, "F5 custom command", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("custom F5 command did not run: %v; initial refresh token=%d current=%d", err, before, h.app.refreshToken)
	}
}

func TestCustomCtrlLOpensUserCommandNotBuiltinLog(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	root := t.TempDir()
	h.app.snapshot.Root = root
	h.app.settings.CustomCommands = []customCommandSetting{{
		Name: "custom ctrl-l", Command: "touch custom-ctrl-l", Key: "ctrl+l", Contexts: []string{"everywhere"},
	}}
	h.tester.Key(ui.Ctrl, ui.KeyL)
	h.tester.Frame()
	h.settle(t)
	marker := filepath.Join(root, "custom-ctrl-l")
	h.waitFor(t, "custom Ctrl+L", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	if h.app.commandLogOpen {
		t.Fatal("Ctrl+L opened built-in command log instead of the user command")
	}
}

func TestSubmoduleDeinitAsksFirstAndEditURLReachesSession(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.confirmDeinitSubmodules("libs/one", "one")
	if calls.has("submodule-deinit:libs/one") {
		t.Fatal("deinitialize ran before it was confirmed")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "single deinit", func() bool { return calls.has("submodule-deinit:libs/one") && !h.app.actionBusy })
	h.app.confirmDeinitSubmodules("", "")
	h.app.acceptConfirm()
	h.waitFor(t, "deinit all", func() bool { return calls.has("submodule-deinit:") })
}

func TestBatchCoAuthorReachesSessionForTheSelection(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	commits := h.app.snapshot.Commits
	if len(commits) < 2 {
		t.Skip("fixture has fewer than two commits")
	}
	h.app.toggleCommitForBatch(commits[0])
	h.app.toggleCommitForBatch(commits[1])
	h.app.openBatchCommitAttributeForm(commitAttributeCoAuthor)
	h.app.commitAttribute.value = "Ada <ada@example.com>"
	h.app.beginCommitAttribute()
	h.waitFor(t, "batch co-author", func() bool {
		for _, call := range calls.all() {
			if strings.HasPrefix(call, "amend-range:co-author:") && strings.HasSuffix(call, ":Ada <ada@example.com>") {
				return true
			}
		}
		return false
	})
}

func TestBatchRevertAndTagReachSession(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	commits := h.app.snapshot.Commits
	if len(commits) < 2 {
		t.Skip("fixture has fewer than two commits")
	}
	h.app.toggleCommitForBatch(commits[0])
	h.app.toggleCommitForBatch(commits[1])
	h.app.confirmRevertSelectedCommits()
	h.app.acceptConfirm()
	h.waitFor(t, "batch revert", func() bool { return calls.has("revert-commits:" + commits[0].Hash + "," + commits[1].Hash) })
	h.settle(t)
	h.app.toggleCommitForBatch(commits[0])
	h.app.toggleCommitForBatch(commits[1])
	h.app.openBatchCommitAttributeForm(commitAttributeTagPrefix)
	h.app.commitAttribute.value = "bad name"
	if h.app.commitAttributeProblem() == "" {
		t.Fatal("a tag prefix with a space must be refused")
	}
	h.app.commitAttribute.value = "v-"
	h.app.beginCommitAttribute()
	h.waitFor(t, "batch tag", func() bool { return calls.has("tag:v-" + commits[0].ShortHash + ":" + commits[0].Hash) })
}

func TestPushConfirmationNamesOtherAuthorEmails(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	request := &confirmRequest{detail: "base"}
	h.app.addForeignAuthorsNotice(request, nil)
	if request.detail != "base" {
		t.Fatalf("no other authors must leave the detail alone: %q", request.detail)
	}
	h.app.addForeignAuthorsNotice(request, []string{"a@x.test", "b@x.test", "c@x.test", "d@x.test", "e@x.test", "f@x.test", "g@x.test"})
	if !strings.Contains(request.detail, "a@x.test") || strings.Contains(request.detail, "g@x.test") || !strings.Contains(request.detail, "2") {
		t.Fatalf("detail = %q", request.detail)
	}
}

func TestWorktreeFromBranchOpensTheFormOnThatBranch(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.beginWorktreeAtBranch("feature/x")
	if !h.app.showWorktreeForm || h.app.worktreeBase != "feature/x" || h.app.worktreeDetach || h.app.worktreeBranch != "" ||
		!strings.Contains(h.app.worktreePath, "feature-x") {
		t.Fatalf("form = open %v base %q detach %v branch %q path %q", h.app.showWorktreeForm, h.app.worktreeBase,
			h.app.worktreeDetach, h.app.worktreeBranch, h.app.worktreePath)
	}
}
