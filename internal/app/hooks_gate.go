package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/app/proc"
	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	// hookCheckTimeout bounds one whole check of a push, besides the time its
	// commands may take.
	hookCheckTimeout = 90 * time.Second
	// hookDialogDelay is how long a check may run before a dialog says so. A
	// check that ends sooner never shows one, so the usual push is not slowed
	// or interrupted by a window that opens and closes.
	hookDialogDelay = 350 * time.Millisecond
	// hookLogLimit is how many runs the hook history remembers.
	hookLogLimit = 500
	// hookOutputLimit is the most of a command's output that is kept.
	hookOutputLimit = 64 << 10
)

// defaultHooks are the built-in hooks, shared: nothing edits them in place.
var defaultHooks = hooks.Defaults()

// hookLogEntry is one run of the hooks, kept for the Hooks page.
type hookLogEntry struct {
	when    time.Time
	branch  string
	hooks   []string
	outcome string
	// source says what ran the hooks: a "Push" or a "Test".
	source string
	// lines is what the hooks said, as the push dialog shows it.
	lines []string
}

// hooksRuntime is what the hooks keep while the app runs.
type hooksRuntime struct {
	// checking is set while a push's hooks run, so a second push waits.
	checking bool
	log      []*hookLogEntry
	// git is where the repository's Git hooks stand.
	git gitHooksState

	test hookTestRun
}

// hookTestRun is the test the hook test dialog shows.
type hookTestRun struct {
	running, done bool
	token         uint64
	title, branch string
	outcome       string
	lines         []string
	err           string
	again         func()
	// stage is the one stage every hook tested runs at, when there is one.
	stage hooks.Event
}

// rememberHookRun keeps a run at the top of the history.
func (a *app) rememberHookRun(entry *hookLogEntry) {
	a.hooksRun.log = append([]*hookLogEntry{entry}, a.hooksRun.log...)
	if len(a.hooksRun.log) > hookLogLimit {
		a.hooksRun.log = a.hooksRun.log[:hookLogLimit]
	}
}

// hookOutcomeOf names what a push would do with a result.
func hookOutcomeOf(result hooks.Result, err error) string {
	worst := result.Worst()
	switch {
	case err != nil:
		return "Could not run"
	case worst == hooks.Block:
		return "Blocked"
	case worst == "" && len(result.Failures) == 0:
		return "Passed"
	case worst == hooks.Info && len(result.Failures) == 0:
		return "Noted"
	}
	return "Asked"
}

// hookList is the hooks in force: the user's, or the defaults while the user
// has never changed them.
func (a *app) hookList() []hooks.Hook {
	if a.settings.Hooks == nil {
		return defaultHooks
	}
	return a.settings.Hooks
}

// hooksAvailable says the open repository can be checked: a Git one, with a
// branch checked out.
func (a *app) hooksAvailable() bool {
	_, ok := a.session.(repository.PushHookSession)
	return ok && a.snapshot.Branch != "" && !a.jjMode()
}

// activePushHooks are the hooks a push of the current branch runs. With none,
// a push costs nothing extra: no process is started and no window is made.
func (a *app) activePushHooks(branch string) []hooks.Hook {
	if a.settings.HooksOff || a.session == nil || a.jjMode() || branch == "" {
		return nil
	}
	return hooks.Active(a.hookList(), branch)
}

// evaluatePushHooks reads the facts the hooks need, once, and runs them.
func (a *app) evaluatePushHooks(ctx context.Context, session repository.PushHookSession, active []hooks.Hook,
	req repository.PushHookRequest, root string, remote bool) (hooks.Facts, hooks.Result, error) {
	needs := hooks.NeedsOf(active)
	req.Behind, req.Diff, req.Body, req.Paths, req.Sizes = needs.Behind, needs.Diff, needs.Body, needs.Paths, needs.Sizes
	req.History, req.HistoryPaths = needs.History, needs.HistoryPaths
	facts, err := session.PushHookFacts(ctx, req)
	if err != nil {
		return facts, hooks.Result{}, err
	}
	facts.Root = root
	return facts, hooks.Evaluate(ctx, active, facts, hookCommandRunner(root, remote)), nil
}

