package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/hooks"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// hookAllowEnv lets the hooks that only ask pass when nobody is there to answer.
const hookAllowEnv = "LAZYGITGO_HOOKS"

// runHookCommand handles `lazygitgo hook run <git hook> [arguments]`, which the
// Git hook files lazygitGo writes call. Like the agent command it runs before
// any window, launcher or single-instance setup, so a commit on the command line
// never opens the app.
func runHookCommand(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) (int, bool) {
	if len(args) == 0 || args[0] != "hook" {
		return 0, false
	}
	if len(args) < 3 || args[1] != "run" {
		fmt.Fprintln(stderr, "usage: lazygitgo hook run pre-push|commit-msg [git arguments]")
		return 2, true
	}
	return runGitHook(ctx, args[2], args[3:], stdin, stdout, stderr), true
}

// gitHookRun is one run of the hooks from a Git hook.
type gitHookRun struct {
	stdout, stderr io.Writer
	root, dataDir  string
	list           []hooks.Hook
	session        repository.Session
}

// runGitHook judges a commit or a push the way the app does, and answers Git:
// 0 lets it go on, 1 stops it. A problem of lazygitGo's own, such as settings it
// cannot read, lets the commit through with a word about it: the hooks are a net
// under the work, and a broken net must not become a locked door.
func runGitHook(ctx context.Context, name string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if name != "pre-push" && name != "commit-msg" {
		fmt.Fprintf(stderr, "lazygitgo hook: %q is not a hook it handles\n", name)
		return 2
	}
	// An install checks that Git's file reaches the app by asking it to answer
	// and do nothing else.
	if os.Getenv(repository.GitHookProbeEnv) == "1" {
		fmt.Fprintln(stdout, repository.GitHookProbeReply)
		return 0
	}
	// A commit or a push lazygitGo ran itself was judged by the app's hooks,
	// with a dialog to answer.
	if os.Getenv(repository.GitHookJudgedEnv) == "1" {
		return 0
	}
	run := &gitHookRun{stdout: stdout, stderr: stderr}
	letThrough := func(err error) int {
		fmt.Fprintln(stderr, trf("Could not run the hooks (%s); letting this through.", safeError(err)))
		return 0
	}
	dir, err := datadir.ResolveDataDir("")
	if err != nil {
		return letThrough(err)
	}
	run.dataDir = dir
	settings := normalizeSettings(loadAppSettings(dir))
	currentLanguage = normalizeLanguage(settings.Language)
	if settings.HooksOff {
		return 0
	}
	run.list = settings.Hooks
	if settings.Hooks == nil {
		run.list = defaultHooks
	}
	// A hook file runs the hooks it was written for; one written before a hook
	// could be chosen runs them all.
	if ids, ok := os.LookupEnv(repository.GitHookIDsEnv); ok {
		var chosen []hooks.Hook
		for _, h := range run.list {
			if slices.Contains(strings.Split(ids, ","), h.ID) {
				chosen = append(chosen, h)
			}
		}
		run.list = chosen
	}
	cwd, err := os.Getwd()
	if err != nil {
		return letThrough(err)
	}
	if root := repository.HostPath(cwd, gitOutput(cwd, "rev-parse", "--show-toplevel")); root != "" {
		run.root = root
	} else {
		run.root = cwd
	}
	// Cheap exits first: with no hook for this moment, no repository is opened.
	event := hooks.EventPrePush
	if name == "commit-msg" {
		event = hooks.EventPreCommit
	}
	if !anyHookAt(run.list, event) {
		return 0
	}
	if name == "commit-msg" && commitIsReplay(run.root) {
		return 0
	}
	session, err := repository.Opener{}.Open(ctx, run.root)
	if err != nil {
		return letThrough(err)
	}
	if closer, ok := session.(io.Closer); ok {
		defer closer.Close()
	}
	run.session = session

	var facts []hooks.Facts
	var result hooks.Result
	switch name {
	case "commit-msg":
		if len(args) < 1 {
			return letThrough(fmt.Errorf("no message file was given"))
		}
		facts, result, err = run.commit(ctx, args[0])
	default:
		facts, result, err = run.push(ctx, args, stdin)
	}
	if err != nil && len(result.Findings) == 0 && len(result.Failures) == 0 {
		return letThrough(err)
	}
	return run.answer(name, facts, result)
}

