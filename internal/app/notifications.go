package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// toastLifetime is how long a notification shows when nobody is pointing at it.
const toastLifetime = 3 * time.Second

// appToast is a notification queued by an action. Actions run while the
// window is neither building nor holding a context, so they queue the toast
// and the next frame adds it to MyGo's list, which owns its time and place.
type appToast struct {
	id          string
	kind        string
	title       string
	description string
	action      string
	onAction    func()
	moreActions []appToastAction
	timeout     time.Duration
	keepTimeout bool
	// unexplained says the app does not know why it failed, so the failure may be
	// its own: the notice offers to report it.
	unexplained bool
}

// appToastAction adds a secondary action, such as Details beside Reveal,
// without hiding it in a notification's descriptive text.
type appToastAction struct {
	label    string
	onAction func()
}

// notifyToast queues a rich notification. A nonempty id replaces the visible
// notification in place, which keeps progress updates from accumulating.
// Descriptions must already be presentation-ready: translate known static text
// with tr/trf at the source, and leave dynamic paths and error payloads raw.
func (a *app) notifyToast(toast appToast) {
	toast.title = tr(toast.title)
	toast.description = repository.RedactSecrets(toast.description)
	toast.action = tr(toast.action)
	for index := range toast.moreActions {
		toast.moreActions[index].label = tr(toast.moreActions[index].label)
	}
	// Hidden tabs may publish progress for a long time without building a
	// frame. Coalesce here as well as in MyGo so those updates cannot grow an
	// unbounded pending queue while no flushToasts call can run.
	if toast.id != "" && toast.timeout < 0 {
		for index := range a.pendingToasts {
			if a.pendingToasts[index].id == toast.id && a.pendingToasts[index].timeout < 0 {
				a.pendingToasts[index] = toast
				return
			}
		}
	}
	a.pendingToasts = append(a.pendingToasts, toast)
}

// notify queues a toast as the result of what the user just did. kind picks
// the color and icon: "success", "error", or anything else for an aside.
// Descriptions stay as written: they may be Git, server, OS, or user payloads,
// which must never be offered to the translation catalog as message keys.
func (a *app) notify(kind, title, description string) {
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind:        kind,
		title:       tr(title),
		description: repository.RedactSecrets(description),
		timeout:     noticeTime(kind, description),
		unexplained: kind == "error",
	})
}

// noticeTime is how long a notice without a button stays. A failure has a
// reason to read, and stays longer the longer that is.
func noticeTime(kind, description string) time.Duration {
	if kind != "error" {
		return 4 * time.Second
	}
	return min(10*time.Second+time.Duration(utf8.RuneCountInString(description)/20)*time.Second, 20*time.Second)
}

// revealSavedFile shows a file in the desktop's file manager. It is a seam so a
// test can observe the request without opening a window.
var revealSavedFile = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// notifySaved reports a file the user asked to save, with an Open action that
// shows it in the file manager. Files of a remote workspace are written on this
// computer too, so the action is always local.
func (a *app) notifySaved(title, path string) {
	a.notifyToast(appToast{
		kind:        "success",
		title:       title,
		description: path,
		action:      "Open",
		onAction:    func() { revealSavedFile(path) },
		timeout:     8 * time.Second,
	})
}

// notifyTranslated is the explicit boundary for a static, app-authored
// description. Formatted descriptions should use trf at their call site so
// only the known format string is translated, not its dynamic arguments.
func (a *app) notifyTranslated(kind, title, description string) {
	a.notify(kind, title, tr(description))
}