// hookStage is the words of one moment hooks run at: what the dialogs and the
// history call it.
type hookStage struct {
	event hooks.Event
	// source is what the history calls the run.
	source string
	// title and anyway head the question and name its button.
	title, anyway string
	// waiting, running and failed are said while the hooks run and when they
	// could not.
	waiting, running, failed, couldNot string
	// afterAsking is the outcome of going on after a question.
	afterAsking string
	// busy is said when another question is open.
	busy string
	// allowed, set for several branches at once, counts those no hook blocks.
	allowed func() int
}

var (
	pushStage = hookStage{
		event: hooks.EventPrePush, source: "Push", title: "Push checks", anyway: "Push anyway",
		waiting: "Checking the new commits before they are pushed.", running: "Running the push hooks…",
		failed: "The hooks could not check this push: %s", couldNot: "The push could not be checked.", afterAsking: "Pushed after asking",
		busy: "The push hooks found something, but another question is open. Push again to see it.",
	}
	deleteStage = hookStage{
		event: hooks.EventPreDeleteBranch, source: "Delete branch", title: "Branch checks", anyway: "Delete anyway",
		waiting: "Checking the branch before it is deleted.", running: "Running the branch hooks…",
		failed: "The hooks could not check this branch: %s", couldNot: "The branch could not be checked.", afterAsking: "Deleted after asking",
		busy: "The branch hooks found something, but another question is open. Delete again to see it.",
	}
	commitStage = hookStage{
		event: hooks.EventPreCommit, source: "Commit", title: "Commit checks", anyway: "Commit anyway",
		waiting: "Checking the staged changes before they are committed.", running: "Running the commit hooks…",
		failed: "The hooks could not check this commit: %s", couldNot: "The commit could not be checked.", afterAsking: "Committed after asking",
		busy: "The commit hooks found something, but another question is open. Commit again to see it.",
	}
)

// guardPush runs the push hooks, then proceed. Hooks that find nothing, or only
// something to mention, let the push go on its way at once; one that finds
// something to confirm asks first, and one that blocks stops the push. Every
// push made from the app goes through it, with or without the push review.
func (a *app) guardPush(branch string, force, followTags bool, proceed func()) {
	a.guardPushRequest(repository.PushHookRequest{Branch: branch, Force: force, FollowTags: followTags}, proceed)
}

// guardPushRequest is guardPush for a push that says itself where it goes.
func (a *app) guardPushRequest(request repository.PushHookRequest, proceed func()) {
	a.guardPushRequests([]repository.PushHookRequest{request}, proceed)
}

// guardPushRequests is guardPush for one action that pushes several branches:
// each is judged by the hooks of its own name, and all are answered at once.
// The last is the one the question is asked about.
func (a *app) guardPushRequests(requests []repository.PushHookRequest, proceed func()) {
	session, ok := a.session.(repository.PushHookSession)
	type check struct {
		request repository.PushHookRequest
		active  []hooks.Hook
	}
	var checks []check
	for _, request := range requests {
		if active := a.activePushHooks(request.Branch); len(active) > 0 {
			checks = append(checks, check{request, active})
		}
	}
	if len(checks) == 0 || !ok {
		proceed()
		return
	}
	root, remote := a.snapshot.Root, a.location.IsRemote()
	var lists [][]hooks.Hook
	for _, c := range checks {
		lists = append(lists, c.active)
	}
	a.guardHooks(pushStage, checks[len(checks)-1].request.Branch, hookTimeLimit(lists...), func(ctx context.Context) (hooks.Facts, hooks.Result, error) {
		var facts hooks.Facts
		var all hooks.Result
		var failed error
		for _, c := range checks {
			var one hooks.Result
			var err error
			if facts, one, err = a.evaluatePushHooks(ctx, session, c.active, c.request, root, remote); err != nil {
				// What the other branches hold must still be heard.
				failed = err
				all.Failures = append(all.Failures, hooks.Failure{HookName: c.request.Branch, Reason: safeError(err)})
				continue
			}
			if len(checks) > 1 {
				one = one.For(c.request.Branch)
			}
			all = all.Merge(one)
		}
		if all.Worst() == hooks.Block {
			failed = nil
		}
		return facts, all, failed
	}, proceed)
}

