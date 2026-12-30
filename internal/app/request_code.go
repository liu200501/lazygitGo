package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// The way from a pull or merge request to its code: its commits, its branch and
// its files on the pages of this repository. What is not here yet is fetched
// first, from wherever the server still has it.

// requestCode is where a request's code can be had.
type requestCode struct {
	// sha is the commit wanted, "" for the last one of the request.
	sha string
	// remote is that of the request's project. own is the source branch where
	// that project has it.
	remote, own string
	// ref is what the server keeps for the request.
	ref string
	// fork is the remote or the address of another project that has the source
	// branch, and forkBranch its name there.
	fork, forkBranch string
	// forkRemote says that fork is a remote.
	forkRemote bool
	// branch is the local branch the code is checked out as.
	branch string
}

func (a *app) requestCode(item forge.ChangeRequest, sha string) requestCode {
	code := requestCode{sha: sha, remote: a.requestRemote(item), own: requestOwnBranch(item)}
	code.ref, code.branch = requestHeadRef(item)
	if item.CrossRepo && item.SourceBranch != "" && item.SourceRepoURL != "" {
		code.forkBranch = item.SourceBranch
		if name := a.projectRemote(item.SourceRepoURL); name != "" {
			code.fork, code.forkRemote = name, true
		} else {
			code.fork = a.requestForkAddress(item, code.remote)
		}
	}
	if code.own != "" {
		code.branch = code.own
	} else if code.branch == "" {
		code.branch = "pr-" + strings.TrimPrefix(requestNumberText(item), "#")
	}
	return code
}

// requestForkAddress is where Git finds the project of the source branch: the
// server is reached the same way as the request's own project.
func (a *app) requestForkAddress(item forge.ChangeRequest, remote string) string {
	at, ok := a.remoteNamed(remote)
	project := hostingProjectOf(item.SourceRepoURL)
	if !ok || len(at.URLs) == 0 || project == "" {
		return ""
	}
	web := strings.TrimSuffix(item.SourceRepoURL, "/")
	if parsed, err := url.Parse(web); err == nil && bitbucketServerWebBase(web) {
		// Data Center serves Git beside its pages, not at them.
		if before, _, ok := strings.Cut(parsed.Path, "/projects/"); ok {
			parsed.Path = before
		} else if before, _, ok := strings.Cut(parsed.Path, "/users/"); ok {
			parsed.Path = before
		}
		web = strings.TrimSuffix(parsed.String(), "/") + "/scm/" + project
	}
	address, err := forge.ForkAddress(at.URLs[0], forge.Fork{HTTP: web + ".git", SSH: "git@server:" + project + ".git"})
	if err != nil {
		return ""
	}
	return address
}

// bring makes sure that the commit is here, and answers how to name it: its
// hash, or the last commit's where none was asked for.
func (c requestCode) bring(ctx context.Context, session repository.RequestCheckoutSession) (string, error) {
	if c.sha != "" && session.HasCommit(ctx, c.sha) {
		return c.sha, nil
	}
	type source struct {
		from, branch, ref string
		tracked           bool
	}
	var sources []source
	if c.own != "" {
		sources = append(sources, source{c.remote, c.own, "refs/heads/" + c.own, true})
	}
	if c.ref != "" {
		sources = append(sources, source{from: c.remote, ref: c.ref})
	}
	if c.sha != "" {
		// The request may have been pushed anew since: some servers still give
		// a commit by its hash.
		sources = append(sources, source{from: c.remote, ref: c.sha})
	}
	if c.fork != "" {
		sources = append(sources, source{c.fork, c.forkBranch, "refs/heads/" + c.forkBranch, c.forkRemote})
	}
	err := errors.New("nothing says where the code is")
	for _, at := range sources {
		if at.from == "" {
			continue
		}
		head, failed := session.FetchCommit(ctx, at.from, at.ref)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if failed != nil {
			err = failed
			continue
		}
		if at.tracked {
			// The branch lists show it from now on; without that it is here too.
			_ = session.FetchRemoteTracking(ctx, at.from, at.branch)
		}
		if c.sha == "" {
			return head, nil
		}
		if session.HasCommit(ctx, c.sha) {
			return c.sha, nil
		}
		err = errors.New("the commit is not part of the request any more")
	}
	return "", err
}

