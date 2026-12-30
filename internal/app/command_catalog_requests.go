package app

import (
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// requestCommandSpecs put the Pull Request and Issues pages' buttons in the
// palette. What changes a request acts on the chosen one, so it needs the page
// that shows which one that is.
func requestCommandSpecs() []commandSpec {
	command := func(id commandID, label, detail string, keywords []string, glyph *ui.SVG, section int, need func(*app) string, run func(*app)) commandSpec {
		return commandSpec{
			ID: id, Label: label, Detail: detail, Keywords: keywords, Group: commandGroupRepository, Glyph: glyph,
			Resolve: func(ctx commandContext) commandState {
				state := repositoryState(ctx)
				if !state.Enabled {
					return state
				}
				if !ctx.App.sectionVisible(section) {
					return commandState{}
				}
				reason := need(ctx.App)
				switch reason {
				case "":
					return state
				case openRequestsFirst:
					state.FixID, state.FixLabel = "workspace/pull-requests", "Open Pull Request"
				case openIssuesFirst:
					state.FixID, state.FixLabel = "workspace/issues", "Open Issues"
				}
				state.Enabled, state.DisabledReason, state.ContextScore = false, reason, 0
				return state
			},
			Run: func(ctx commandContext) { run(ctx.App) },
		}
	}
	words := func(more ...string) []string {
		return append([]string{"pull request", "merge request", "pr", "mr", "github", "gitlab"}, more...)
	}
	// offered needs the server to allow the action on the chosen request.
	offered := func(kind forge.ActionKind) func(*app) string {
		return func(a *app) string {
			if reason := a.needsChosenRequest(); reason != "" {
				return reason
			}
			cr := &a.changeRequests
			offer, ok := a.requestOffer(kind)
			switch {
			case cr.readOnlyReason() != "":
				return cr.readOnlyReason()
			case cr.standing == nil && cr.standingPending:
				return "Wait for the request to load"
			case cr.standing == nil && cr.standingErr != "":
				return cr.standingErr
			case !ok:
				return "This is not available for the chosen request"
			case cr.mutationBusy:
				return "Wait for the current repository action to finish"
			}
			return offer.Blocked
		}
	}
	chosen := func(run func(*app, forge.ChangeRequest)) func(*app) {
		return func(a *app) {
			if item, ok := a.selectedChangeRequest(); ok {
				run(a, item)
			}
		}
	}
	// here needs the request's code to be within reach of this repository.
	here := func(able func(*app, forge.ChangeRequest) bool) func(*app) string {
		return func(a *app) string {
			if reason := a.needsChosenRequest(); reason != "" {
				return reason
			}
			item, _ := a.selectedChangeRequest()
			switch {
			case !able(a, item):
				return "The code of the chosen request cannot be fetched here"
			case a.actionBusy:
				return "Wait for the current repository action to finish"
			}
			return ""
		}
	}
	rerun := func(able func([]forge.Check) bool) func(*app) string {
		return func(a *app) string {
			if reason := a.needsRequestChecks(); reason != "" {
				return reason
			}
			item, _ := a.selectedChangeRequest()
			switch {
			case !a.canRerunChecks(item) || !able(a.changeRequests.detail.Checks):
				return "No check of the chosen request can be re-run"
			case a.changeRequests.rerunBusy:
				return "Wait for the current repository action to finish"
			}
			return ""
		}
	}
	return []commandSpec{
		command("requests/new", "New pull request", "Open a pull or merge request for the current branch",
			words("create", "open", "new"), pullRequestIcon, sectionPullRequests, (*app).newRequestProblem, (*app).openNewRequest),
		command("requests/of-branch", "Show this branch's pull request", "Find the request of the checked-out branch on the server",
			words("current", "branch", "find", "go to"), pullRequestIcon, sectionPullRequests, func(a *app) string {
				switch {
				case a.currentRequestBranch().Local == "":
					return "No branch is checked out"
				case !a.canLookForRequests():
					return "This repository has no server to look for requests on"
				case a.lookingForRequest:
					return "Wait for the current repository action to finish"
				}
				return ""
			}, func(a *app) { a.showBranchRequest(a.currentRequestBranch().Local) }),
		command("requests/push-for-review", "Push for review", "Push the new commits to Gerrit as changes",
			[]string{"gerrit", "review", "push", "change"}, pushIcon, sectionPullRequests, func(a *app) string {
				if !a.canPushForReview() {
					return "Only a Gerrit project takes changes this way"
				}
				return ""
			}, (*app).openReviewPush),
		command("requests/merge", "Merge pull request", "Merge the chosen request, after choosing how",
			words("merge", "squash", "rebase", "land"), mergeIcon, sectionPullRequests, offered(forge.ActionMerge), chosen((*app).confirmMergeRequest)),
		command("requests/auto-merge", "Merge pull request automatically", "Have the server merge the chosen request once its checks pass",
			words("merge", "auto", "automatic", "checks", "queue"), mergeIcon, sectionPullRequests, offered(forge.ActionAutoMerge), chosen((*app).confirmAutoMergeRequest)),
		command("requests/cancel-auto-merge", "Cancel automatic merge", "Keep the server from merging the chosen request by itself",
			words("merge", "auto", "automatic", "stop"), closeIcon, sectionPullRequests, offered(forge.ActionCancelAutoMerge), chosen((*app).cancelAutoMergeRequest)),
		command("requests/approve", "Approve pull request", "Approve the chosen request, after a confirmation",
			words("approve", "review", "accept", "lgtm"), menuCheckIcon, sectionPullRequests, offered(forge.ActionApprove), chosen((*app).confirmApproveRequest)),
		command("requests/review", "Review pull request", "Comment, approve or ask for changes, and send the comments that wait",
			words("review", "comment", "finish"), pullRequestIcon, sectionPullRequests, func(a *app) string {
				if reason := a.needsChosenRequest(); reason != "" {
					return reason
				}
				switch cr := &a.changeRequests; {
				case cr.readOnlyReason() != "":
					return cr.readOnlyReason()
				case cr.standing == nil:
					return "Wait for the request to load"
				case len(a.reviewVerdicts()) == 0:
					return "This is not available for the chosen request"
				case cr.mutationBusy:
					return "Wait for the current repository action to finish"
				}
				return ""
			}, func(a *app) { a.openReview("") }),
		command("requests/request-changes", "Request changes", "Ask the author of the chosen request to change something",
			words("changes", "reject", "review", "needs work"), revertIcon, sectionPullRequests, offered(forge.ActionRequestChanges),
			func(a *app) { a.openReview(forge.VerdictChanges) }),
		command("requests/withdraw", "Take back your review", "Withdraw your approval or your request for changes",
			words("withdraw", "dismiss", "unapprove", "revoke"), revertIcon, sectionPullRequests, func(a *app) string {
				if reason := offered(forge.ActionWithdraw)(a); reason != "" {
					return reason
				}
				if a.ownVerdict() == "" {
					return "You have not approved it or asked for changes"
				}
				return ""
			}, chosen((*app).confirmWithdrawVerdict)),
		command("requests/reviewers", "Choose reviewers", "Ask people to review the chosen request, or take them off",
			words("reviewers", "assign", "ask"), personIcon, sectionPullRequests, offered(forge.ActionReviewers), (*app).chooseReviewers),
		command("requests/edit", "Edit pull request", "Change the title, the description or the target branch",
			words("edit", "title", "description", "target", "base"), editIcon, sectionPullRequests, offered(forge.ActionEdit), (*app).openRequestEditor),
		command("requests/update-branch", "Update branch on the server", "Bring the chosen request's branch up to date with its target",
			words("update", "rebase", "behind", "sync"), updateIcon, sectionPullRequests, offered(forge.ActionUpdateBranch), chosen((*app).confirmUpdateOnServer)),
		command("requests/checkout", "Check out pull request", "Fetch the chosen request's code and check it out in this folder",
			words("checkout", "check out", "branch", "code"), branchIcon, sectionPullRequests, here((*app).canOpenRequestWorktree), chosen((*app).checkoutRequest)),
		command("requests/worktree", "Open pull request in a new worktree", "Fetch the chosen request's code into a folder of its own",
			words("worktree", "folder", "code"), worktreesIcon, sectionPullRequests, here((*app).canOpenRequestWorktree), chosen((*app).openRequestWorktree)),
		command("requests/compare", "Compare pull request with its target", "Show the chosen request's changes on the Compare page",
			words("compare", "diff", "changes"), compareIcon, sectionPullRequests, here((*app).canReachRequestCode),
			chosen(func(a *app, item forge.ChangeRequest) { a.compareRequest(item, compareModeBranch) })),
		command("requests/show-branch", "Show pull request's branch", "Find the chosen request's branch in Branches or in the Graph",
			words("branch", "graph", "locate"), graphIcon, sectionPullRequests, here((*app).canReachRequestCode), chosen((*app).showRequestBranch)),
		command("requests/ready", "Mark pull request as ready", "Take the chosen request out of draft",
			words("ready", "draft", "review"), pullRequestIcon, sectionPullRequests, offered(forge.ActionReady), chosen((*app).confirmReadyRequest)),
		command("requests/draft", "Convert pull request to draft", "Keep the chosen request from being merged for now",
			words("draft", "wip"), requestDraftIcon, sectionPullRequests, offered(forge.ActionDraft), chosen((*app).confirmDraftRequest)),
		command("requests/close", "Close pull request", "Close the chosen request without merging it",
			words("close", "decline", "abandon"), closeIcon, sectionPullRequests, offered(forge.ActionClose), chosen((*app).confirmCloseRequest)),
		command("requests/reopen", "Reopen pull request", "Open the chosen request again",
			words("reopen", "restore"), pullRequestIcon, sectionPullRequests, offered(forge.ActionReopen), chosen((*app).confirmReopenRequest)),
		command("requests/check-log", "View CI log", "Show the log of the chosen request's first failed check, or of its first one",
			words("ci", "check", "log", "pipeline", "actions", "build", "failed"), logIcon, sectionPullRequests, func(a *app) string {
				if reason := a.needsRequestChecks(); reason != "" {
					return reason
				}
				if _, ok := a.worstCheckWithLog(); !ok {
					return "No check of the chosen request has a log to read"
				}
				return ""
			}, func(a *app) {
				if check, ok := a.worstCheckWithLog(); ok {
					a.openCheckLog(check)
				}
			}),
		command("requests/rerun-failed", "Re-run failed checks", "Run only the checks that failed again",
			words("ci", "check", "retry", "pipeline", "actions", "rerun"), refreshIcon, sectionPullRequests, rerun(forge.CanRerunFailed),
			chosen(func(a *app, item forge.ChangeRequest) {
				a.confirmRerun(item, a.changeRequests.detail.Checks, forge.CheckRerunFailed)
			})),
		command("requests/rerun-all", "Re-run all checks", "Run every check again",
			words("ci", "check", "retry", "pipeline", "actions", "rerun"), refreshIcon, sectionPullRequests, rerun(forge.CanRerunAll),
			chosen(func(a *app, item forge.ChangeRequest) {
				a.confirmRerun(item, a.changeRequests.detail.Checks, forge.CheckRerunAll)
			})),
		command("repository/publish", "Create a repository online", "Create it on GitHub, GitLab or Gitea for this one, and push to it",
			[]string{"publish", "create", "new", "repository", "remote", "github", "gitlab", "gitea", "forgejo", "upload"}, pushIcon, sectionBranches, func(a *app) string {
				switch {
				case !a.canPublishRepository():
					return "This repository cannot be changed here"
				case a.actionBusy:
					return "Wait for the current repository action to finish"
				}
				return ""
			}, (*app).openPublishRepository),
		command("issues/new", "New issue", "Open a new issue in this project",
			[]string{"issue", "bug", "ticket", "create", "new", "github", "gitlab"}, issueIcon, sectionIssues, func(a *app) string {
				st := &a.issues
				switch {
				case !st.loaded && !st.loading:
					return openIssuesFirst
				case st.loading:
					return "Wait for the issues to load"
				case st.readOnly != "":
					return st.readOnly
				case st.unsupported || st.err != "" || !a.canWriteIssues():
					return "Issues cannot be written here"
				}
				return ""
			}, func(a *app) {
				a.setWorkspaceTab(sectionIssues)
				a.openNewIssue()
			}),
		command("issues/labels", "Choose issue labels", "Add labels to the chosen issue, or take them off",
			[]string{"issue", "label", "tag", "category", "edit"}, tagsIcon, sectionIssues, (*app).issueFieldProblem,
			func(a *app) { a.chooseIssueField(issueLabels) }),
		command("issues/assignees", "Choose issue assignees", "Say who works on the chosen issue",
			[]string{"issue", "assign", "assignee", "people", "owner"}, personIcon, sectionIssues, (*app).issueFieldProblem,
			func(a *app) { a.chooseIssueField(issueAssignees) }),
		command("issues/milestone", "Choose issue milestone", "Put the chosen issue in a milestone, or take it out",
			[]string{"issue", "milestone", "release", "plan"}, milestoneIcon, sectionIssues, (*app).issueFieldProblem,
			func(a *app) { a.chooseIssueField(issueMilestone) }),
	}
}

const (
	openRequestsFirst = "Open the Pull Request page first"
	openIssuesFirst   = "Open the Issues page first"
)

// needsChosenRequest says why there is no request on screen to act on, or "".
func (a *app) needsChosenRequest() string {
	if a.workspaceTab != sectionPullRequests {
		return openRequestsFirst
	}
	if _, ok := a.selectedChangeRequest(); !ok {
		return "Choose a request first"
	}
	return ""
}

func (a *app) needsRequestChecks() string {
	if reason := a.needsChosenRequest(); reason != "" {
		return reason
	}
	if a.changeRequests.detail == nil {
		return "Wait for the request to load"
	}
	return ""
}

// worstCheckWithLog is the check to read first: a failed one, then a running one.
func (a *app) worstCheckWithLog() (forge.Check, bool) {
	if a.changeRequests.detail == nil {
		return forge.Check{}, false
	}
	checks := slices.DeleteFunc(slices.Clone(a.changeRequests.detail.Checks), func(check forge.Check) bool { return !check.Can(forge.CheckLog) })
	if len(checks) == 0 {
		return forge.Check{}, false
	}
	return slices.MinFunc(checks, func(x, y forge.Check) int { return checkRank(x) - checkRank(y) }), true
}

// newRequestProblem says why no request can be started here, or "".
func (a *app) newRequestProblem() string {
	if a.jjMode() {
		return ""
	}
	switch {
	case a.gerritProject():
		return "Use Push for review in a Gerrit project"
	case !a.canMutateGitWorkspace():
		return "This workspace can only be read"
	}
	return ""
}

// openingCommandSpecs open a repository from anywhere, on the Home tab, whose
// buttons they are: the tab in front keeps its own.
func openingCommandSpecs() []commandSpec {
	onHome := func(run func(*app)) func(commandContext) {
		return func(ctx commandContext) {
			ctx.Shell.request(func() {
				ctx.Shell.showHome()
				if page := ctx.Shell.activeTab(); page.isHome() {
					run(page.app)
				}
			})
		}
	}
	return []commandSpec{
		{ID: "repository/open-folder", Label: "Open folder", Detail: "Choose a repository or folder on this computer",
			Keywords: []string{"open", "folder", "repository", "browse", "directory"}, Group: commandGroupApplication, Glyph: folderIcon,
			Resolve: shellState, Run: onHome((*app).browse)},
		{ID: "repository/clone", Label: "Clone repository", Detail: "From a remote Git URL",
			Keywords: []string{"clone", "download", "url", "github", "gitlab"}, Group: commandGroupApplication, Glyph: downloadIcon,
			Resolve: shellState, Run: onHome((*app).openCloneForm)},
		{ID: "repository/clone-from-account", Label: "Clone from your account", Detail: "Choose one of your GitHub, GitLab or Gitea repositories",
			Keywords: []string{"clone", "github", "gitlab", "gitea", "forgejo", "account", "my repositories", "list"}, Group: commandGroupApplication, Glyph: downloadIcon,
			Resolve: shellState, Run: onHome(func(a *app) {
				a.openCloneForm()
				a.openClonePicker()
			})},
		{ID: "requests/inbox", Label: "Pull request inbox", Detail: "Open requests from all your repositories",
			Keywords: []string{"inbox", "pull request", "merge request", "review", "assigned", "mine", "github", "gitlab", "gitea"}, Group: commandGroupApplication, Glyph: inboxIcon,
			Resolve: shellState, Run: func(ctx commandContext) {
				if ctx.App != nil {
					ctx.App.openRequestInbox()
				}
			}},
		{ID: "repository/open-remote", Label: "Open a repository over SSH or in a container", Detail: "Connect to a remote workspace",
			Keywords: []string{"ssh", "remote", "docker", "podman", "container", "server", "host"}, Group: commandGroupApplication, Glyph: remotesIcon,
			Resolve: shellState, Run: onHome((*app).openRemotePicker)},
	}
}