// activeCommitHooks are the hooks a commit on the current branch runs.
func (a *app) activeCommitHooks(branch string) []hooks.Hook {
	if a.settings.HooksOff || a.session == nil || a.jjMode() {
		return nil
	}
	return hooks.ActiveAt(hooks.EventPreCommit, a.hookList(), branch)
}

// evaluateCommitHooks reads the facts a commit is judged by, and runs the hooks.
func (a *app) evaluateCommitHooks(ctx context.Context, session repository.CommitHookSession, active []hooks.Hook,
	subject, body, root string, remote bool) (hooks.Facts, hooks.Result, error) {
	needs := hooks.NeedsOf(active)
	facts, err := session.CommitHookFacts(ctx, repository.CommitHookRequest{Subject: subject, Body: body, Diff: needs.Diff, Paths: needs.Paths, Sizes: needs.Sizes,
		History: needs.History, HistoryPaths: needs.HistoryPaths})
	if err != nil {
		return facts, hooks.Result{}, err
	}
	facts.Root = root
	return facts, hooks.Evaluate(ctx, active, facts, hookCommandRunner(root, remote)), nil
}

// guardCommit runs the pre-commit hooks over the staged changes and the
// message, then proceed, the way guardPush does for a push.
func (a *app) guardCommit(summary, body string, proceed func()) {
	branch := a.snapshot.Branch
	active := a.activeCommitHooks(branch)
	session, ok := a.session.(repository.CommitHookSession)
	if len(active) == 0 || !ok {
		proceed()
		return
	}
	root, remote := a.snapshot.Root, a.location.IsRemote()
	a.guardHooks(commitStage, branch, hookTimeLimit(active), func(ctx context.Context) (hooks.Facts, hooks.Result, error) {
		return a.evaluateCommitHooks(ctx, session, active, summary, body, root, remote)
	}, proceed)
}

// guardDeleteBranch runs the pre-delete-branch hooks over the branch, then
// proceed, the way guardCommit does for a commit.
func (a *app) guardDeleteBranch(name string, proceed func()) {
	a.guardDeleteBranches([]string{name}, func([]string) { proceed() })
}

// guardDeleteBranches is guardDeleteBranch for several branches in one go.
// Branches a hook blocks are kept, and the user may delete the others: proceed
// is given the names that may go.
func (a *app) guardDeleteBranches(names []string, proceed func(names []string)) {
	session, ok := a.session.(repository.BranchHookSession)
	if !ok || a.jjMode() {
		proceed(names)
		return
	}
	a.guardDeletionIn(a.snapshot.Root, a.location.IsRemote(), names,
		func(context.Context) (repository.BranchHookSession, func(), error) { return session, func() {}, nil }, proceed)
}

// guardDeletionIn judges the deletion of branches of the repository at root,
// which open gives the session of; the open one or another.
func (a *app) guardDeletionIn(root string, remote bool, names []string,
	open func(context.Context) (repository.BranchHookSession, func(), error), proceed func(names []string)) {
	active := map[string][]hooks.Hook{}
	if !a.settings.HooksOff {
		for _, name := range names {
			if list := hooks.ActiveAt(hooks.EventPreDeleteBranch, a.hookList(), name); len(list) > 0 {
				active[name] = list
			}
		}
	}
	if len(active) == 0 {
		proceed(names)
		return
	}
	// Written while the hooks run and read once they are done.
	allowed := slices.Clone(names)
	stage := deleteStage
	if len(names) > 1 {
		stage.allowed = func() int { return len(allowed) }
	}
	var lists [][]hooks.Hook
	for _, list := range active {
		lists = append(lists, list)
	}
	a.guardHooks(stage, strings.Join(names, ", "), hookTimeLimit(lists...), func(ctx context.Context) (hooks.Facts, hooks.Result, error) {
		var all hooks.Result
		facts := hooks.Facts{Event: hooks.EventPreDeleteBranch, Branch: strings.Join(names, ", ")}
		session, done, err := open(ctx)
		if err != nil {
			return facts, all, err
		}
		defer done()
		var kept []string
		var failed error
		for _, name := range names {
			if active[name] == nil {
				kept = append(kept, name)
				continue
			}
			one, err := session.BranchHookFacts(ctx, name)
			if err != nil {
				failed = err
				all.Failures = append(all.Failures, hooks.Failure{HookName: name, Reason: safeError(err)})
				continue
			}
			one.Root = root
			result := hooks.Evaluate(ctx, active[name], one, hookCommandRunner(root, remote))
			if result.Worst() != hooks.Block {
				kept = append(kept, name)
			}
			if len(names) > 1 {
				result = result.For(name)
			}
			all = all.Merge(result)
		}
		if all.Worst() == hooks.Block {
			// A branch that could not be judged stays with the blocked ones.
			allowed, failed = kept, nil
		}
		return facts, all, failed
	}, func() { proceed(allowed) })
}