// notifyError reports a failed action, with the way to the command log that
// holds the command and the rest of its output. A known recovery becomes the
// primary action instead of leaving the user to find it in Git's output.
func (a *app) notifyError(err error, targets ...commandLogFailureTarget) {
	if err == nil {
		return
	}
	var stack *repository.StackPushError
	if errors.As(err, &stack) {
		a.notifyStackPushError(stack, targets...)
		return
	}
	var half *pullPushError
	if errors.As(err, &half) {
		a.notifyPullPushStopped(half, targets...)
		return
	}
	var unrestored *bisectStashError
	if errors.As(err, &unrestored) {
		a.notifyBisectStashKept(unrestored)
		return
	}
	// What a hook wrote may name any failure, so none is looked for in it.
	if refused, ok := repository.AsHookRefused(err); ok {
		openLog := a.openGitCommandLog
		if len(targets) > 0 {
			openLog = a.openFailedCommandAction(&targets[0])
		}
		a.notifyHookRefused(refused, err, openLog)
		return
	}
	if errors.Is(err, repository.ErrPullRequestMissing) {
		a.notifyPullRequestMissing()
		return
	}
	// Nor is one without a remote: there is nothing to ask the host about.
	if errors.Is(err, repository.ErrNoRemote) {
		a.notifyToast(appToast{
			kind:        "info",
			title:       "Set up Git hosting",
			description: tr(repository.ErrNoRemote.Error()),
			action:      "View log",
			onAction:    a.openGitCommandLog,
			timeout:     8 * time.Second,
		})
		return
	}
	// A repository nothing is set up for is not a failure: say what to set up.
	if unsupportedHost(err) {
		a.notifyToast(appToast{
			kind:        "info",
			title:       "Set up Git hosting",
			description: tr("To see pull requests here, connect this repository's host in Git setup. GitHub, GitLab, Bitbucket and Gitea are supported."),
			action:      "Git setup",
			onAction:    a.openHostingAccess,
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(strings.ToLower(err.Error()), "gitea") {
		// Like Bitbucket, Gitea access comes from a token saved in Git hosting
		// settings rather than a CLI login.
		a.notifyToast(appToast{
			kind:        "info",
			title:       "Set up Gitea access",
			description: tr("Add a Gitea access token, or the repository's owner/repository, in Git setup, then retry. The server's answer is in the command log."),
			action:      "Git setup",
			onAction:    a.openHostingAccess,
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) && strings.Contains(strings.ToLower(err.Error()), "bitbucket") {
		// Bitbucket has no CLI to install or sign in to: access comes from a
		// token saved in Git setup.
		a.notifyToast(appToast{
			kind:        "info",
			title:       "Set up Bitbucket access",
			description: tr("Add a Bitbucket access token, or the repository's workspace/repository, in Git setup, then retry. The server's answer is in the command log."),
			action:      "Git setup",
			onAction:    a.openHostingAccess,
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPullRequestSetup) {
		tool := "gh"
		if strings.Contains(strings.ToLower(err.Error()), "glab") {
			tool = "glab"
		}
		a.notifyToast(appToast{
			kind:        "info",
			title:       trf("Set up %s for pull requests", tool),
			description: trf("Install %s or sign in with '%s auth login', then retry. The CLI output is in the command log.", tool, tool),
			action:      "View log",
			onAction:    a.openGitCommandLog,
			moreActions: []appToastAction{{label: trf("Set %s path", tool), onAction: func() { a.openHostingToolPath(tool) }}},
			timeout:     12 * time.Second,
		})
		return
	}
	if blocked, ok := repository.AsPullBlocked(err); ok && a.askPullBlocked(blocked) {
		return
	}
	if errors.Is(err, repository.ErrPullDiverged) {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Choose how to pull",
			description: tr("Your local and remote branches have diverged. Merge preserves both histories; rebase replays your local commits on top of the remote tip."),
			action:      "Merge",
			onAction:    func() { a.confirmPullStrategy(repository.PullMerge) },
			moreActions: []appToastAction{
				{label: "Rebase", onAction: func() { a.confirmPullStrategy(repository.PullRebase) }},
				{label: "View log", onAction: a.openGitCommandLog},
			},
			timeout: 12 * time.Second,
		})
		return
	}
	if errors.Is(err, repository.ErrPushRejected) {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Pull first, then push",
			description: tr("The remote branch has changes you do not have locally. Pull and resolve any conflicts, then push again."),
			action:      "Pull now",
			onAction:    a.confirmPull,
			moreActions: []appToastAction{
				{label: "Force push with lease", onAction: a.confirmForcePushWithLease},
				{label: "View log", onAction: a.openGitCommandLog},
			},
			timeout: 12 * time.Second,
		})
		return
	}
	openLog := a.openGitCommandLog
	if len(targets) > 0 {
		selected := targets[0]
		target := &selected
		openLog = a.openFailedCommandAction(target)
	}
	if errors.Is(err, repository.ErrPushRefused) {
		if toast, ok := a.gitFailureToast(err, openLog); ok {
			a.notifyToast(toast)
			return
		}
		description := tr("A rule there forbids it, such as a protected branch or a check of the commits. Its answer is in the command log. For a protected branch, push a branch of your own and open a request.")
		if answer := repository.ServerAnswer(err); answer != "" {
			next := tr("Do what it asks for, then push again.")
			if strings.Contains(strings.ToLower(answer), "protected branch") {
				next = tr("Push a branch of your own and open a request.")
			}
			description = tr("The server said:") + "\n" + shorten(answer, 220) + "\n" + next
		}
		a.notifyToast(appToast{
			kind:        "error",
			title:       "The server refused the push",
			description: description,
			action:      "View log",
			onAction:    a.openGitCommandLog,
			timeout:     18 * time.Second,
		})
		return
	}
	if denied, ok := repository.AsPermissionError(err); ok {
		// The operating system refused to change a file, which another user
		// owns. The same command with sudo runs in a terminal the user can see
		// and answer; nothing is run with more rights behind their back.
		toast := appToast{
			kind:        "error",
			title:       "Permission denied",
			description: tr("Some files cannot be changed with your permissions. Run the same command with sudo in a terminal, where you can type your password."),
			action:      "Run as sudo",
			onAction:    func() { a.typeLineInNewTerminal("sudo " + denied.Command) },
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     15 * time.Second,
		}
		if a.canRunWithSudo(denied) {
			// Ask for the password right here and run the command for the user;
			// the terminal stays one click away for anyone who prefers it.
			toast.description = tr("Some files cannot be changed with your permissions. Run the same command with sudo; you will be asked for your password.")
			toast.action = "Run with sudo"
			toast.onAction = func() { a.openSudoPassword(denied) }
			toast.moreActions = []appToastAction{
				{label: "Run in terminal", onAction: func() { a.typeLineInNewTerminal("sudo " + denied.Command) }},
				{label: "View log", onAction: a.openGitCommandLog},
			}
		}
		a.notifyToast(toast)
		return
	}
	if strings.Contains(err.Error(), ".lock") && strings.Contains(strings.ToLower(err.Error()), "file exists") {
		a.notifyToast(appToast{
			kind:        "error",
			title:       tr("Git is locked"),
			description: tr("Another Git process is running, or one stopped and left a .lock file in the .git folder. Wait for it to finish; if none is running, delete the lock file named in the log."),
			action:      tr("View log"),
			onAction:    a.openGitCommandLog,
			timeout:     12 * time.Second,
		})
		return
	}
	// Which remote it could not reach comes before what else Git says of it.
	if toast, ok := a.remoteAccessToast(err, openLog); ok {
		a.notifyToast(toast)
		return
	}
	if toast, ok := a.gitFailureToast(err, openLog); ok {
		a.notifyToast(toast)
		return
	}
	if pausedOnConflict(err) {
		// A rebase, merge, cherry-pick or revert that stops on a conflict is
		// a state to work in, not a failure: say so instead of echoing Git.
		a.notifyToast(appToast{
			kind:        "warning",
			title:       tr("Paused on a conflict"),
			description: tr("Resolve the conflicted files in Changes, then Continue, or Abort to go back."),
			action:      tr("Open Changes"),
			onAction:    func() { a.setWorkspaceTab(sectionChanges) },
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     12 * time.Second,
		})
		return
	}
	a.notifyActionFailed(err, openLog)
}

// notifyHookRefused tells that a hook stopped a commit or push.
func (a *app) notifyHookRefused(refused *repository.HookRefusedError, err error, openLog func()) {
	if !refused.Push {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "A Git hook refused the commit",
			description: tr("A check of this repository, such as pre-commit or commit-msg, stopped it. Fix what it says, then commit again.") + "\n" + safeError(err),
			action:      "View log",
			onAction:    openLog,
			timeout:     18 * time.Second,
		})
		return
	}
	a.notifyToast(appToast{
		kind:        "error",
		title:       "The push was stopped",
		description: tr("A pre-push hook on this computer may have refused it. What it said is in the log."),
		action:      "View log",
		onAction:    openLog,
		timeout:     14 * time.Second,
	})
}

// notifyStackPushError tells which of several branches stopped the push. What
// the plain message offers is for the branch that is checked out.
func (a *app) notifyStackPushError(stack *repository.StackPushError, targets ...commandLogFailureTarget) {
	where := trf("The push stopped at %s.", stack.Branch)
	if len(stack.Pushed) > 0 {
		where += " " + trf("Already pushed: %s.", strings.Join(stack.Pushed, ", "))
	}
	if stack.Branch != a.snapshot.Branch && errors.Is(stack.Err, repository.ErrPushRejected) {
		a.notifyToast(appToast{
			kind:        "error",
			title:       "Pull first, then push",
			description: where + "\n" + tr("Its remote branch has changes you do not have locally. Check that branch out and pull it, then push again."),
			action:      "Open Branches",
			onAction:    func() { a.setWorkspaceTab(sectionBranches) },
			moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
			timeout:     14 * time.Second,
		})
		return
	}
	a.notifyErrorAfter(where, stack.Err, targets...)
}

// notifyErrorAfter is notifyError with words of its own before the reason.
func (a *app) notifyErrorAfter(lead string, err error, targets ...commandLogFailureTarget) {
	before := len(a.pendingToasts)
	a.notifyError(err, targets...)
	for i := before; i < len(a.pendingToasts); i++ {
		a.pendingToasts[i].description = strings.TrimSpace(lead + "\n" + a.pendingToasts[i].description)
	}
}

// pullPushError is a pull and push that stopped on the way: pulled says that
// the pull is done, and only the push is not.
type pullPushError struct {
	pulled bool
	err    error
}

func (e *pullPushError) Error() string { return e.err.Error() }
func (e *pullPushError) Unwrap() error { return e.err }

func (a *app) notifyPullPushStopped(half *pullPushError, targets ...commandLogFailureTarget) {
	lead := tr("The pull did not finish, so nothing was pushed.")
	if half.pulled {
		lead = tr("The pull is done, but the push is not.")
	}
	a.notifyErrorAfter(lead, half.err, targets...)
}

func (a *app) notifyActionFailed(err error, openLog func()) {
	a.pendingToasts = append(a.pendingToasts, appToast{
		kind:        "error",
		title:       tr("Git action failed"),
		description: safeError(err),
		action:      tr("View log"),
		onAction:    openLog,
		timeout:     14 * time.Second,
		unexplained: true,
	})
}

// pausedOnConflict says that Git stopped for the user to resolve a conflict.
func pausedOnConflict(err error) bool {
	if err == nil {
		return false
	}
	if _, refused := repository.AsHookRefused(err); refused {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "could not apply") ||
		strings.Contains(lower, "conflict (") || strings.Contains(lower, "resolve all conflicts") ||
		strings.Contains(lower, "automatic merge failed")
}

// safeError is the presentation boundary for errors from Git and the OS.
// Keeping it beside the notification boundary makes it difficult for a new
// pane or action to accidentally display a credential-bearing remote URL.
func safeError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, repository.ErrNoRemote) {
		return tr(repository.ErrNoRemote.Error())
	}
	var stopped *repository.SplitStoppedError
	if errors.As(err, &stopped) {
		return trf("%d of %d commits were made. The other files are still staged.", stopped.Done, stopped.Total) + "\n" + safeError(stopped.Err)
	}
	var again *repository.StagedEditedAgainError
	if errors.As(err, &again) {
		return tr("Nothing was stashed. These files were edited again after staging, so only their staged part cannot be taken out. Stage or stash the whole file instead:") +
			"\n" + branchNameList(again.Paths)
	}
	if errors.Is(err, repository.ErrSplitChanged) {
		return tr("The branch or the changes moved since the preview. Open it again.")
	}
	if errors.Is(err, repository.ErrJJLineConflict) {
		return tr("Resolve jj conflicts before viewing line history.")
	}
	if errors.Is(err, repository.ErrJJOperationChanged) {
		return tr("The jj operation changed. Refresh and try again.")
	}
	if errors.Is(err, repository.ErrJJWorkingCopyChanged) {
		return tr("The working copy changed. Review your draft before applying it.")
	}
	if message, ok := hostingFailure(err); ok {
		return message
	}
	return repository.RedactSecrets(dropRepeatedOutput(err.Error()))
}