// fetchBranch brings the code into a local branch, and answers its name.
func (c requestCode) fetchBranch(ctx context.Context, session repository.RequestCheckoutSession) (string, error) {
	err := errors.New("nothing says where the code is")
	if c.ref != "" {
		var branch string
		if branch, err = session.FetchRequestHead(ctx, c.remote, c.ref, c.branch); err == nil {
			return branch, nil
		}
	}
	if c.fork != "" && ctx.Err() == nil {
		if branch, failed := session.FetchRequestHead(ctx, c.fork, "refs/heads/"+c.forkBranch, c.branch); failed == nil {
			return branch, nil
		} else if c.ref == "" {
			err = failed
		}
	}
	return "", err
}

// requestCodeFailure tells why a request's code could not be had, in the place
// of what Git said, which stays in the log. It answers the error the action
// ends with. It may be called off the UI thread.
func (a *app) requestCodeFailure(ctx context.Context, item forge.ChangeRequest, err error) error {
	if err == nil || ctx.Err() != nil {
		return err
	}
	a.update(func() {
		// Another repository ends the work, and the context with it.
		if ctx.Err() == nil {
			a.notifyRequestCodeMissing(item)
		}
	})
	// It was told already.
	return errFetchCancelled
}

func (a *app) notifyRequestCodeMissing(item forge.ChangeRequest) {
	var why string
	switch remote := a.requestRemote(item); {
	case item.CrossRepo && item.SourceRepoURL != "":
		why = trf("It is on the branch %s of the fork %s. The branch or the fork may have been deleted, or your account may not read it.",
			item.SourceBranch, hostingProjectOf(item.SourceRepoURL))
	case item.CrossRepo:
		why = trf("It is on the branch %s of a fork that was deleted or that your account may not read.", item.SourceBranch)
	case remote == "":
		why = tr("No remote of this repository leads to the project of the request.")
	case item.SourceBranch == "":
		why = trf("%s did not give it. The server may be out of reach, or your account may not read the project.", remote)
	default:
		why = trf("%s has no branch %s any more, or it cannot be reached. A branch is often deleted once its request is merged.", remote, item.SourceBranch)
	}
	toast := appToast{
		kind: "warning", title: trf("The code of %s could not be fetched", requestNumberText(item)), description: why,
		action: "View log", onAction: a.openGitCommandLog, timeout: 12 * time.Second,
	}
	if item.URL != "" && ui.SafeToOpen(item.URL) && a.openExternalURL != nil {
		toast.moreActions = []appToastAction{{label: "Open in browser", onAction: func() { a.openExternalURL(item.URL) }}}
	}
	a.notifyToast(toast)
}

// canReachRequestCode says the request's code can be shown on the pages here.
func (a *app) canReachRequestCode(item forge.ChangeRequest) bool {
	_, ok := a.session.(repository.RequestCheckoutSession)
	return ok && !a.jjMode() && a.state == stateReady && a.requestRemote(item) != ""
}

// withRequestCode runs then on the UI thread once a commit of the request is
// here, "" for its last one, with its hash. prepare, when set, runs before that
// off the UI thread, and may fetch as well.
func (a *app) withRequestCode(item forge.ChangeRequest, sha string, prepare func(context.Context, repository.Session, string), then func(string)) {
	session, ok := a.session.(repository.RequestCheckoutSession)
	if !ok || !a.canReachRequestCode(item) {
		return
	}
	code, generation := a.requestCode(item, sha), a.generation
	fetch := func() {
		if a.actionBusy {
			a.notifyTranslated("", "Wait for the current repository action to finish", "")
			return
		}
		head := ""
		a.beginRepositoryActionMessage(trf("Fetched %s", requestNumberText(item)), "", func(ctx context.Context, session repository.Session) error {
			fetcher, ok := session.(repository.RequestCheckoutSession)
			if !ok {
				return errors.New("this repository cannot fetch requests")
			}
			var err error
			if head, err = code.bring(ctx, fetcher); err == nil && prepare != nil {
				prepare(ctx, session, head)
			}
			return a.requestCodeFailure(ctx, item, err)
		}, func() { then(head) })
	}
	if sha == "" {
		fetch()
		return
	}
	ctx, opened := a.repositoryWork.Context(), a.session
	go func() {
		defer a.recoverBackground()
		here := session.HasCommit(ctx, sha)
		if here && prepare != nil {
			prepare(ctx, opened, sha)
		}
		a.update(func() {
			switch {
			case generation != a.generation:
			case here:
				then(sha)
			default:
				fetch()
			}
		})
	}()
}