// hookTimeLimit is how long one check with these hooks may take: every command
// has the time it was given, and the rest of the work its own.
func hookTimeLimit(lists ...[]hooks.Hook) time.Duration {
	limit := hookCheckTimeout
	for _, list := range lists {
		for _, h := range list {
			for _, r := range h.Rules {
				if r.Command == "" {
					continue
				}
				seconds := r.Timeout
				if seconds <= 0 {
					seconds = hooks.DefaultCommandTime
				}
				// A hook of several stages is tested at each of them.
				limit += time.Duration(seconds*len(h.Stages())) * time.Second
			}
		}
	}
	return limit
}

// guardHooks runs eval off the window's thread and acts on what it says. A
// check that takes longer than a moment says so in a dialog that can cancel it.
func (a *app) guardHooks(stage hookStage, branch string, limit time.Duration, eval func(context.Context) (hooks.Facts, hooks.Result, error), proceed func()) {
	if a.hooksRun.checking {
		return
	}
	a.hooksRun.checking = true
	generation := a.generation
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), limit)
	pending := true
	var shown *confirmRequest
	// Only the update callbacks below touch pending and shown: they run in turn
	// on the window's thread.
	timer := safeAfterFunc(hookDialogDelay, func() {
		a.update(func() {
			if !pending || generation != a.generation || a.confirm != nil {
				return
			}
			a.askConfirm(confirmRequest{
				title: stage.title, message: tr(stage.waiting),
				confirmLabel: stage.anyway, disabled: true, checkingLabel: tr(stage.running),
				cancelCheck: func() {
					cancel()
					pending = false
					a.hooksRun.checking = false
				},
			})
			shown = a.confirm
		})
	})
	go func() {
		defer a.recoverBackground()
		defer cancel()
		facts, result, err := eval(ctx)
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if ctx.Err() != nil && err == nil && result.Worst() != hooks.Block { // a block found in time stands
			err = ctx.Err()
		}
		a.update(func() {
			timer.Stop()
			if !pending {
				return
			}
			pending = false
			a.hooksRun.checking = false
			if generation != a.generation {
				return
			}
			if shown != nil && a.confirm == shown {
				a.cancelConfirm()
			}
			a.finishHooks(stage, branch, facts, result, err, proceed)
		})
	}()
}

// finishPushHooks acts on what the hooks said about a push.
func (a *app) finishPushHooks(branch string, facts hooks.Facts, result hooks.Result, err error, proceed func()) {
	a.finishHooks(pushStage, branch, facts, result, err, proceed)
}

