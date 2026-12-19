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

func TestJJRequestsAreHiddenAndOfferPublishedSourcesOnly(t *testing.T) {
	a := jjReviewFixture(t).app
	if a.sectionVisible(sectionPullRequests) {
		t.Fatal("the Pull Request page is shown in a jj repository")
	}
	if specs := changeRequestPaletteSpecs(a, "x"); len(specs) != 0 {
		t.Fatalf("palette offers requests: %+v", specs)
	}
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