// requestHeadOf is the last commit of a request, as far as the page has read it.
func (a *app) requestHeadOf(item forge.ChangeRequest) string {
	if shown, ok := a.selectedChangeRequest(); ok && a.changeRequests.detail != nil && changeRequestKey(shown) == changeRequestKey(item) {
		return a.changeRequests.detail.HeadSHA
	}
	return ""
}

// --- comparing ---

// compareRequest shows on the Compare page what the request changes.
func (a *app) compareRequest(item forge.ChangeRequest, mode compareMode) {
	remote, target := a.requestRemote(item), item.TargetBranch
	base, ends := "", []string(nil)
	if item.State == forge.StateOpen && item.Provider != forge.Gerrit {
		base = "refs/remotes/" + remote + "/" + target
	}
	if shown, ok := a.selectedChangeRequest(); ok && a.changeRequests.detail != nil && changeRequestKey(shown) == changeRequestKey(item) {
		detail := a.changeRequests.detail
		if n := len(detail.Commits); n > 0 {
			ends = []string{detail.Commits[0].SHA, detail.Commits[n-1].SHA}
		}
		if base == "" {
			base = detail.BaseSHA
		}
	}
	if base == "" {
		base = "refs/remotes/" + remote + "/" + target
	}
	a.withRequestCode(item, a.requestHeadOf(item), func(ctx context.Context, session repository.Session, head string) {
		base = requestBase(ctx, session, remote, target, base, head, ends)
	}, func(head string) { a.showComparison(base, head, mode) })
}

// requestBase is what a request is compared with: base where that is here or can
// be had. One that has the request's commits already, as the target has once it
// was merged, would show nothing: it is then what came before the first of
// them, ends being the first and the last in either order.
func requestBase(ctx context.Context, session repository.Session, remote, target, base, head string, ends []string) string {
	fetcher, ok := session.(repository.RequestCheckoutSession)
	if !ok {
		return base
	}
	if !fetcher.HasCommit(ctx, base) {
		if strings.HasPrefix(base, "refs/") {
			_ = fetcher.FetchRemoteTracking(ctx, remote, target)
		} else {
			_, _ = fetcher.FetchCommit(ctx, remote, base)
		}
	}
	lister, ok := session.(commitComparisonSession)
	if !ok {
		return base
	}
	most := 0
	if found, err := lister.CompareCommits(ctx, base, head, 1); err == nil && len(found.Ahead) > 0 {
		return base
	}
	for _, sha := range ends {
		before := sha + "~1"
		if found, err := lister.CompareCommits(ctx, before, head, repository.CompareCommitsLimit); err == nil && len(found.Ahead) > most {
			base, most = before, len(found.Ahead)
		}
	}
	return base
}

// compareRequestCommit shows what one commit of a request changes.
func (a *app) compareRequestCommit(item forge.ChangeRequest, sha string) {
	a.withRequestCode(item, sha, nil, func(sha string) { a.showComparison(sha+"~1", sha, compareModeExact) })
}

// --- commits and branches ---

// showRequestCommit opens a commit of a request on one of the pages that list
// commits. One that no branch here leads to is on none of them, so what it
// changes is shown instead.
func (a *app) showRequestCommit(item forge.ChangeRequest, sha string, section int) {
	shown := false
	a.withRequestCode(item, sha, func(ctx context.Context, session repository.Session, sha string) {
		if fetcher, ok := session.(repository.RequestCheckoutSession); ok {
			shown = fetcher.CommitShown(ctx, sha)
		}
	}, func(sha string) {
		if shown {
			a.showCommitInSection(section, sha)
			return
		}
		a.showComparison(sha+"~1", sha, compareModeExact)
		a.notifyTranslated("", "No branch here has this commit yet", "Its changes are shown instead. Check the request out to see it in the history.")
	})
}

// onRequestCommit does something to a commit of a request once it is here.
func (a *app) onRequestCommit(item forge.ChangeRequest, commit forge.ReviewCommit, run func(repository.Commit)) {
	a.withRequestCode(item, commit.SHA, nil, func(sha string) {
		run(repository.Commit{Hash: sha, ShortHash: sha[:min(len(sha), 7)], Subject: commit.Title, AuthorName: commit.Author, UnixTimestamp: commit.AuthoredAt.Unix()})
	})
}