// finishHooks acts on what the hooks said.
func (a *app) finishHooks(stage hookStage, branch string, facts hooks.Facts, result hooks.Result, err error, proceed func()) {
	entry := &hookLogEntry{when: time.Now(), branch: branch, source: stage.source}
	for _, f := range result.Findings {
		entry.hooks = append(entry.hooks, f.HookName)
	}
	if err == nil {
		entry.lines = hookFindingLines(result)
	} else {
		entry.lines = []string{safeError(err)}
	}
	remember := func(outcome string) {
		entry.outcome = outcome
		a.rememberHookRun(entry)
	}
	worst := result.Worst()
	switch {
	case err == nil && worst == "" && len(result.Failures) == 0:
		remember("Passed")
		proceed()
		return
	case err == nil && worst == hooks.Info && len(result.Failures) == 0:
		remember("Noted")
		lines := hookFindingLines(result)
		a.notify("", stage.source+" hooks", strings.Join(lines, "\n"))
		proceed()
		return
	}
	request := confirmRequest{title: stage.title, confirmLabel: stage.anyway}
	var lines []string
	switch {
	case err != nil:
		lines = []string{trf(stage.failed, safeError(err))}
		request.message = tr(stage.couldNot)
		entry.hooks = nil
		remember("Could not run")
	default:
		lines = hookFindingLines(result)
		switch stage.event {
		case hooks.EventPreCommit:
			request.message = trf("Committing to %s", facts.Branch)
		case hooks.EventPreDeleteBranch:
			request.message = trf("Deleting the branch %s", facts.Branch)
		default:
			request.message = trf("Pushing %s to %s/%s. New commits: %d", facts.Branch, facts.Remote, facts.Target, facts.Total)
		}
		if worst == hooks.Block {
			remember("Blocked")
		} else {
			remember("Asked")
		}
	}
	found := confirmNotice{title: tr("What the hooks found"), items: lines, warn: true, rows: hookNoticeRows}
	request.notice = func() confirmNotice { return found }
	if worst == hooks.Block && err == nil {
		request.warning, request.disabled, request.settled = true, true, true
		request.confirmLabel = "Blocked by a hook"
		request.alternativeLabel = "Hook settings"
		request.alternative = func() { a.openSettingsSection(settingsPageHooks) }
		if stage.allowed != nil && stage.allowed() > 0 {
			// The others need not wait for the branches that are kept.
			request.disabled, request.settled = false, false
			request.detail = tr("The branches a hook blocks are kept.")
			request.confirmLabel = "Delete the others"
			request.run = func() {
				entry.outcome = stage.afterAsking
				proceed()
			}
		}
	} else {
		request.run = func() {
			entry.outcome = stage.afterAsking
			proceed()
		}
	}
	if a.confirm != nil {
		a.notify("warning", stage.title, tr(stage.busy))
		return
	}
	a.askConfirm(request)
}

// hookFindingLines is what the hooks said, one line each: a heading for every
// finding with its items indented under it.
func hookFindingLines(result hooks.Result) []string {
	// What stops the work comes first, so that it is seen before the rest.
	findings := slices.Clone(result.Findings)
	slices.SortStableFunc(findings, func(a, b hooks.Finding) int { return severityRank(b.Severity) - severityRank(a.Severity) })
	var lines []string
	for _, f := range findings {
		lines = append(lines, "▸ "+hookFindingTitle(f))
		for _, it := range f.Items {
			lines = append(lines, "      "+hookItemText(f, it))
		}
		if f.More > 0 {
			lines = append(lines, "      "+trf("and %d more", f.More))
		}
	}
	for _, failure := range result.Failures {
		lines = append(lines, "▸ "+trf("%s could not run: %s", failure.HookName, failure.Reason))
	}
	return lines
}

// hookFindingTitle is what a rule said, in the language of the app when the
// message is one the app knows.
func hookFindingTitle(f hooks.Finding) string {
	if f.Template == "" {
		return f.Title
	}
	return strings.ReplaceAll(tr(f.Template), "{count}", strconv.Itoa(f.Count))
}

func hookItemText(f hooks.Finding, it hooks.Item) string {
	if f.Target == hooks.TargetPeople {
		switch {
		case it.CoAuthored == 0:
			return trf("%s · authored %d", it.Primary, it.Authored)
		case it.Authored == 0:
			return trf("%s · co-authored %d", it.Primary, it.CoAuthored)
		}
		return trf("%s · authored %d · co-authored %d", it.Primary, it.Authored, it.CoAuthored)
	}
	if it.Extra != "" && it.Extra != it.Primary {
		return it.Primary + "  —  " + it.Extra
	}
	return it.Primary
}

