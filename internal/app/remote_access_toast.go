package app

import (
	"errors"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// remoteAccessToast turns the failures of reaching a remote into what the user
// should do next, in place of Git's wording: sign-in that needs an access token
// or key, a host key to trust, a remote that is not there or not reachable. The
// first action is the fix; the log stays one click away. The error text itself
// is left out of the toast, as it can name the remote's address.
func (a *app) remoteAccessToast(err error, openLog func()) (appToast, bool) {
	toast := appToast{kind: "error", timeout: 14 * time.Second,
		moreActions: []appToastAction{{label: "View log", onAction: openLog}}}
	switch {
	case errors.Is(err, repository.ErrAuthentication):
		toast.title = "Could not sign in to the remote"
		toast.description = tr("Git was not allowed in. Add an access token for your Git host (GitLab or GitHub), or check that your SSH key is loaded, then try again.")
		toast.action, toast.onAction = "Set up access", a.openHostingAccess
		// Git inside WSL signs in with that distribution's own credentials;
		// the app's access tokens do not reach it.
		if flit.IsWSL(a.snapshot.Root) {
			toast.description = tr("Git was not allowed in. This repository is inside WSL, so set up a Git credential helper or load your SSH key there, then try again.")
			toast.action, toast.onAction = "View log", openLog
			toast.moreActions = nil
		}
	case errors.Is(err, repository.ErrHostKeyVerification):
		toast.title = "The SSH host could not be verified"
		toast.description = tr("The server's host key is unknown or has changed. Check that you are connecting to the right server, then trust it from a terminal with ssh.")
		toast.action, toast.onAction = "View log", openLog
		toast.moreActions = nil
	case errors.Is(err, repository.ErrRemoteNotFound):
		toast.title = "The remote repository was not found"
		toast.description = tr("The address may be wrong, or your account may not have access to it. Check the remote's address, or add an access token for the host.")
		toast.action, toast.onAction = "Set up access", a.openHostingAccess
		toast.moreActions = append(toast.moreActions, appToastAction{label: "Manage remotes", onAction: a.openRemoteManager})
	case errors.Is(err, repository.ErrRemoteUnreachable):
		toast.title = "Could not reach the remote"
		toast.description = tr("Check your network connection, VPN or proxy, and the remote's address, then try again.")
		toast.action, toast.onAction = "View log", openLog
		toast.moreActions = nil
	default:
		return appToast{}, false
	}
	return toast, true
}
