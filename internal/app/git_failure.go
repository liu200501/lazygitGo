package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitFailure explains one way Git refuses an action: what happened, in the
// user's terms, and where to go on. Git's own line is shown under it.
type gitFailure struct {
	// signs are lower-case parts of a line that Git writes as fatal or error.
	signs []string
	// plain are parts Git also writes without either word.
	plain              []string
	kind               string
	title, description string
	action             string
	run                func(a *app)
	more               []gitFailureAction
}

type gitFailureAction struct {
	label string
	run   func(a *app)
}

func failureOpens(section int) func(*app) {
	return func(a *app) { a.setWorkspaceTab(section) }
}

// gitFailures are looked through in order, so a narrow sign stands before a wide
// one. The words are those of Git in English, which the session asks it for.
func gitFailures() []gitFailure {
	return []gitFailure{
		{plain: []string{"please tell me who you are", "unable to auto-detect email address", "empty ident name", "identity unknown"},
			title: "Git does not know who you are", description: "A commit needs a name and an email. Set them once, then try again.",
			action: "Git setup", run: func(a *app) { a.openGitReady(gitReadyGit) }},
		{signs: []string{"failed to sign the data", "couldn't load public key", "couldn't sign message", "no private key found for public key"},
			title: "Git could not sign it", description: "Signing is on, but the GPG or SSH key did not work. Check that the key exists and is unlocked, or turn signing off in your Git configuration."},
		{plain: []string{"no space left on device", "disk quota exceeded", "read-only file system"},
			title: "Git could not write to the disk", description: "The disk is full or read-only. Make room, then try again."},
		{plain: []string{"index file corrupt", "index file smaller than expected", "inflate: data stream error"}, signs: []string{"loose object", "unable to read tree"},
			title: "The repository's data is damaged", description: "Git cannot read part of its own data. Copy the folder before you repair anything. Then run git fsck in a terminal, or clone again and move your changes over."},
		{signs: []string{"dubious ownership"},
			title: "Git does not trust this folder", description: "Another user owns it. If you trust it, add it to safe.directory with the command in the log."},
		{plain: []string{"filename too long", "file name too long"},
			title: "A path is too long for this system", description: "On Windows, run git config --global core.longpaths true, or move the repository to a shorter folder."},
		{plain: []string{"unable to unlink", "unlink of file", "device or resource busy", "being used by another process"},
			title: "A file is in use", description: "Another program holds a file that Git has to replace. Close it, then try again."},

		{plain: []string{"because you have unmerged files", "resolve your current index first", ": needs merge", "unresolved conflict", "you have unmerged paths"},
			kind: "warning", title: "Resolve the conflicts first", description: "Some files still have conflicts. Resolve them in Changes, then try again.",
			action: "Open Changes", run: failureOpens(sectionChanges)},
		{plain: []string{"cannot switch branch while", "already a rebase-merge directory", "already a rebase-apply directory", "is already in progress", "you have not concluded your"},
			kind: "warning", title: "Another operation is not finished", description: "A merge, rebase, cherry-pick or revert is still under way. Continue or abort it in Changes, then try again.",
			action: "Open Changes", run: failureOpens(sectionChanges)},
		{plain: []string{"untracked working tree files would be", "already exists, no checkout", "could not restore untracked files"},
			kind: "warning", title: "Untracked files are in the way", description: "Git would have to write over files it does not track, so it stopped. Commit, move or delete them, then try again.",
			action: "Open Changes", run: failureOpens(sectionChanges)},
		{plain: []string{"your local changes to the following files", "your local changes would be overwritten", "you have unstaged changes", "index contains uncommitted changes", "not uptodate. cannot merge", "please commit or stash them"},
			kind: "warning", title: "Uncommitted changes are in the way", description: "Git stopped so that they are not lost. Commit or stash them, then try again.",
			action: "Stash changes", run: (*app).openStashForm, more: []gitFailureAction{{"Open Changes", failureOpens(sectionChanges)}}},

		{plain: []string{"cherry-pick is now empty", "patch is empty"},
			kind: "warning", title: "This commit changes nothing here", description: "Its changes are already on this branch. Skip or abort the operation in Changes.",
			action: "Open Changes", run: failureOpens(sectionChanges)},
		{plain: []string{"nothing to commit", "nothing added to commit", "no changes added to commit"},
			kind: "info", title: "Nothing to commit", description: "Stage the changes you want in the commit first.",
			action: "Open Changes", run: failureOpens(sectionChanges)},
		{plain: []string{"do not have the initial commit", "does not have any commits yet"}, signs: []string{"'head' is not a commit"},
			kind: "info", title: "There is no commit yet", description: "This needs at least one commit. Make the first one, then try again.",
			action: "Open Changes", run: failureOpens(sectionChanges)},

		{signs: []string{"used by worktree at", "checked out at '"},
			title: "Another worktree uses this branch", description: "A branch can be checked out in one worktree only, and cannot be deleted while it is. Work in that worktree, or switch it to another branch.",
			action: "Open Worktrees", run: failureOpens(sectionWorktrees)},
		{signs: []string{"is not fully merged"},
			title: "The branch has commits found nowhere else", description: "Deleting it would lose them. Merge it first, or force the deletion if you do not need them.",
			action: "Open Branches", run: failureOpens(sectionBranches)},
		{signs: []string{"exists; cannot create"},
			title: "The name clashes with another branch", description: "Git cannot keep both a name and a name under it, such as fix and fix/login. Rename or delete one. If the other is an old remote branch, fetch with pruning on.",
			action: "Open Branches", run: failureOpens(sectionBranches)},
		{signs: []string{"cannot lock ref"},
			title: "The branch moved meanwhile", description: "Something else changed it while Git worked. Refresh, then try again.",
			action: "Refresh", run: (*app).beginRefresh},
		{signs: []string{"already exists"},
			title: "That name is already taken", description: "Choose another name, or rename or delete what has it."},
		{signs: []string{"is not a valid branch name", "is not a valid tag name", "is not a valid remote name"},
			title: "Git does not allow that name", description: "Leave out spaces, two dots in a row and the characters ~ ^ : ? * [ and \\. A name cannot end in a slash or .lock."},
		{signs: []string{"refusing to merge unrelated histories"},
			title: "These branches share no history", description: "They began as separate repositories, so Git will not merge them by itself. Check that you chose the right branch or remote."},
		{plain: []string{"not possible to fast-forward", "can't be fast-forwarded"}, signs: []string{"has diverged from"},
			title: "The branches have diverged", description: "Both sides have commits of their own, so the branch cannot simply move forward. Check it out, then merge or rebase.",
			action: "Open Branches", run: failureOpens(sectionBranches)},
		{signs: []string{"is a merge but no -m option"},
			title: "This is a merge commit", description: "Git cannot tell which side of it to use. Choose the ordinary commits inside the merge instead."},
		{plain: []string{"no such ref was fetched", "couldn't find remote ref", "remote ref does not exist"},
			title: "The branch is gone from the remote", description: "It was deleted or renamed there. Fetch to update the list, then choose another upstream or push the branch again.",
			action: "Fetch", run: (*app).beginFetch, more: []gitFailureAction{{"Open Branches", failureOpens(sectionBranches)}}},
		{plain: []string{"not something we can merge"}, signs: []string{"did not match any file(s) known", "bad revision", "unknown revision or path", "not a valid object name", "invalid reference", "is not a commit"},
			title: "Git cannot find it any more", description: "The branch, commit or file was moved or deleted since the list was read. Refresh, then try again.",
			action: "Refresh", run: (*app).beginRefresh},
		{signs: []string{"patch does not apply", "patch failed", "corrupt patch"},
			title: "The change no longer fits the file", description: "The file changed since this was read. Refresh, then choose the lines again. A patch from elsewhere may belong to another version.",
			action: "Refresh", run: (*app).beginRefresh},

		{signs: []string{"contains modified or untracked files"},
			title: "The worktree has uncommitted work", description: "Commit or stash it there first, or force the removal if you do not need it.",
			action: "Open Worktrees", run: failureOpens(sectionWorktrees)},
		{signs: []string{"locked working tree"},
			title: "The worktree is locked", description: "Unlock it first, then try again.",
			action: "Open Worktrees", run: failureOpens(sectionWorktrees)},
		{signs: []string{"does not have a commit checked out"},
			title: "A folder holds another repository", description: "It has no commit yet, so Git cannot add it. Commit inside it first, or add the folder to .gitignore."},
		{plain: []string{"ignored by one of your .gitignore files"},
			title: "The file is ignored", description: "A rule in .gitignore leaves it out. Change the rule to add it."},
		{plain: []string{"outside of your sparse-checkout"},
			title: "The file is outside the sparse checkout", description: "This worktree holds only some folders. Add the file's folder to them first.",
			action: "Open Worktrees", run: failureOpens(sectionWorktrees)},
		{signs: []string{"would be replaced by lf in", "would be replaced by crlf in"},
			title: "Git refused the line endings", description: "core.safecrlf stops files whose line endings would not survive. Convert the file to one kind of line ending, or set core.safecrlf to warn."},

		{plain: []string{"git-lfs: command not found", "git-lfs: not found", "'git-lfs' was not found", "'lfs' is not a git command"},
			title: "Git LFS is missing", description: "This repository keeps large files in Git LFS. Install it or choose where it is, then try again.",
			action: "Git LFS", run: (*app).openGitLFSPath},
		{plain: []string{"smudge filter lfs failed", "clean filter 'lfs' failed"},
			title: "Git LFS could not get a file", description: "The large file may be missing on the server, or you may not have access to it. The log says which one."},
		{signs: []string{"did not contain", "not our ref", "unadvertised object"},
			title: "The submodule's commit is not on its remote", description: "Whoever recorded it may not have pushed it. Ask them to push the submodule, or point it at another commit.",
			action: "Open Submodules", run: failureOpens(sectionSubmodules)},

		{plain: []string{"ssl certificate problem", "certificate verification failed", "certificate verify failed"},
			title: "The server's certificate is not trusted", description: "It may have expired, or belong to a company server or proxy whose certificate this computer does not know. Install that certificate rather than turning the check off."},
		{plain: []string{"early eof", "rpc failed", "unexpected disconnect", "hung up unexpectedly", "connection was reset", "connection reset by peer", "connection closed by", "could not read from remote repository"},
			title: "The connection to the remote broke off", description: "The network, a VPN or a proxy may have cut it, or the server refused it. Try again; the log has the server's answer."},
		{plain: []string{"unknown option `", "unknown switch `"},
			title: "This Git is too old for that", description: "Update Git, then try again.",
			action: "Git setup", run: func(a *app) { a.openGitReady(gitReadyGit) }},
		{signs: []string{"failed to push some refs"},
			title: "The push was stopped", description: "A pre-push hook on this computer may have refused it. What it said is in the log."},
	}
}