// hostingFailure tells what the hosting layer says in the app's own words in
// the reader's language, beside the server's own.
func hostingFailure(err error) (string, bool) {
	var (
		access  *forge.AccessError
		upload  *notUploadedError
		files   *forge.FilesError
		notice  forge.Notice
		refusal repository.UploadRefusal
	)
	// The one that wraps the others comes first.
	switch {
	case errors.As(err, &upload):
		return trf("%s was not uploaded, so nothing was posted.", upload.name) + " " + safeError(upload.err), true
	case errors.As(err, &files) && files.Posted:
		return tr("It was posted without its files.") + " " + safeError(files.Err), true
	case files != nil:
		return tr("The file was not uploaded, so nothing was posted.") + " " + safeError(files.Err), true
	case errors.As(err, &access):
		return tr(access.Hint) + " " + safeError(access.Err), true
	case errors.As(err, &notice):
		return tr(string(notice)), true
	case errors.As(err, &refusal):
		return tr(string(refusal)), true
	}
	return "", false
}

// dropRepeatedOutput removes git's output when a message carries it twice: a
// failed command's error already is its output, and wrappers append it again.
func dropRepeatedOutput(message string) string {
	i := strings.LastIndex(message, "\n: ")
	if i < 0 {
		return message
	}
	head := strings.TrimSpace(message[:i])
	if !strings.HasSuffix(head, strings.TrimSpace(message[i+len("\n: "):])) {
		return message
	}
	return head
}