// checkoutRequest checks the request's branch out in this folder.
func (a *app) checkoutRequest(item forge.ChangeRequest) {
	if a.actionBusy || !a.canOpenRequestWorktree(item) {
		return
	}
	code := a.requestCode(item, "")
	if worktree, ok := a.branchWorktree(code.branch); ok && !worktree.Missing {
		if worktree.Current {
			a.notify("", "Already checked out here", trf("This folder is on %s, the branch of this request.", code.branch))
			return
		}
		// Git has a branch checked out in one folder only.
		a.notifyToast(appToast{kind: "", title: "Checked out in another worktree", description: trf("%s is checked out in %s.", code.branch, worktree.Path),
			action: "Open worktree", onAction: func() { a.openWorktree(worktree) }, timeout: 10 * time.Second})
		return
	}
	listed := code.own != "" && a.localBranchListed(code.own)
	a.beginRepositoryActionMessage(trf("Checked out %s", requestNumberText(item)), "", func(ctx context.Context, session repository.Session) error {
		fetcher, ok := session.(repository.RequestCheckoutSession)
		if !ok {
			return errors.New("this repository cannot fetch requests")
		}
		if code.own != "" {
			// Fetching by itself first tells a branch that is gone from a
			// checkout that local changes are in the way of.
			switch err := fetcher.FetchRemoteTracking(ctx, code.remote, code.own); {
			case err != nil && listed:
				// It is here all the same, as it was.
				return requireBranchRemoteSession(session).CheckoutBranch(ctx, code.own)
			case err != nil:
				return a.requestCodeFailure(ctx, item, err)
			}
			if remote, ok := session.(remoteBranchCheckoutSession); ok {
				return remote.FetchAndCheckoutRemoteBranch(ctx, code.remote, code.own)
			}
			return requireBranchRemoteSession(session).CheckoutBranch(ctx, code.own)
		}
		branch, err := code.fetchBranch(ctx, fetcher)
		if err != nil {
			return a.requestCodeFailure(ctx, item, err)
		}
		return requireBranchRemoteSession(session).CheckoutBranch(ctx, branch)
	}, nil)
}

type remoteBranchCheckoutSession interface {
	FetchAndCheckoutRemoteBranch(ctx context.Context, remote, branch string) error
}

// requestLocalBranch is the branch here that holds the request, or "".
func (a *app) requestLocalBranch(item forge.ChangeRequest) string {
	code := a.requestCode(item, "")
	for _, name := range []string{code.branch, code.own} {
		// The list of branches is read a little after a checkout.
		if name != "" && (name == a.snapshot.Branch || a.localBranchListed(name)) {
			return name
		}
	}
	return ""
}

// remoteBranchListed says the remote had the branch when it was last fetched.
func (a *app) remoteBranchListed(remote, branch string) bool {
	at, ok := a.remoteNamed(remote)
	return ok && branch != "" && slices.ContainsFunc(at.Branches, func(b repository.RemoteBranch) bool { return b.Name == branch })
}

// requestPlace says where the request's code is, seen from this folder.
func (a *app) requestPlace(item forge.ChangeRequest) string {
	if !a.canReachRequestCode(item) || item.Provider == forge.Gerrit {
		return ""
	}
	code := a.requestCode(item, "")
	if local := a.requestLocalBranch(item); local != "" {
		worktree, out := a.branchWorktree(local)
		switch {
		case local == a.snapshot.Branch:
			return tr("Checked out here")
		case out && !worktree.Missing && !worktree.Current:
			return trf("Checked out in %s", worktree.Path)
		}
		return trf("In your branch %s", local)
	}
	switch {
	case code.own != "" && a.remoteBranchListed(code.remote, code.own):
		return trf("Only on %s", code.remote)
	case code.forkRemote:
		return trf("In the fork at %s", code.fork)
	case item.CrossRepo && item.SourceRepoURL != "":
		return trf("In the fork %s", hostingProjectOf(item.SourceRepoURL))
	case item.CrossRepo:
		return tr("In a fork that is gone or hidden")
	case code.own != "":
		return tr("Not fetched yet")
	}
	return ""
}

// showRequestBranch goes to the request's branch on the Branches page: the one
// here, else the remote's, else its last commit in the Graph.
func (a *app) showRequestBranch(item forge.ChangeRequest) {
	if local := a.requestLocalBranch(item); local != "" {
		a.revealBranch(local)
		return
	}
	a.showRequestCommit(item, a.requestHeadOf(item), sectionGraph)
}