// pushRefusals are the rules of a server worth naming.
func pushRefusals() []gitFailure {
	return []gitFailure{
		{plain: []string{"file size limit", "large files detected"},
			title: "A file is too large for the server", description: "Deleting it in a new commit is not enough: it has to leave the commits that are not pushed yet. Take it out of them, or track it with Git LFS."},
		{plain: []string{"push protection", "contains secrets", "secret detected"},
			title: "The server found a secret in the commits", description: "Take the password or key out of the commits that are not pushed yet, and replace it with a new one if others may have seen it."},
		{plain: []string{"gh007", "publish a private email"},
			title: "The push would publish your private email", description: "Use the no-reply address of your host for commits, change the author of those not pushed yet, then push again.",
			action: "Git setup", run: func(a *app) { a.openGitReady(gitReadyGit) }},
	}
}

// findGitFailure gives the first of failures that message holds a sign of, and
// the line it was on.
func findGitFailure(failures []gitFailure, message string) (gitFailure, string, bool) {
	lines := strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n")
	for _, failure := range failures {
		for i, line := range lines {
			lower := strings.ToLower(line)
			has := func(sign string) bool { return strings.Contains(lower, sign) }
			stated := has("fatal: ") || has("error: ")
			if !slices.ContainsFunc(failure.plain, has) && (!stated || !slices.ContainsFunc(failure.signs, has)) {
				continue
			}
			// The files are listed under the line, set in.
			var files []string
			for _, next := range lines[i+1:] {
				if !strings.HasPrefix(next, "\t") && !strings.HasPrefix(next, "  ") {
					break
				}
				files = append(files, strings.TrimSpace(next))
			}
			if strings.HasSuffix(strings.TrimSpace(line), ":") && len(files) > 0 {
				return failure, branchNameList(files), true
			}
			return failure, gitsOwnWords(line), true
		}
	}
	return gitFailure{}, "", false
}

