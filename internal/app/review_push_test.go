package app

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type reviewPushTestSession struct {
	changeRequestListSession
	pushMu sync.Mutex
	pushed []repository.ReviewPush
}

func (s *reviewPushTestSession) ReviewTarget(context.Context, string) string { return "stable" }

func (s *reviewPushTestSession) ReviewPush(_ context.Context, remote, target string) (repository.ReviewPush, error) {
	r := repository.ReviewPush{Remote: remote, Target: target, Head: "aaaaaaaaaaaa"}
	switch target {
	case "stable":
		r.Total = 2
		r.Commits = []repository.ReviewCommit{
			{Hash: "aaaaaaaaaaaa", Subject: "Second"}, {Hash: "bbbbbbbbbbbb", Subject: "First", ChangeID: true},
		}
	case "main":
	}
	return r, nil
}

func (s *reviewPushTestSession) PushForReview(_ context.Context, r repository.ReviewPush) error {
	s.pushMu.Lock()
	defer s.pushMu.Unlock()
	s.pushed = append(s.pushed, r)
	return nil
}

func reviewPushTestApp(t *testing.T) (*harness, *reviewPushTestSession) {
	t.Helper()
	h := menuTestApp(t)
	snapshot := repository.Snapshot{Branch: "feature", Remotes: []repository.Remote{
		{Name: "origin", URLs: []string{"https://mirror.example.com/tools.git"}, Branches: []repository.RemoteBranch{{Name: "main"}}},
		{Name: "gerrit", URLs: []string{"https://review.example.com/tools"}, Branches: []repository.RemoteBranch{{Name: "HEAD"}, {Name: "stable"}, {Name: "main"}}},
	}}
	session := &reviewPushTestSession{changeRequestListSession: changeRequestListSession{
		fakeSession: fakeSession{snapshot: snapshot}, tool: repository.GerritTool, output: `[]`,
	}}
	h.app.snapshot, h.app.session, h.app.state = snapshot, session, stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the change list", func() bool { return h.app.changeRequests.loaded })
	h.refresh()
	return h, session
}

func TestGerritPushForReviewShowsTheCommitsThenPushesThem(t *testing.T) {
	h, session := reviewPushTestApp(t)
	if h.app.changeRequests.provider != forge.Gerrit || h.tester.HasText("New pull request") {
		t.Fatalf("provider %q, %q", h.app.changeRequests.provider, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("Push for review"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the commits", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.refresh()
	text := h.app.confirm.notice().text()
	if !strings.Contains(text, "aaaaaaaa  Second · no Change-Id") || strings.Contains(text, "First · no") || !h.app.confirm.notice().warn {
		t.Fatalf("notice = %q", text)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "review-push", h.tester)
	}
	if len(session.pushed) != 0 {
		t.Fatal("pushed before it was confirmed")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the push", func() bool {
		session.pushMu.Lock()
		defer session.pushMu.Unlock()
		return len(session.pushed) == 1 && !h.app.actionBusy
	})
	if got := session.pushed[0]; got.Remote != "gerrit" || got.Target != "stable" || got.Head != "aaaaaaaaaaaa" {
		t.Fatalf("pushed %+v", got)
	}
}

func TestGerritPushForReviewReadsAnotherTarget(t *testing.T) {
	h, _ := reviewPushTestApp(t)
	h.app.openReviewPush()
	h.waitFor(t, "the commits", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.refresh()
	if err := h.tester.Click("Target branch"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("main"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.waitFor(t, "the other target", func() bool {
		return h.app.confirm != nil && strings.Contains(h.app.confirm.notice().text(), "nothing to review")
	})
	if !h.app.confirm.disabled {
		t.Fatal("an empty push can be confirmed")
	}
}

func TestBitbucketNewRequestPage(t *testing.T) {
	for project, want := range map[string]string{
		"https://bitbucket.org/team/repo":                       "https://bitbucket.org/team/repo/pull-requests/new",
		"https://git.example.com/projects/KEY/repos/repo":       "https://git.example.com/projects/KEY/repos/repo/pull-requests?create",
		"https://git.example.com/scm/key/repo":                  "https://git.example.com/projects/key/repos/repo/pull-requests?create",
		"https://git.example.com/key/repo":                      "https://git.example.com/projects/key/repos/repo/pull-requests?create",
		"https://git.example.com/bitbucket/scm/~ann/repo":       "https://git.example.com/bitbucket/users/ann/repos/repo/pull-requests?create",
		"https://git.example.com/bitbucket/users/ann/repos/one": "https://git.example.com/bitbucket/users/ann/repos/one/pull-requests?create",
		"https://git.example.com/repo":                          "",
		"":                                                      "",
	} {
		if got := bitbucketNewRequestURL(project); got != want {
			t.Errorf("%s: %q, want %q", project, got, want)
		}
	}
	listed := []forge.ChangeRequest{{Provider: forge.Bitbucket, URL: "https://bitbucket.org/team/repo/pull-requests/7"}}
	if got := newChangeRequestURL(listed); got != "https://bitbucket.org/team/repo/pull-requests/new" {
		t.Errorf("from a listed request: %q", got)
	}
	if got := defaultNewChangeRequestURL(hostingProviderBitbucket, "https://bitbucket.org/team/repo"); got != "https://bitbucket.org/team/repo/pull-requests/new" {
		t.Errorf("from the remote: %q", got)
	}
}