// hookCommandRunner runs a command hook with the push in its environment and
// its facts as JSON on its standard input. The command's output is kept to a
// limit, and it is stopped when its time is up.
func hookCommandRunner(root string, remote bool) hooks.Runner {
	return func(whole context.Context, h hooks.Hook, f hooks.Facts) (string, int, error) {
		if remote {
			return "", 0, errors.New(tr("Commands run on this computer and cannot act on an SSH workspace."))
		}
		timeout := time.Duration(h.Timeout) * time.Second
		if timeout <= 0 {
			timeout = hooks.DefaultCommandTime * time.Second
		}
		ctx, cancel := context.WithTimeout(whole, timeout)
		defer cancel()
		hookRoot := root
		if _, dir, ok := repository.WSLLocation(root); ok {
			hookRoot = dir
		}
		force := "0"
		if f.Force {
			force = "1"
		}
		stage := string(f.Event)
		if stage == "" {
			stage = string(hooks.EventPrePush)
		}
		cmd := repository.WorkspaceShell(ctx, root, h.Command,
			"LAZYGITGO_HOOK="+stage, "LAZYGITGO_ROOT="+hookRoot,
			"LAZYGITGO_BRANCH="+f.Branch, "LAZYGITGO_REMOTE="+f.Remote, "LAZYGITGO_TARGET="+f.Target,
			"LAZYGITGO_HEAD="+f.Head, "LAZYGITGO_REMOTE_HEAD="+f.RemoteHead,
			"LAZYGITGO_COMMITS="+strconv.Itoa(f.Total), "LAZYGITGO_FORCE="+force)
		repository.ConfigureBackgroundCommand(cmd)
		proc.ConfigureCustomCancellation(cmd)
		cmd.Stdin = bytes.NewReader(hookFactsJSON(f))
		out := &cappedBuffer{limit: hookOutputLimit}
		cmd.Stdout, cmd.Stderr = out, out
		err := cmd.Run()
		if whole.Err() != nil {
			return "", 0, whole.Err()
		}
		if ctx.Err() != nil {
			return out.String(), 0, &hooks.TimeoutError{Message: trf("it did not finish in %d seconds", int(timeout/time.Second))}
		}
		var exit *exec.ExitError
		switch {
		case err == nil:
			return out.String(), 0, nil
		case errors.As(err, &exit):
			return out.String(), max(exit.ExitCode(), 1), nil
		}
		return "", 0, err
	}
}

// hookFactsJSON is the push as a command reads it from its input.
func hookFactsJSON(f hooks.Facts) []byte {
	type person struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	type commit struct {
		Hash      string   `json:"hash"`
		Subject   string   `json:"subject"`
		Body      string   `json:"body"`
		Author    person   `json:"author"`
		Committer person   `json:"committer"`
		CoAuthors []person `json:"coAuthors"`
	}
	payload := struct {
		Branch, Remote, Target, Head, RemoteHead string
		NewBranch, Force, FollowTags             bool
		User                                     person
		Total                                    int
		Commits                                  []commit
		Event                                    string
		Behind, Unpublished                      int
		Paths                                    []string
		Sizes                                    map[string]int64
		Added                                    string
		AddedTruncated                           bool
	}{Event: string(f.Event), Behind: f.Behind, Unpublished: f.Unpublished, Paths: f.Paths, Sizes: f.Sizes,
		Added: f.Added, AddedTruncated: f.AddedTruncated, Branch: f.Branch, Remote: f.Remote, Target: f.Target, Head: f.Head, RemoteHead: f.RemoteHead,
		NewBranch: f.NewBranch, Force: f.Force, FollowTags: f.FollowTags, User: person(f.User), Total: f.Total}
	for _, c := range f.Commits {
		item := commit{Hash: c.Hash, Subject: c.Subject, Body: c.Body, Author: person(c.Author), Committer: person(c.Committer)}
		for _, co := range c.CoAuthors {
			item.CoAuthors = append(item.CoAuthors, person(co))
		}
		payload.Commits = append(payload.Commits, item)
	}
	if payload.Event == "" {
		payload.Event = string(hooks.EventPrePush)
	}
	data, _ := json.Marshal(payload)
	return data
}

// cappedBuffer keeps the start of what is written to it.
type cappedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if room := c.limit - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