// gitsOwnWords is a line of Git's without the app's and Git's prefixes.
func gitsOwnWords(line string) string {
	for _, mark := range []string{"fatal: ", "error: ", "hint: "} {
		if i := strings.LastIndex(line, mark); i >= 0 {
			line = line[i+len(mark):]
		}
	}
	return strings.TrimSpace(line)
}

// gitFailureToast explains err, when it is one of the ways Git is known to fail.
func (a *app) gitFailureToast(err error, openLog func()) (appToast, bool) {
	toast := func(failure gitFailure, detail string) (appToast, bool) {
		notice := appToast{kind: failure.kind, title: tr(failure.title), description: tr(failure.description), timeout: 14 * time.Second}
		if notice.kind == "" {
			notice.kind = "error"
		}
		if detail != "" {
			notice.description += "\n" + detail
		}
		viewLog := appToastAction{label: "View log", onAction: openLog}
		if failure.run == nil {
			notice.action, notice.onAction = viewLog.label, viewLog.onAction
			return notice, true
		}
		notice.action, notice.onAction = failure.action, func() { failure.run(a) }
		for _, more := range failure.more {
			notice.moreActions = append(notice.moreActions, appToastAction{label: more.label, onAction: func() { more.run(a) }})
		}
		notice.moreActions = append(notice.moreActions, viewLog)
		return notice, true
	}
	switch {
	case errors.Is(err, repository.ErrPushLeaseRejected):
		return toast(gitFailure{title: "The remote changed since your last fetch",
			description: "A force push now would remove commits you have not seen. Fetch, look at what is new, then decide.",
			action:      "Fetch", run: (*app).beginFetch}, "")
	case errors.Is(err, repository.ErrNoUpstream):
		return toast(gitFailure{kind: "info", title: "This branch follows no remote branch",
			description: "Push it to create one, or choose its upstream in Branches.",
			action:      "Push", run: (*app).confirmPush, more: []gitFailureAction{{"Open Branches", failureOpens(sectionBranches)}}}, "")
	case errors.Is(err, repository.ErrPromptCancelled):
		return toast(gitFailure{kind: "info", title: "Sign-in was cancelled", description: "Nothing was sent or received. Try again when you are ready."}, "")
	case errors.Is(err, context.DeadlineExceeded):
		return toast(gitFailure{title: "Git took too long", description: "It was stopped. The network may be slow or a prompt may be waiting; the log shows how far it got."}, "")
	}
	message := repository.RedactSecrets(dropRepeatedOutput(err.Error()))
	if safeError(err) != message {
		return appToast{}, false // it has words of its own
	}
	if errors.Is(err, repository.ErrPushRefused) {
		if failure, detail, ok := findGitFailure(pushRefusals(), message); ok {
			return toast(failure, detail)
		}
		return appToast{}, false
	}
	// A stash that conflicts leaves no operation to continue or abort.
	if strings.HasPrefix(message, "apply stash: ") && pausedOnConflict(err) {
		return toast(gitFailure{kind: "warning", title: "The stash conflicts with your files",
			description: "Resolve the conflicted files in Changes. The stash is kept; drop it once you are done.",
			action:      "Open Changes", run: failureOpens(sectionChanges)}, "")
	}
	if pausedOnConflict(err) {
		return appToast{}, false
	}
	if failure, detail, ok := findGitFailure(gitFailures(), message); ok {
		return toast(failure, detail)
	}
	return appToast{}, false
}
