package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// failingIssueSession is a repository whose server cannot be asked.
type failingIssueSession struct {
	fakeSession
	toolErr, runErr error
	tool            string
}

func (s *failingIssueSession) PullRequestTool(context.Context) (string, error) {
	return s.tool, s.toolErr
}

func (s *failingIssueSession) RunHostingCommand(context.Context, string, []string) (string, error) {
	return "", s.runErr
}

func openFailingIssues(t *testing.T, session *failingIssueSession) *harness {
	t.Helper()
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	snapshot := repository.Snapshot{Branch: "main", Remotes: []repository.Remote{{Name: "origin", URLs: []string{"git@git.example.test:octo/project.git"}}}}
	session.fakeSession = fakeSession{snapshot: snapshot}
	h.app.snapshot, h.app.session, h.app.state = snapshot, session, stateReady
	h.app.setWorkspaceTab(sectionIssues)
	h.waitFor(t, "the failure", func() bool { return h.app.issues.err != "" })
	h.refresh()
	return h
}

func TestIssuesThatCannotBeReadSayWhyAndCanBeHidden(t *testing.T) {
	for name, test := range map[string]struct {
		session failingIssueSession
		want    string
	}{
		"unknown server": {failingIssueSession{toolErr: errors.New("pull request actions support GitHub (gh), GitLab (glab), Bitbucket, Gitea and Gerrit repositories; configure one of those remotes")}, "Connect host"},
		"no such host":   {failingIssueSession{tool: "glab", runErr: errors.New("Get \"https://git.example.test/api/v4\": dial tcp: lookup git.example.test: no such host")}, "The server did not answer."},
		"gh offline":     {failingIssueSession{tool: "gh", runErr: errors.New("error connecting to git.example.test\ncheck your internet connection")}, "The server did not answer."},
		"no access":      {failingIssueSession{tool: "gh", runErr: errors.New("Not Found (HTTP 404)")}, "Not Found (HTTP 404)"},
		"no tracker":     {failingIssueSession{tool: "gerrit"}, "No issue tracker here"},
	} {
		t.Run(name, func(t *testing.T) {
			h := openFailingIssues(t, &test.session)
			issueShot(t, h, "issues-"+strings.ReplaceAll(name, " ", "-"))
			if !strings.Contains(strings.Join(h.texts(), "\n"), test.want) {
				t.Errorf("the page lacks %q: %q", test.want, h.texts())
			}
			if err := h.tester.Click("Hide Issues"); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			if h.app.sectionVisible(sectionIssues) || h.app.workspaceTab == sectionIssues {
				t.Fatal("Issues is still shown")
			}
			if !slices.Contains(h.app.settings.VisibleSections, "issues") {
				t.Error("Issues was hidden from the other repositories too")
			}
			if saved := loadAppSettings(h.app.pathUserData); len(saved.HiddenIssuePages) != 1 {
				t.Errorf("saved %v", saved.HiddenIssuePages)
			}
		})
	}
}

func TestHiddenIssuesComeBack(t *testing.T) {
	h := openFailingIssues(t, &failingIssueSession{tool: "gh", runErr: errors.New("Not Found (HTTP 404)")})
	hide := func() appToast {
		h.app.pendingToasts = nil
		h.app.hideIssuesHere()
		if h.app.sectionVisible(sectionIssues) || len(h.app.pendingToasts) != 1 {
			t.Fatalf("not hidden, or no notice: %v", h.app.pendingToasts)
		}
		return h.app.pendingToasts[0]
	}
	hide().onAction()
	if !h.app.sectionVisible(sectionIssues) {
		t.Error("Undo did not bring Issues back")
	}
	hide().moreActions[0].onAction()
	if slices.Contains(h.app.settings.VisibleSections, "issues") || len(h.app.settings.HiddenIssuePages) != 0 {
		t.Error("Issues is not hidden everywhere")
	}
	h.app.setSectionVisible(sectionIssues, true)
	hide()
	h.app.hideIssuesOf(hostingBindingKey(h.app.remoteWebRepositoryKey()), false)
	if !h.app.sectionVisible(sectionIssues) {
		t.Error("Settings did not bring Issues back")
	}
}
