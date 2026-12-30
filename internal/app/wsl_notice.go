package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

const wslNoticeToastID = "wsl-ssh-notice"

// suggestSSHForWSL says once a run, when a repository inside WSL is opened
// through the Windows share, that going over SSH is faster.
func (a *app) suggestSSHForWSL() {
	if a.settings.WSLNoticeHidden || a.wslNoticeShown || a.location.IsRemote() {
		return
	}
	if _, _, ok := repository.WSLLocation(cleanRepoPath(a.path)); !ok {
		return
	}
	a.wslNoticeShown = true
	a.notifyToast(appToast{
		id:          wslNoticeToastID,
		kind:        "info",
		title:       "This repository is inside WSL",
		description: tr("Opening it through the Windows share can be slow. For a faster experience, open it over SSH to WSL. That needs an SSH server running there."),
		action:      "Open SSH",
		onAction:    a.openSSHWorkspacePicker,
		moreActions: []appToastAction{{label: "Never show again", onAction: a.hideWSLNotice}},
		timeout:     -1,
	})
}

// hideWSLNotice is the permanent choice: the notification never returns.
func (a *app) hideWSLNotice() {
	a.settings.WSLNoticeHidden = true
	a.saveSettings()
}