// requestCodeMenu lists what can be done with the request's code here. worktree
// is false beside the button that opens it in one.
func (a *app) requestCodeMenu(m *ui.Menu, item forge.ChangeRequest, services uiServices, worktree bool) {
	if !a.canReachRequestCode(item) {
		return
	}
	busy := a.actionBusy
	if a.canOpenRequestWorktree(item) {
		m.Item(tr("Check out")).Disabled(busy).OnClick(handler(func() { a.checkoutRequest(item) }))
		if worktree {
			m.Item(tr("Open in new worktree")).Disabled(busy).OnClick(handler(func() { a.openRequestWorktree(item) }))
		}
		m.Separator()
	}
	m.Item(trf("Compare with %s", item.TargetBranch)).OnClick(handler(func() { a.compareRequest(item, compareModeBranch) }))
	if item.State == forge.StateOpen && item.Provider != forge.Gerrit {
		m.Item(tr("Check for conflicts here")).OnClick(handler(func() { a.compareRequest(item, compareModeConflicts) }))
	}
	if a.requestLocalBranch(item) != "" {
		m.Item(tr("Show in Branches")).OnClick(handler(func() { a.showRequestBranch(item) }))
	}
	m.Item(tr("Show in Graph")).OnClick(handler(func() { a.showRequestCommit(item, a.requestHeadOf(item), sectionGraph) }))
	if command := a.requestCheckoutLine(item); command != "" {
		m.Separator()
		m.Item(tr("Copy checkout command")).OnClick(handler(func() { a.notifyCopied(services, "checkout command", command) }))
	}
}

// requestCheckoutLine is the command that checks the request out in a terminal.
func (a *app) requestCheckoutLine(item forge.ChangeRequest) string {
	command := requestCheckoutCommand(item)
	remote := a.requestRemote(item)
	if command != "" {
		if remote != "" && remote != "origin" {
			command = strings.Replace(command, "git fetch origin ", "git fetch "+checkoutBranchArgument(remote)+" ", 1)
		}
		return command
	}
	if ref, branch := requestHeadRef(item); ref != "" && remote != "" {
		return "git fetch " + checkoutBranchArgument(remote) + " " + ref + ":" + branch + " && git switch " + branch
	}
	return ""
}

// requestCommitMenu lists what can be done with one commit of a request.
func (a *app) requestCommitMenu(m *ui.Menu, item forge.ChangeRequest, commit forge.ReviewCommit) {
	if commit.SHA == "" || !a.canReachRequestCode(item) {
		return
	}
	disabled := a.actionBusy || !a.canMutateGitWorkspace()
	m.Item(tr("Show in Graph")).OnClick(handler(func() { a.showRequestCommit(item, commit.SHA, sectionGraph) }))
	m.Item(tr("Show in History")).OnClick(handler(func() { a.showRequestCommit(item, commit.SHA, sectionHistory) }))
	m.Submenu(tr("Compare"), func(sub *ui.Menu) {
		sub.Item(tr("With the commit before it")).OnClick(handler(func() { a.compareRequestCommit(item, commit.SHA) }))
		sub.Item(tr("With the checked-out commit")).OnClick(handler(func() {
			a.withRequestCode(item, commit.SHA, nil, func(sha string) { a.showComparison("HEAD", sha, compareModeBranch) })
		}))
	})
	m.Submenu(tr("Create"), func(sub *ui.Menu) {
		sub.Item(tr("Create a branch here")).Disabled(disabled).OnClick(handler(func() { a.onRequestCommit(item, commit, a.openCommitBranchForm) }))
		sub.Item(tr("Create a tag here")).Disabled(disabled).OnClick(handler(func() { a.onRequestCommit(item, commit, a.openCommitTagForm) }))
		sub.Item(tr("Create worktree here")).Disabled(disabled).OnClick(handler(func() { a.onRequestCommit(item, commit, a.beginWorktreeAtCommit) }))
	})
	m.Item(tr("Cherry-pick onto current branch")).Disabled(disabled).OnClick(handler(func() {
		a.onRequestCommit(item, commit, func(commit repository.Commit) { a.confirmCommitActionFor(commit, false) })
	}))
}