// notifyCopy says that something was copied, unless the user wants no word of it.
func (a *app) notifyCopy(title, description string) {
	if !a.settings.CopyToastsOff {
		a.notify("success", title, description)
	}
}

// notifyTerminalCopy says that a terminal copied text, but not what: it may hold
// anything, and notifications are kept in a log. One at a time shows.
func (a *app) notifyTerminalCopy(text string) {
	if text == "" || a.settings.CopyToastsOff {
		return
	}
	description := trf("%d characters", utf8.RuneCountInString(text))
	if lines := strings.Count(strings.TrimRight(text, "\r\n"), "\n") + 1; lines > 1 {
		description = trf("%d lines", lines)
	}
	a.notifyToast(appToast{id: "terminal-copy", kind: "success", title: "Copied", description: description, timeout: toastLifetime})
}

// notifyCopied writes text to the clipboard and says so, so a copy is never
// silent: what was copied is named, and the value itself shows for the ones
// that are hard to see (a hash, a branch name).
func (a *app) notifyCopied(services uiServices, what, text string) {
	services.WriteClipboard(text)
	a.notifyCopy(tr("Copied ")+tr(what), text)
}

// shorten keeps a toast description to one readable line or two.
func shorten(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// toastExtras are the actions a showing toast offers beside its first one,
// which a ui.Toast cannot carry.
var toastExtras = map[string][]appToastAction{}

// flushToasts shows the notifications queued since the last change.
func (a *app) flushToasts(window *ui.Context) {
	if len(a.pendingToasts) == 0 {
		return
	}
	workspace := a.notificationWorkspace()
	if a.notificationHistories == nil {
		a.notificationHistories = make(map[string]*notificationHistory)
	}
	history := a.notificationHistories[workspace]
	if history == nil {
		history = &notificationHistory{}
		a.notificationHistories[workspace] = history
	}
	if a.activeToasts == nil {
		a.activeToasts = make(map[string]int)
	}
	source := repoName(workspace)
	for _, pending := range a.pendingToasts {
		// Every notification goes away after the same short time, whatever
		// asked for longer. The toolkit stops the clock while the pointer is
		// on it or focus is in it, so a notification being read stays. Only
		// a progress notification, which asks to stay until it is replaced
		// (a negative timeout), keeps showing.
		// A notification that asks the user to choose something (pull with
		// merge or rebase, open Changes, install a language server) can keep
		// the longer time it asked for so the user has time to decide.
		offersChoice := (len(pending.moreActions) > 0 && pending.kind != "success") || pending.kind == "error"
		if pending.timeout >= 0 && !offersChoice && !pending.keepTimeout {
			pending.timeout = toastLifetime
		}
		id := fmt.Sprintf("app-toast-%p-%p-%d", a, history, history.seq+1)
		if pending.id != "" {
			id = fmt.Sprintf("app-toast-%p-%p:%s", a, history, pending.id)
		}
		record := history.record(window.Now(), source, pending, a.activeToasts[id])
		a.activeToasts[id] = record.seq
		if pending.unexplained {
			title, description := pending.title, pending.description
			pending.moreActions = append(slices.Clone(pending.moreActions), appToastAction{
				label: tr("Report a problem"), onAction: func() { a.reportProblem(title, description) },
			})
		}
		if len(pending.moreActions) > 0 {
			toastExtras[id] = pending.moreActions
		} else {
			delete(toastExtras, id)
		}
		window.AddToast(ui.Toast{
			ID:          id,
			Title:       record.title,
			Description: shorten(record.description, 320),
			Type:        pending.kind,
			Timeout:     pending.timeout,
			Action:      pending.action,
			OnAction:    handler(pending.onAction),
			OnClose: safeEvent0(func() {
				delete(a.activeToasts, id)
				delete(toastExtras, id)
			}),
		})
	}
	a.pendingToasts = nil
	if a.commandLogOpen {
		redraw()
	}
}

func (a *app) dismissToasts(window *ui.Context) {
	for id := range a.activeToasts {
		window.CloseToast(id)
	}
}

// toastTop is how far under the window's chrome the notifications start: below
// the header of a repository, or the bar of the card at the terminals, whose
// buttons they would cover.
const toastTop float32 = 48

// toastViewport gives the notifications the app's look: a card at the top
// right, below the window's own chrome and the header, colored by what it reports, with a
// close control and the action the notification offers, such as opening the
// command log after a failure. The newest sits highest, where a new one
// always shows in the same place, clear of the work the eye was reading. The
// window's root view calls it once.
func toastViewport(topInset float32) {
	ui.ToastViewportBase(func(viewport ui.Element) {
		// Placed by its offsets, so that with no notification it takes no
		// room and no clicks.
		viewport.Style(s.Position(s.Absolute), s.Top(topInset+toastTop), s.Right(16),
			s.Align(s.End), s.Reverse(true), s.Gap(8))
	}, toastCard)
}

func toastCard(toast ui.ToastParts) {
	icon := appIcon
	color := s.Palette.Accent
	switch toast.Type {
	case "error":
		icon, color = conflictIcon, s.Palette.Danger
	case "success":
		icon, color = commitIcon, s.Palette.Success
	}
	small := themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) })
	// The toasts are made as they come, outside any view of the app's.
	toast.Root.Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Padding(10, 12), s.MaxWidth(400),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 2)) }),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(color.Alpha(0.55)),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.22)}))
	toast.Root.Children(func() {
		ui.Icon(icon).Style(s.FontSize(15), s.TextColor(color), s.Padding(1, 0))
		ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
			ui.Text(toast.Title).Style(s.FontWeight(s.Bold))
			if toast.Description != "" {
				ui.Text(toast.Description).Style(s.TextColor(s.Palette.TextMuted), small, s.MaxWidth(320))
			}
			extras := toastExtras[toast.ID]
			if toast.Action == "" && len(extras) == 0 {
				return
			}
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				label := func(button ui.Element, text string) {
					button.Style(s.Padding(2, 0), s.AlignSelf(s.Start), s.TextColor(color)).Children(func() {
						ui.Text(text).Style(small, s.FontWeight(s.Bold))
					})
				}
				if toast.Action != "" {
					label(toast.ActionButton(), toast.Action)
				}
				for _, extra := range extras {
					button := toast.CloseButton().Label(extra.label)
					button.OnClick(handler(func() {
						if extra.onAction != nil {
							extra.onAction()
						}
						toast.Dismiss()
					}))
					label(button, extra.label)
				}
			})
		})
		toast.CloseButton().Label(tr("Dismiss notification")).Style(s.Padding(2)).Children(func() {
			ui.Icon(closeIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
		})
	})
}

// toastLook picks the icon and color a notification's kind shows with.
func toastLook(theme *ui.Theme, kind string) (*ui.SVG, s.Color) {
	switch kind {
	case "error":
		return conflictIcon, theme.Danger
	case "success":
		return commitIcon, theme.Success
	default:
		return appIcon, theme.Accent
	}
}

// notifyHostingNotApplied tells the user Git hosting is switched off for this
// repository and offers the way out: the configuration modal. One toast at a
// time, replaced in place, however many actions run into it.
func (a *app) notifyHostingNotApplied() {
	a.notifyToast(appToast{
		id:          "hosting-not-applied",
		kind:        "error",
		title:       "Git hosting is not applied",
		description: tr(hostingNotAppliedMessage),
		action:      "Set up configuration",
		onAction:    a.openHostingAccess,
		timeout:     12 * time.Second,
	})
}

// notifyPullRequestMissing keeps a non-existent PR distinct from a missing
// or unauthenticated CLI.
func (a *app) notifyPullRequestMissing() {
	a.notifyToast(appToast{
		kind:     "info",
		title:    tr("No pull request for this branch"),
		action:   "View log",
		onAction: a.openGitCommandLog,
		timeout:  10 * time.Second,
	})
}
