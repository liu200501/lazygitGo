package app

import (
	"context"
	"errors"

	"github.com/FleetingEcho/lazygitGo/internal/gitmachine"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitInitOfferToastID keeps one offer on screen however many times a tab opens.
const gitInitOfferToastID = "git-init-offer"

// openGitDownloadPage sends the user to Git's official download page in their
// desktop browser. It does nothing in a window that cannot open links.
func (a *app) openGitDownloadPage() {
	if a.openExternalURL != nil {
		a.openExternalURL(repository.GitDownloadURL)
	}
}

// probeGit reads the installed Git off the UI thread and hands the result back
// on it, but only while the folder that asked is still the one open.
//
// needed lets the caller skip the hop back when the answer needs no reaction,
// so a healthy Git costs a repository tab no extra repaint.
func (a *app) probeGit(needed func(repository.GitInfo) bool, fn func(repository.GitInfo)) {
	detect := a.detectGit
	if detect == nil {
		detect = repository.DetectGit
	}
	available := a.gitAvailable
	generation := a.generation
	distribution, _, inWSL := repository.WSLLocation(cleanRepoPath(a.path))
	machine := machineGit.read
	go func() {
		defer a.recoverBackground()
		var info repository.GitInfo
		if inWSL {
			// The Git that counts is the distribution's.
			if state, err := machine(context.Background(), gitmachine.WSL(distribution)); err == nil {
				info = repository.GitInfo{Installed: state.Ready(), Path: state.Git, Version: state.Version, VersionKnown: state.VersionKnown}
			} else {
				info.Installed = true
			}
		} else if available == nil || available() {
			info = detect(context.Background())
		}
		if needed != nil && !needed(info) {
			return
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			fn(info)
		})
	}()
}

// checkGitAfterOpen runs after every tab opens. A Git that is too old always
// gets the upgrade question, and a plain folder gets the offer to turn Git on.
func (a *app) checkGitAfterOpen(offer bool) {
	if a.cardOnly {
		return // Asked for when it is opened as a tab.
	}
	a.checkGitLFSAfterOpen()
	a.loadKnownLFSLocks()
	a.suggestSSHForWSL()
	a.probeGit(func(info repository.GitInfo) bool {
		return offer || (info.Installed && info.TooOld)
	}, func(info repository.GitInfo) {
		if info.Installed && info.TooOld {
			a.askUpgradeGit(info)
		}
		if offer && a.editorOnlyWorkspace() && !a.location.IsRemote() {
			a.offerGitInit(info)
		}
	})
}

// gitBadges names the Git the window found: its version and where it lives.
func gitBadges(info repository.GitInfo) []confirmBadge {
	var badges []confirmBadge
	if info.VersionKnown {
		badges = append(badges, confirmBadge{tr("Git version"), info.Version.String()})
	}
	if info.Path != "" {
		badges = append(badges, confirmBadge{tr("Git path"), info.Path})
	}
	return badges
}

// askUpgradeGit tells the user their Git is older than the features need.
func (a *app) askUpgradeGit(info repository.GitInfo) {
	a.askConfirm(confirmRequest{
		title:        "Git needs an upgrade",
		message:      trf("Git %s is older than the minimum supported version %s. Some Git features may fail until you upgrade.", info.Version, repository.MinimumGitVersion),
		detail:       "Download the latest Git from git-scm.com.",
		badges:       gitBadges(info),
		confirmLabel: "Download",
		warning:      true,
		run:          a.openGitDownloadPage,
	})
}

// offerGitInit shows the dismissible notification for a plain folder. Closing
// it only hides it for now; "Never show again" is the permanent choice, and
// the toolbar button stays available either way.
func (a *app) offerGitInit(info repository.GitInfo) {
	if a.settings.GitInitOfferHidden {
		return
	}
	never := appToastAction{label: "Never show again", onAction: a.hideGitInitOffer}
	if machine, ok := a.gitMachine(); ok && !info.Installed {
		a.notifyMachineWithoutGit(machine.name)
		return
	}
	if !info.Installed {
		a.notifyToast(appToast{
			id:          gitInitOfferToastID,
			kind:        "warning",
			title:       "Git is not installed",
			description: tr("Install Git to unlock changes, history, branches and the other repository features."),
			action:      "Set up Git",
			onAction:    func() { a.openGitReady(gitReadyGit) },
			moreActions: []appToastAction{never},
			timeout:     -1,
		})
		return
	}
	a.notifyToast(appToast{
		id:          gitInitOfferToastID,
		kind:        "info",
		title:       "Use Git in this folder?",
		description: tr("Initialize a Git repository to unlock changes, history, branches and the other repository features."),
		action:      "Initialize Git",
		onAction:    a.confirmInitGit,
		moreActions: []appToastAction{never},
		timeout:     -1,
	})
}

// hideGitInitOffer is the permanent choice: the notification never returns.
func (a *app) hideGitInitOffer() {
	a.settings.GitInitOfferHidden = true
	a.saveSettings()
}

// confirmInitGit is the toolbar button and the notification action. It asks
// before it creates anything, and shows the ways to get Git when
// there is no Git to create it with.
func (a *app) confirmInitGit() {
	if !a.editorOnlyWorkspace() || a.location.IsRemote() {
		return
	}
	path := cleanRepoPath(a.path)
	a.probeGit(nil, func(info repository.GitInfo) {
		if !a.editorOnlyWorkspace() || cleanRepoPath(a.path) != path {
			return
		}
		if !info.Installed {
			a.openMachineGitReady(gitReadyGit)
			return
		}
		a.askConfirm(confirmRequest{
			title:        "Initialize Git here?",
			message:      trf("Create a Git repository in %s. Your files are not changed.", path),
			detail:       "This runs git init and unlocks changes, history, branches and the other repository features.",
			badges:       gitBadges(info),
			confirmLabel: "Initialize",
			run: func() {
				a.offerInitPath = path
				a.initializeRepository()
			},
		})
	})
}

// gitMissingOnOpen reports whether an open failed only because no Git exists.
func gitMissingOnOpen(err error) bool {
	return errors.Is(err, repository.ErrGitNotInstalled)
}