// requestBranchMenu lists what can be done with a branch a request names.
func (a *app) requestBranchMenu(m *ui.Menu, item forge.ChangeRequest, name string, source bool, services uiServices) {
	address := requestBranchURL(item, name, source)
	if a.canReachRequestCode(item) {
		if source {
			a.requestCodeMenu(m, item, services, true)
		} else {
			remote := a.requestRemote(item)
			local, listed := a.localBranchListed(name), a.remoteBranchListed(remote, name)
			if local {
				m.Item(tr("Show in Branches")).OnClick(handler(func() { a.revealBranch(name) }))
			}
			m.Item(tr("Compare with current branch")).Disabled(!local && !listed || name == a.snapshot.Branch).OnClick(handler(func() {
				ref := "refs/heads/" + name
				if listed {
					ref = "refs/remotes/" + remote + "/" + name
				}
				a.showComparison(ref, "HEAD", compareModeBranch)
			}))
		}
		m.Separator()
	}
	m.Item(tr("Open in browser")).Disabled(address == "" || !ui.SafeToOpen(address) || a.openExternalURL == nil).OnClick(handler(func() { a.openExternalURL(address) }))
	m.Item(tr("Copy branch name")).OnClick(handler(func() { a.notifyCopied(services, "branch name", name) }))
}

// --- from a branch to its request ---

// newRequestFromCompare opens the form for what the Compare page shows.
func (a *app) newRequestFromCompare() {
	branch := a.comparedRequestBranch()
	if branch == (repository.RequestBranch{}) {
		return
	}
	target := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(a.compare.from), "refs/heads/"), "refs/remotes/")
	if remote := a.newRequestRemote(); remote != "" {
		target = strings.TrimPrefix(target, remote+"/")
		if a.remoteBranchListed(remote, target) && target != branch.Local && target != branch.Branch {
			a.newRequest.target, a.newRequest.targetChosen = target, true
		}
	}
	a.openNewRequestFrom(branch)
}

// comparedRequestBranch is the branch whose changes the Compare page shows.
func (a *app) comparedRequestBranch() repository.RequestBranch {
	to := strings.TrimSpace(a.compare.to)
	if to == "HEAD" {
		return a.currentRequestBranch()
	}
	return a.requestBranchNamed(strings.TrimPrefix(strings.TrimPrefix(to, "refs/heads/"), "refs/remotes/"))
}

// canLookForRequests says a branch's request can be looked for on the server.
func (a *app) canLookForRequests() bool {
	_, ok := a.session.(forgeCommandSession)
	return ok && len(a.snapshot.Remotes) > 0 && !a.hostingNotApplied() && !a.gerritProject()
}

// remoteNameOf is what a local branch is called on the server.
func (a *app) remoteNameOf(name string) string {
	for _, branch := range a.snapshot.Branches {
		if branch.Name == name && branch.UpstreamBranch != "" {
			// One that follows the branch it began from is not that branch.
			if branch.UpstreamBranch == name || branch.UpstreamBranch != a.guessedTarget() {
				return branch.UpstreamBranch
			}
		}
	}
	return name
}

// showBranchRequest looks for the request of a branch, an open one first, and
// goes to it. Where there is none it offers to open one.
func (a *app) showBranchRequest(name string) {
	runner, ok := a.session.(forgeCommandSession)
	if !ok || name == "" || !a.canLookForRequests() || a.lookingForRequest {
		return
	}
	a.applyHostingHints(a.session)
	source := a.remoteNameOf(name)
	// Another fork may have a branch of the same name, such as patch-1.
	projects := map[string]bool{}
	for _, remote := range a.snapshot.Remotes {
		projects[strings.ToLower(hostingProjectOf(a.remoteWebAddress(remote)))] = true
	}
	a.lookingForRequest = true
	generation := a.generation
	client, parent := forge.NewCLIClient(runner), a.changeRequestWorkContext()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, hostingReadLimit)
		defer cancel()
		var found []forge.ChangeRequest
		var err error
		for _, state := range []forge.StateFilter{forge.FilterOpen, forge.FilterAll} {
			if found, err = client.Search(ctx, forge.Query{State: state, SourceBranch: source}, 20); err != nil {
				break
			}
			found = slices.DeleteFunc(found, func(item forge.ChangeRequest) bool {
				return item.SourceBranch != source ||
					item.CrossRepo && item.SourceRepoURL != "" && !projects[strings.ToLower(hostingProjectOf(item.SourceRepoURL))]
			})
			if len(found) > 0 {
				break
			}
		}
		a.update(func() {
			a.lookingForRequest = false
			switch {
			case generation != a.generation:
			case err != nil:
				a.notify("error", "The requests of this branch could not be read", safeError(err))
			case len(found) > 0:
				a.showRequest(found[0])
			default:
				a.notifyToast(appToast{title: "This branch has no pull request yet", description: name,
					action: "New pull request", onAction: func() { a.openNewRequestFrom(repository.RequestBranch{Local: name}) }, timeout: 10 * time.Second})
			}
		})
	}()
}