// runHookTest checks the current branch the way a push would, without pushing,
// with the hooks given, and keeps what they said for the test dialog and the
// hook history.
func (a *app) runHookTest(list []hooks.Hook, title string) {
	state := &a.hooksRun.test
	*state = hookTestRun{title: title, branch: a.snapshot.Branch, token: state.token + 1}
	session, ok := a.session.(repository.PushHookSession)
	commits, hasCommits := a.session.(repository.CommitHookSession)
	switch {
	case !ok || !hasCommits || a.snapshot.Branch == "" || a.jjMode():
		state.done, state.err = true, tr("Open a repository with a branch checked out to test hooks.")
		return
	case len(list) == 0:
		state.done, state.err = true, tr("No hook is turned on for this branch.")
		return
	}
	// One stage for every hook tested says it in the result; mixed ones stay
	// in the words of a push.
	state.stage = ""
	for i, h := range list {
		only := hooks.Event("")
		if len(h.Stages()) == 1 {
			only = h.Stages()[0]
		}
		if i == 0 || only != state.stage {
			if i > 0 {
				state.stage = ""
				break
			}
			state.stage = only
		}
	}
	state.running = true
	token, generation, root, remote, branch := state.token, a.generation, a.snapshot.Root, a.location.IsRemote(), a.snapshot.Branch
	subject, body := a.testCommitSubject(), strings.TrimSpace(a.commitBody)
	ctx, cancel := context.WithTimeout(a.repositoryWork.Context(), hookTimeLimit(list))
	go func() {
		defer a.recoverBackground()
		defer cancel()
		result, err := a.evaluateForTest(ctx, session, commits, list, subject, body, root, remote)
		a.update(func() {
			entry := &hookLogEntry{when: time.Now(), branch: branch, source: "Test", outcome: hookOutcomeOf(result, err)}
			for _, h := range list {
				entry.hooks = append(entry.hooks, h.Name)
			}
			if err != nil {
				entry.lines = []string{safeError(err)}
			} else {
				entry.lines = hookFindingLines(result)
			}
			a.rememberHookRun(entry)
			if token != a.hooksRun.test.token || generation != a.generation {
				return
			}
			run := &a.hooksRun.test
			run.running, run.done, run.outcome = false, true, entry.outcome
			if err != nil {
				run.err = safeError(err)
				return
			}
			run.lines = entry.lines
		})
	}()
}

// testCommitSubject is the message a commit hook is tested with: the one being
// typed, or else the latest commit's.
func (a *app) testCommitSubject() string {
	if subject := strings.TrimSpace(a.commitSummary); subject != "" {
		return subject
	}
	if len(a.snapshot.Commits) > 0 {
		return a.snapshot.Commits[0].Subject
	}
	return ""
}

// evaluateForTest runs hooks of both events: the push ones over the branch's
// outgoing commits, the commit ones over the staged changes and a message.
func (a *app) evaluateForTest(ctx context.Context, push repository.PushHookSession, commit repository.CommitHookSession,
	list []hooks.Hook, subject, body, root string, remote bool) (hooks.Result, error) {
	var pushHooks, commitHooks, deleteHooks []hooks.Hook
	for _, h := range list {
		for _, e := range h.Stages() {
			switch e {
			case hooks.EventPreCommit:
				commitHooks = append(commitHooks, h)
			case hooks.EventPreDeleteBranch:
				deleteHooks = append(deleteHooks, h)
			default:
				pushHooks = append(pushHooks, h)
			}
		}
	}
	var merged hooks.Result
	if len(pushHooks) > 0 {
		_, result, err := a.evaluatePushHooks(ctx, push, pushHooks, repository.PushHookRequest{}, root, remote)
		if err != nil {
			return merged, err
		}
		merged = result
	}
	if len(commitHooks) > 0 {
		_, result, err := a.evaluateCommitHooks(ctx, commit, commitHooks, subject, body, root, remote)
		if err != nil {
			return merged, err
		}
		merged.Findings = append(merged.Findings, result.Findings...)
		merged.Failures = append(merged.Failures, result.Failures...)
		merged.Ran += result.Ran
	}
	if branch, ok := a.session.(repository.BranchHookSession); ok && len(deleteHooks) > 0 {
		// A deletion is tried on the branch that is checked out: nothing is
		// deleted, the hook only says what it would make of it.
		facts, err := branch.BranchHookFacts(ctx, a.snapshot.Branch)
		if err != nil {
			return merged, err
		}
		facts.Root = root
		result := hooks.Evaluate(ctx, deleteHooks, facts, hookCommandRunner(root, remote))
		merged.Findings = append(merged.Findings, result.Findings...)
		merged.Failures = append(merged.Failures, result.Failures...)
		merged.Ran += result.Ran
	}
	return merged, nil
}

// hookNoticeRows is how many lines of what the hooks found show at once.
const hookNoticeRows = 10

func severityRank(s hooks.Severity) int {
	switch s {
	case hooks.Block:
		return 2
	case hooks.Warn:
		return 1
	}
	return 0
}
