package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangeRequestCountBadgeExplainsPaging(t *testing.T) {
	if tooltip := changeRequestCountTooltip(50, true); !strings.Contains(tooltip, "50") || !strings.Contains(tooltip, "Scroll down to load more") {
		t.Fatalf("paged count tooltip = %q", tooltip)
	}
}

func TestPullRequestCountIsNotShownInWorkspaceSidebar(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.items = make([]forge.ChangeRequest, 50)
	if got := a.sectionCount(sectionPullRequests); got != 0 {
		t.Fatalf("Pull Request sidebar count = %d, want none", got)
	}
}

type changeRequestListSession struct {
	fakeSession
	tool   string
	output string
	err    error
	mu     sync.Mutex // the list, the counts and the detail are read at once
	calls  [][]string
}

func (s *changeRequestListSession) recorded() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]string(nil), s.calls...)
}

func TestPullRequestCommentMutationClearsDraftAndRefreshesDetail(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output:      `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request detail", func() bool { return h.app.changeRequests.detail != nil })

	h.app.changeRequests.commentDraft = "hello review"
	h.app.beginChangeRequestMutation(forge.Mutation{Kind: forge.MutationComment, Body: h.app.changeRequests.commentDraft})
	h.waitFor(t, "the comment mutation", func() bool {
		return !h.app.changeRequests.mutationBusy && h.app.changeRequests.commentDraft == ""
	})

	wantEndpoint := "repos/{owner}/{repo}/issues/42/comments"
	found := false
	for _, args := range session.recorded() {
		if len(args) == 6 && args[0] == "api" && args[1] == "--method" && args[2] == "POST" && args[3] == wantEndpoint && args[5] == "body=hello review" {
			found = true
		}
	}
	if !found {
		t.Fatalf("comment command missing from calls %q", session.recorded())
	}
}

func TestParseReviewPatchTracksOldAndNewCoordinates(t *testing.T) {
	lines := parseReviewPatch("@@ -10,3 +20,4 @@ heading\n context\n-old\n+new\n+more\n tail\n")
	if len(lines) != 6 {
		t.Fatalf("lines = %#v", lines)
	}
	wants := [][2]int{{0, 0}, {10, 20}, {11, 0}, {0, 21}, {0, 22}, {12, 23}}
	for i, want := range wants {
		if lines[i].oldLine != want[0] || lines[i].newLine != want[1] {
			t.Errorf("line %d coordinates = %d/%d, want %d/%d", i, lines[i].oldLine, lines[i].newLine, want[0], want[1])
		}
	}
}

func (s *changeRequestListSession) PullRequestTool(context.Context) (string, error) {
	return s.tool, nil
}

func (s *changeRequestListSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	s.mu.Lock()
	s.calls = append(s.calls, append([]string(nil), args...))
	s.mu.Unlock()
	if s.tool == "gh" && len(args) > 1 && args[0] == "api" {
		if args[1] == "repos/{owner}/{repo}/pulls/42" {
			return `{"body":"Details","mergeable_state":"clean"}`, nil
		}
		return `[]`, nil
	}
	return s.output, s.err
}

func TestPullRequestsSectionLoadsGitHubAndPublishesSelection(t *testing.T) {
	h := menuTestApp(t)
	session := &changeRequestListSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Branch: "feature"}},
		tool:        "gh",
		output:      `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","author":{"login":"octo"},"headRefName":"feature","baseRefName":"main"}]`,
	}
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the pull request list", func() bool { return h.app.changeRequests.loaded })
	h.waitFor(t, "the pull request detail", func() bool { return h.app.changeRequests.detail != nil })

	if h.app.changeRequests.err != "" || len(h.app.changeRequests.items) != 1 {
		t.Fatalf("change requests = %#v, error %q", h.app.changeRequests.items, h.app.changeRequests.err)
	}
	if h.app.changeRequests.selected != 0 || h.app.changeRequests.items[0].Number != 42 {
		t.Fatalf("selection = %d, requests %#v", h.app.changeRequests.selected, h.app.changeRequests.items)
	}
	// Who the user is is asked at the same time, in either order.
	if !slices.ContainsFunc(session.recorded(), func(args []string) bool { return len(args) > 1 && args[0] == "pr" && args[1] == "list" }) {
		t.Fatalf("hosting calls = %q", session.recorded())
	}
	if h.app.changeRequests.detail.Description != "Details" {
		t.Fatalf("detail = %#v", h.app.changeRequests.detail)
	}
}

type pendingHostingListSession struct {
	fakeSession
	lists      atomic.Int32
	started    chan context.Context
	release    chan struct{}
	responding chan struct{}
}

func (s *pendingHostingListSession) RunHostingCommand(ctx context.Context, _ string, args []string) (string, error) {
	if len(args) == 2 && args[0] == "api" && args[1] == "repos/{owner}/{repo}/pulls/2" {
		return `{"body":"New review"}`, nil
	}
	if len(args) < 2 || args[0] != "pr" || args[1] != "list" {
		return `[]`, nil
	}
	if s.lists.Add(1) == 1 {
		s.started <- ctx
		// A transport can finish with a response even after cancellation.
		<-s.release
		close(s.responding)
		return `[{"number":1,"title":"Old project","state":"OPEN","url":"https://github.com/octo/old/pull/1"}]`, nil
	}
	return `[{"number":2,"title":"New project","state":"OPEN","url":"https://github.com/octo/new/pull/2"}]`, nil
}

type bitbucketReviewSession struct {
	fakeSession
	tool      string
	responses map[string]string
}

func (s *bitbucketReviewSession) PullRequestTool(context.Context) (string, error) {
	return s.tool, nil
}

func (s *bitbucketReviewSession) RunHostingCommand(_ context.Context, tool string, args []string) (string, error) {
	if tool != s.tool || len(args) != 2 || args[0] != "api" {
		return "", fmt.Errorf("unexpected hosting command %s %q", tool, args)
	}
	endpoint, _, _ := strings.Cut(args[1], "?")
	if response, ok := s.responses[endpoint]; ok {
		return response, nil
	}
	return "", fmt.Errorf("no fixture for %s", endpoint)
}

func assertBitbucketReviewRenders(t *testing.T, tool string, responses map[string]string) {
	t.Helper()
	h := menuTestApp(t)
	h.app.session = &bitbucketReviewSession{tool: tool, responses: responses}
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the Bitbucket review", func() bool {
		return h.app.changeRequests.detail != nil || h.app.changeRequests.err != "" || h.app.changeRequests.detailErr != ""
	})
	if h.app.changeRequests.detail == nil {
		t.Fatalf("Bitbucket review failed: list %q, detail %q", h.app.changeRequests.err, h.app.changeRequests.detailErr)
	}
	assertText := func(labels ...string) {
		t.Helper()
		h.refresh()
		for _, label := range labels {
			if !h.reads(label) {
				t.Errorf("Pull Request missing %q in %q", label, h.texts())
			}
		}
	}
	assertText("Update the project", "Review description", "Review comment", "reviewer")
	h.app.changeRequests.tab = 1
	assertText("Update review file")
	h.app.changeRequests.tab = 2
	assertText("Changed files", "review.txt")
	if h.app.changeRequests.diffState == nil || h.app.changeRequests.diffErr != "" {
		t.Fatalf("diff viewer did not load the Bitbucket patch: %q", h.app.changeRequests.diffErr)
	}
	h.app.changeRequests.tab = 3
	assertText("Project build", "Tests failed")
}
