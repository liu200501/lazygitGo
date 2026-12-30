package app

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// deepLinkTarget is what a link asked to see of the repository being opened. It
// belongs to one opening: another folder opened in the page leaves it behind.
type deepLinkTarget struct {
	link       deepLink
	generation uint64
}

// followLinkTarget goes to what a link names, once the repository's branches
// and remotes are read. It selects and reads; it never checks out or fetches.
func (a *app) followLinkTarget() {
	target := a.linkTarget
	if target == nil || a.state != stateReady || a.repositoryDetailsLoading {
		return
	}
	a.linkTarget = nil
	if target.generation != a.generation || a.session == nil {
		return
	}
	link := target.link
	switch {
	case link.branch != "":
		a.onLinkPage(sectionGraph, func() { a.showLinkedBranch(link) })
	case link.commit != "":
		a.onLinkPage(sectionHistory, func() { a.showLinkedCommit(link.commit) })
	case link.pr > 0:
		a.onLinkPage(sectionPullRequests, func() { a.showLinkedRequest(link) })
	case link.issue > 0:
		if !a.sectionVisible(sectionIssues) {
			a.notify("warning", "The Issues page is not shown for this repository", "")
			return
		}
		a.showLinkedIssue(link)
	}
}

// onLinkPage runs show on a page of the sidebar. A link does not change which
// pages the user hid, so it asks to bring a hidden one back.
func (a *app) onLinkPage(section int, show func()) {
	if a.sectionVisible(section) {
		show()
		return
	}
	a.notifyToast(appToast{kind: "info", title: "The link leads to a page that is hidden", action: "Show the page", onAction: func() {
		a.setSectionVisible(section, true)
		a.saveSettings()
		show()
	}})
}

// showLinkedBranch narrows the Graph to the branch as the link's remote has it,
// or to the local one.
func (a *app) showLinkedBranch(link deepLink) {
	want, _ := remoteIdentity(link.repo)
	for _, remote := range a.snapshot.Remotes {
		same, _ := anyRemoteMatches(want, append([]string{a.remoteWebAddress(remote)}, remote.URLs...))
		if same && slices.ContainsFunc(remote.Branches, func(b repository.RemoteBranch) bool { return b.Name == link.branch }) {
			a.openBranchInGraph("refs/remotes/" + remote.Name + "/" + link.branch)
			return
		}
	}
	if slices.ContainsFunc(a.snapshot.Branches, func(b repository.Branch) bool { return !b.DetachedHead && b.Name == link.branch }) {
		a.openBranchInGraph(link.branch)
		return
	}
	a.notify("warning", "This branch is not here yet", trf("Fetch %s, then open the link again.", link.branch))
}

func (a *app) showLinkedCommit(hash string) {
	// The list finds a loaded commit by its whole hash; any other is searched for.
	for _, commit := range a.snapshot.Commits {
		if strings.HasPrefix(commit.Hash, hash) {
			hash = commit.Hash
			break
		}
	}
	a.showCommitInHistory(hash)
}

// otherProject reports whether address is a project of the link's server that
// is not the link's. The page of a fork lists the requests of the project it was
// made from, where the same number is another request.
func (l deepLink) otherProject(address string) bool {
	want, wanted := remoteIdentity(l.repo)
	have, ok := remoteIdentity(address)
	if !ok || !wanted || want.host != have.host {
		return false // Not to be told from an address of another kind.
	}
	same, _ := want.matches(have)
	return !same
}

func (a *app) refuseOtherProject(project string) {
	a.notify("warning", "The link is for another repository",
		trf("This clone shows the pull requests and issues of %s. Open the link in the browser instead.", project))
}

func (a *app) showLinkedRequest(link deepLink) {
	runner, ok := a.session.(forgeCommandSession)
	if !ok {
		a.notify("error", "The pull request of the link could not be read", tr("This repository session cannot access hosting requests."))
		return
	}
	a.setWorkspaceTab(sectionPullRequests)
	if a.hostingNotApplied() {
		return // The page says what to set up.
	}
	a.applyHostingHints(a.session)
	generation := a.generation
	parent := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, hostingReadLimit)
		defer cancel()
		item, err := forge.ReadRequest(ctx, runner, link.pr)
		a.update(func() {
			if generation != a.generation {
				return
			}
			project := forge.RequestProjectURL(item.URL)
			switch {
			case err != nil:
				a.notify("error", "The pull request of the link could not be read", safeError(forge.Explain(err)))
			case item.Provider != forge.Bitbucket && link.otherProject(project):
				a.refuseOtherProject(project)
			case a.workspaceTab == sectionPullRequests:
				// Else the user went on to something else meanwhile.
				a.showRequest(item)
			}
		})
	}()
}

func (a *app) showLinkedIssue(link deepLink) {
	list := strings.TrimRight(a.hostIssuesURL(), "/")
	if project := strings.TrimSuffix(strings.TrimSuffix(list, "/issues"), "/-"); link.otherProject(project) {
		a.refuseOtherProject(project)
		return
	}
	a.setWorkspaceTab(sectionIssues)
	if list == "" || a.hostingNotApplied() {
		return // The page says what is missing.
	}
	a.openIssueHere(link.issue, list+"/"+strconv.Itoa(link.issue))
}
