package app

import (
	"net/url"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type jjReviewTestSession struct{ *changeRequestListSession }

func (*jjReviewTestSession) JJ() bool { return true }

func jjReviewFixture(t *testing.T) *harness {
	t.Helper()
	h := menuTestApp(t)
	a := h.app
	a.session = &jjReviewTestSession{&changeRequestListSession{
		tool: "gh", output: `[{"number":42,"title":"JJ review","state":"OPEN","url":"https://github.com/octo/repo/pull/42","headRefName":"feature/x","baseRefName":"main"}]`,
	}}
	a.state = stateReady
	a.snapshot.Branch = "unrelated-header"
	a.snapshot.HeadHash = "local-only"
	a.snapshot.Branches = []repository.Branch{
		{Name: "local-only", JJBookmark: repository.JJBookmarkState{Target: "local-only"}},
		{Name: "feature/x", JJBookmark: repository.JJBookmarkState{Target: "topic"}},
		{Name: "advanced", JJBookmark: repository.JJBookmarkState{Target: "new"}},
	}
	a.snapshot.Remotes = []repository.Remote{
		{Name: "origin", URLs: []string{"git@github.com:octo/repo.git"}, Branches: []repository.RemoteBranch{
			{Name: "main", JJBookmark: repository.JJBookmarkState{Target: "base"}},
			{Name: "feature/x", JJBookmark: repository.JJBookmarkState{Target: "topic"}},
			{Name: "advanced", JJBookmark: repository.JJBookmarkState{Target: "old"}},
			{Name: "deleted", JJBookmark: repository.JJBookmarkState{Target: "old", PendingDeletion: true}},
			{Name: "conflict", JJBookmark: repository.JJBookmarkState{ConflictTargets: "tip-a, tip-b"}},
		}},
	}
	return h
}

// The page reads the server as in a Git repository, and its button starts jj's
// own form.
func TestJJShowsPullRequests(t *testing.T) {
	h := jjReviewFixture(t)
	a := h.app
	if !a.sectionVisible(sectionPullRequests) {
		t.Fatal("the Pull Request page is hidden in a jj repository")
	}
	a.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the requests", func() bool { return len(a.changeRequests.items) == 1 })
	h.refresh()
	if !h.tester.HasText("JJ review") {
		t.Fatalf("no request row: %q", h.texts())
	}
	if len(changeRequestPaletteSpecs(a, "")) != 1 {
		t.Fatal("the palette does not offer the request")
	}
	a.openExternalURL = func(string) {}
	h.clickButton(t, "New pull request")
	if a.confirm == nil || a.confirm.confirmLabel != "Open in browser" {
		t.Fatalf("no jj request form: %+v", a.confirm)
	}
}

func TestJJRequestsOfferPublishedSourcesOnly(t *testing.T) {
	a := jjReviewFixture(t).app
	project, ok := a.jjRequestProject()
	if !ok || len(project.sources) != 1 || project.sources[0] != "feature/x" || len(project.targets) != 3 {
		t.Fatalf("incorrect published refs: %+v", project)
	}
	for _, invalid := range []string{"local-only", "advanced", "deleted", "conflict", "main"} {
		if project.address(invalid, "main") != "" {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestJJRequestRefusesMovedBookmark(t *testing.T) {
	h := jjReviewFixture(t)
	a := h.app
	a.openExternalURL = func(string) { t.Fatal("opened a stale request form") }
	a.openJJRequestForm()
	if a.confirm == nil {
		t.Fatal("no request form")
	}
	a.snapshot.Remotes[0].Branches[1].JJBookmark.Target = "changed"
	a.acceptConfirm()
}

func TestJJGitLabRequestURL(t *testing.T) {
	h := jjReviewFixture(t)
	a := h.app
	a.snapshot.Remotes[0].URLs = []string{"https://gitlab.com/team/group/project.git"}
	const name = "feature/a+b#2&issue=5"
	a.snapshot.Branches[1].Name = name
	a.snapshot.Remotes[0].Branches[1].Name = name
	p, ok := a.jjRequestProject()
	if !ok {
		t.Fatal("missing GitLab project")
	}
	u, err := url.Parse(p.address(name, "main"))
	if err != nil || u.Host != "gitlab.com" || u.Path != "/team/group/project/-/merge_requests/new" || len(u.Query()) != 2 ||
		u.Query().Get("merge_request[source_branch]") != name || u.Query().Get("merge_request[target_branch]") != "main" || strings.Contains(u.Fragment, "issue") {
		t.Fatalf("bad GitLab URL: %v %v", u, err)
	}
}

type jjIssueSession struct{ *issueSession }

func (jjIssueSession) JJ() bool { return true }

// Issues belong to the server, so a jj repository shows them by the rules of a
// Git one: a host that has them, and a user who did not hide them.
func TestJJShowsIssuesLikeGit(t *testing.T) {
	h, session := openIssuesHarness(t)
	h.app.session = jjIssueSession{session}
	h.app.resetIssues()
	h.app.ensureVisibleSection()
	if h.app.workspaceTab != sectionIssues {
		t.Fatal("the Issues page gave way to another")
	}
	h.app.loadIssues()
	h.waitFor(t, "the first issue", func() bool { return h.app.issues.detail != nil && !h.app.issues.reading })
	h.refresh()
	if !h.tester.HasText("Crash when a repository has no commits yet") {
		t.Errorf("no issue is shown: %q", h.texts())
	}
	h.app.setSectionVisible(sectionIssues, false)
	if h.app.sectionVisible(sectionIssues) {
		t.Error("Issues is shown once hidden")
	}
	h.app.setSectionVisible(sectionIssues, true)
	h.app.snapshot.Remotes = nil
	gitShows := func() bool {
		h.app.session = session
		defer func() { h.app.session = jjIssueSession{session} }()
		return h.app.sectionVisible(sectionIssues)
	}()
	if got := h.app.sectionVisible(sectionIssues); got != gitShows {
		t.Errorf("without a remote jj shows Issues = %v, Git %v", got, gitShows)
	}
}

// What only the server changes works as in a Git repository; what would move a
// local Git branch stays off.
func TestJJWritesToTheServerOnly(t *testing.T) {
	h, session := actionTestApp(t)
	a := h.app
	a.session = &jjReviewTestSession{session}
	a.changeRequests.detail.MergeStatus = "behind"
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"git@github.com:octo/project.git"}}}
	h.refresh()
	for _, label := range []string{"Merge…", "Close request", "Convert to draft"} {
		if !h.tester.HasText(label) {
			t.Errorf("no %q in a jj repository: %q", label, h.texts())
		}
	}
	item, _ := a.selectedChangeRequest()
	blockers, _ := a.mergeBlockers(item)
	if len(blockers) == 0 || h.tester.HasText("Update branch") {
		t.Errorf("a request behind its target has blockers %+v; want one without a button", blockers)
	}
	a.confirmUpdateRequestBranch(item, "origin")
	if a.confirm != nil || a.canMutateGitWorkspace() || a.requestCreateInApp() {
		t.Fatal("jj offers an action on local Git branches")
	}
	if err := h.tester.Click("Close request"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	a.acceptConfirm()
	h.waitFor(t, "the close", func() bool {
		return !a.changeRequests.mutationBusy && session.called("api", "--method", "PATCH", "repos/{owner}/{repo}/pulls/42", "--raw-field", "state=closed")
	})
}

func TestJJCommentsOnIssues(t *testing.T) {
	h, session := openIssuesHarness(t)
	h.app.session = jjIssueSession{session}
	h.refresh()
	h.app.issues.comment = "Seen here too"
	h.app.postIssueComment()
	h.waitFor(t, "the comment", func() bool { return h.app.issues.busy == "" && len(session.written()) == 1 })
	if got := session.written()[0]; !strings.Contains(got, "issues/12/comments") || !strings.Contains(got, "Seen here too") {
		t.Errorf("wrote %q", got)
	}
}