func anyHookAt(list []hooks.Hook, e hooks.Event) bool {
	for _, h := range list {
		if h.Enabled && slices.Contains(h.Stages(), e) {
			return true
		}
	}
	return false
}

// commitIsReplay reports a commit that rewrites or merges rather than writes:
// during a rebase or a merge the hooks would judge messages nobody is typing.
func commitIsReplay(root string) bool {
	for _, name := range []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD"} {
		path := repository.HostPath(root, gitOutput(root, "rev-parse", "--git-path", name))
		if path == "" {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// commit judges the commit being made: the message in the file Git passes, and
// the staged changes.
func (r *gitHookRun) commit(ctx context.Context, messageFile string) ([]hooks.Facts, hooks.Result, error) {
	// Git in WSL names a linked worktree's message file as Linux does.
	raw, err := os.ReadFile(repository.HostPath(r.root, messageFile))
	if err != nil {
		return nil, hooks.Result{}, err
	}
	message := stripComments(r.root, string(raw))
	subject, body, _ := strings.Cut(message, "\n")
	body = strings.TrimSpace(body)
	branch := gitOutput(r.root, "symbolic-ref", "--short", "-q", "HEAD")
	active := hooks.ActiveAt(hooks.EventPreCommit, r.list, branch)
	if len(active) == 0 {
		return nil, hooks.Result{}, nil
	}
	session, ok := r.session.(repository.CommitHookSession)
	if !ok {
		return nil, hooks.Result{}, fmt.Errorf("this repository cannot be checked")
	}
	needs := hooks.NeedsOf(active)
	facts, err := session.CommitHookFacts(ctx, repository.CommitHookRequest{Subject: strings.TrimSpace(subject), Body: body,
		Diff: needs.Diff, Paths: needs.Paths, Sizes: needs.Sizes, History: needs.History, HistoryPaths: needs.HistoryPaths})
	if err != nil {
		return nil, hooks.Result{}, err
	}
	facts.Root = r.root
	return []hooks.Facts{facts}, hooks.Evaluate(ctx, active, facts, hookCommandRunner(r.root, false)), nil
}

// stripComments drops the comment lines Git leaves in a message being edited.
func stripComments(root, text string) string {
	cmd := repository.GitCommand(context.Background(), root, "stripspace", "--strip-comments")
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "#") {
			kept = append(kept, l)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

const zeroHash = "0000000000000000000000000000000000000000"

// push judges each branch the push sends, as Git lists them on its input: the
// branch, where it goes, and whether it replaces what the remote has.
func (r *gitHookRun) push(ctx context.Context, args []string, stdin io.Reader) ([]hooks.Facts, hooks.Result, error) {
	session, ok := r.session.(repository.PushHookSession)
	if !ok {
		return nil, hooks.Result{}, fmt.Errorf("this repository cannot be checked")
	}
	remote := ""
	if len(args) > 0 && gitOutput(r.root, "config", "--get", "remote."+args[0]+".url") != "" {
		remote = args[0]
	}
	var all []hooks.Facts
	var result hooks.Result
	var failed error
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		localRef, localSHA, remoteRef, remoteSHA := fields[0], fields[1], fields[2], fields[3]
		// Deleting a ref, or pushing a tag, is not a branch of commits to judge.
		if localSHA == zeroHash || !strings.HasPrefix(remoteRef, "refs/heads/") {
			continue
		}
		// "git push origin HEAD" or a commit's name is a push of commits too,
		// though no local branch is named.
		branch, named := strings.CutPrefix(localRef, "refs/heads/")
		head := ""
		if !named {
			head = localSHA
			if branch = ""; localRef == "HEAD" {
				branch = gitOutput(r.root, "symbolic-ref", "--short", "-q", "HEAD")
			}
			if branch == "" {
				branch = strings.TrimPrefix(remoteRef, "refs/heads/")
			}
		}
		active := hooks.Active(r.list, branch)
		if len(active) == 0 {
			continue
		}
		needs := hooks.NeedsOf(active)
		req := repository.PushHookRequest{Branch: branch, Behind: needs.Behind, Diff: needs.Diff, Body: needs.Body,
			Paths: needs.Paths, Sizes: needs.Sizes, History: needs.History, HistoryPaths: needs.HistoryPaths, Force: remoteSHA != zeroHash && !isAncestor(r.root, remoteSHA, localSHA)}
		if remote != "" {
			req.Remote, req.Target = remote, strings.TrimPrefix(remoteRef, "refs/heads/")
		}
		if head != "" {
			req.Head, req.Target = head, strings.TrimPrefix(remoteRef, "refs/heads/")
		}
		facts, err := session.PushHookFacts(ctx, req)
		if err != nil {
			// The other branches are judged all the same: one that cannot be
			// read must not carry a blocked one through.
			failed = err
			fmt.Fprintln(r.stderr, trf("Could not check the branch %s: %s", branch, safeError(err)))
			continue
		}
		facts.Root = r.root
		one := hooks.Evaluate(ctx, active, facts, hookCommandRunner(r.root, false))
		all = append(all, facts)
		result.Findings = append(result.Findings, one.Findings...)
		result.Failures = append(result.Failures, one.Failures...)
		result.Ran += one.Ran
	}
	return all, result, cmp.Or(failed, scanner.Err())
}

// isAncestor reports whether old is contained in new. An object this repository
// lacks is not: a remote that moved on to commits never fetched is a push that
// would replace them.
func isAncestor(root, old, new string) bool {
	return repository.GitCommand(context.Background(), root, "merge-base", "--is-ancestor", old, new).Run() == nil
}

// answer prints what the hooks found, decides for Git and keeps the run for the
// app's hook history.
func (r *gitHookRun) answer(name string, facts []hooks.Facts, result hooks.Result) int {
	worst := result.Worst()
	if worst == "" && len(result.Failures) == 0 {
		if result.Ran > 0 {
			r.record(name, facts, result, "Passed", nil)
		}
		return 0
	}
	lines := hookFindingLines(result)
	fmt.Fprintln(r.stderr, tr("lazygitGo hooks found:"))
	for _, l := range lines {
		fmt.Fprintln(r.stderr, "  "+l)
	}
	code, outcome := r.decide(worst, result)
	r.record(name, facts, result, outcome, lines)
	return code
}

// decide is what Git is told: Block stops, a finding that asks goes to whoever
// is at the terminal, and a notice only informs. The outcome names the run in
// the history.
func (r *gitHookRun) decide(worst hooks.Severity, result hooks.Result) (int, string) {
	if worst == hooks.Info && len(result.Failures) == 0 {
		return 0, "Noted"
	}
	if worst == hooks.Block {
		fmt.Fprintln(r.stderr, tr("Stopped by a hook. Fix the cause, or turn the hook off in lazygitGo."))
		return 1, "Blocked"
	}
	if os.Getenv(hookAllowEnv) == "allow-warnings" {
		return 0, "Continued after asking"
	}
	tty, closeTTY := openHookTerminal()
	if tty == nil {
		fmt.Fprintln(r.stderr, tr("These need a person to answer. Run it from a terminal, or set LAZYGITGO_HOOKS=allow-warnings to let them through."))
		return 1, "Blocked"
	}
	defer closeTTY()
	fmt.Fprint(tty, tr("Continue anyway? [y/N] "))
	answer, _ := bufio.NewReader(tty).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(answer)); a == "y" || a == "yes" {
		return 0, "Continued after asking"
	}
	return 1, "Asked"
}

// record keeps the run where the app's hook history reads it.
func (r *gitHookRun) record(name string, facts []hooks.Facts, result hooks.Result, outcome string, lines []string) {
	entry := gitHookRunRecord{When: time.Now(), Source: "Git commit", Outcome: outcome, Lines: lines, Root: r.root}
	if name == "pre-push" {
		entry.Source = "Git push"
	}
	var branches []string
	for _, f := range facts {
		if f.Branch != "" && !slices.Contains(branches, f.Branch) {
			branches = append(branches, f.Branch)
		}
	}
	entry.Branch = strings.Join(branches, ", ")
	for _, f := range result.Findings {
		if !slices.Contains(entry.Hooks, f.HookName) {
			entry.Hooks = append(entry.Hooks, f.HookName)
		}
	}
	appendGitHookRun(r.dataDir, entry)
}

// openHookTerminal opens the person's terminal, which is not standard input: a
// pre-push hook's input is the list of refs. It returns nil when there is none.
// A variable so tests never wait on a real terminal.
var openHookTerminal = openTerminal

// gitOutput is the first line Git prints for args in dir, "" when it fails.
func gitOutput(dir string, args ...string) string {
	cmd := repository.GitCommand(context.Background(), dir, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(out.String(), "\n", 2)[0])
}
