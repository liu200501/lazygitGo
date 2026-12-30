package app

import (
	"errors"
	"os/exec"
	"slices"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// cloneProblem explains why a clone failed and what to do. Git's own words are
// shown under it.
type cloneProblem struct {
	title, description string
	action             string
	run                func(*app)
}

// cloneFailures are the ways only a clone fails.
func cloneFailures() []gitFailure {
	return []gitFailure{
		{plain: []string{"already exists and is not an empty directory"},
			title: "The destination folder is not empty", description: "Choose another folder, or move away what is in this one, then clone again.",
			action: "Choose folder", run: (*app).browseCloneParent},
		{plain: []string{"not found in upstream"},
			title: "The remote has no such branch", description: "Check the branch name, or leave it empty for the default branch."},
		{plain: []string{"could not create leading directories", "could not create work tree dir", "cannot mkdir"},
			title: "The destination folder could not be created", description: "Check that you may write there, or choose another folder.",
			action: "Choose folder", run: (*app).browseCloneParent},
		{signs: []string{"invalid path"},
			title: "This system does not allow a file name in the repository", description: "A file there has a name that cannot be written here. Rename it from another system, or leave its folder out with a sparse checkout."},
	}
}

// cloneProblemOf explains err. The access tokens saved in the app are for pull
// requests and do not reach Git, so a sign-in that failed is not sent there.
func cloneProblemOf(err error) cloneProblem {
	setup := func(a *app) { a.openGitReady(gitReadyGit) }
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return cloneProblem{"Git is not installed", "Install Git, or choose where it is, then clone again.", "Git setup", setup}
	case errors.Is(err, repository.ErrAuthentication):
		return cloneProblem{"Could not sign in to the remote", "For an HTTPS address, sign in through Git's credential helper. For SSH, load a key that your Git host knows. Then clone again.", "Git setup", setup}
	case errors.Is(err, repository.ErrHostKeyVerification):
		return cloneProblem{title: "The SSH host could not be verified", description: "The server's host key is unknown or has changed. Check that you are connecting to the right server, then trust it from a terminal with ssh."}
	case errors.Is(err, repository.ErrRemoteNotFound):
		return cloneProblem{"The remote repository was not found", "The address may be wrong, or the account Git signs in with may not have access to it.", "Git setup", setup}
	case errors.Is(err, repository.ErrRemoteUnreachable):
		return cloneProblem{title: "Could not reach the remote", description: "Check your network connection, VPN or proxy, and the remote's address, then try again."}
	}
	// Most of the others offer a page of the repository, which is not there.
	known := slices.DeleteFunc(gitFailures(), func(f gitFailure) bool {
		return f.run != nil && f.action != "Git setup" && f.action != "Git LFS"
	})
	if failure, _, ok := findGitFailure(append(cloneFailures(), known...), cloneErrorMessage(err)); ok {
		return cloneProblem{failure.title, failure.description, failure.action, failure.run}
	}
	return cloneProblem{}
}

// cloneCheckoutCommand writes the files of a clone that has only its history.
const cloneCheckoutCommand = "git restore --source=HEAD --staged --worktree :/"

// notifyCloneWithoutFiles tells of a clone that is there without its files, which
// would otherwise look as if everything had been deleted.
func (a *app) notifyCloneWithoutFiles(err error) {
	why := cloneProblemOf(err)
	text := tr("The history is here, but Git could not write the files, so they look deleted. Do not commit that. Solve the cause, then run this in a terminal:") +
		"\n" + cloneCheckoutCommand + "\n"
	if why.title != "" {
		text += tr(why.title) + "\n"
	}
	a.notifyToast(appToast{
		kind:        "warning",
		title:       "Cloned, but without its files",
		description: text + cloneErrorMessage(err),
		action:      "Run in terminal",
		onAction:    func() { a.typeLineInNewTerminal(cloneCheckoutCommand) },
		timeout:     60 * time.Second,
		keepTimeout: true,
	})
}
