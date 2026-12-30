package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

func (a *app) repositoryCapabilities() repository.RepositoryCapabilities {
	if a != nil {
		if session, ok := a.session.(interface {
			Capabilities() repository.RepositoryCapabilities
		}); ok {
			return session.Capabilities()
		}
	}
	if a != nil && a.jjMode() {
		return repository.RepositoryCapabilities{}
	}
	return repository.RepositoryCapabilities{MutateGitWorkspace: true, SyncCurrentBranch: true}
}

func (a *app) canMutateGitWorkspace() bool {
	return a.repositoryCapabilities().MutateGitWorkspace
}

// A failed jj probe permits browsing only. Active jj sessions still support
// native fetch and the explicit tag actions.
func (a *app) canFetchAndTag() bool {
	return a.canMutateGitWorkspace() || a.jjMode()
}

// canWriteToHost allows changes made on the hosting server alone, such as a
// comment or a merge. They touch no local Git state, so jj allows them too.
func (a *app) canWriteToHost() bool {
	return a.canMutateGitWorkspace() || a.jjMode()
}

// canEditRemotes allows adding, changing and removing remotes: jj keeps its
// own record of them, and has commands for each.
func (a *app) canEditRemotes() bool {
	return a.canMutateGitWorkspace() || a.jjMode()
}

func (a *app) canSyncCurrentBranch() bool {
	return a.repositoryCapabilities().SyncCurrentBranch
}

func (a *app) allowsRepositoryShortcut(command keyboardCommand) bool {
	if a.canMutateGitWorkspace() {
		return true
	}
	switch command.group {
	case "Everywhere":
		return a.canSyncCurrentBranch() && (command.keys == "p" || command.keys == "P")
	case "Changes":
		switch command.keys {
		case "f", "b", "e", "y", "Y", "r", "R", "Alt+J", "Alt+K":
			return true
		case "d", "i", "I", "Shift+I":
			return a.jjMode()
		}
		return false
	case "History and graph", "Historical files":
		switch command.keys {
		case "T":
			return a.canFetchAndTag()
		case "y", "h", "H":
			return true
		}
		return false
	case "Tags":
		return a.canFetchAndTag()
	case "Branches":
		return command.keys == "y" || command.keys == "Shift+G"
	case "Remote branches", "Stash", "Submodules":
		return false
	case "Worktrees":
		switch command.keys {
		case "Space", "o", "e", "t", "f":
			return true
		}
		return false
	}
	return true
}
