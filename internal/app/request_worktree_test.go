package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// requestFetchSession records what a request's worktree fetches.
type requestFetchSession struct {
	*changeRequestListSession
	calls *callRecorder
	err   error
}

func (s requestFetchSession) FetchRemoteTracking(_ context.Context, remote, branch string) error {
	s.calls.record("tracking:" + remote + "/" + branch)
	return s.err
}

func (s requestFetchSession) FetchRequestHead(_ context.Context, remote, ref, branch string) (string, error) {
	s.calls.record("head:" + remote + " " + ref + " " + branch)
	return branch, s.err
}

func (s requestFetchSession) FetchCommit(_ context.Context, from, ref string) (string, error) {
	s.calls.record("commit:" + from + " " + ref)
	return "abc", s.err
}

func (s requestFetchSession) HasCommit(context.Context, string) bool   { return false }
func (s requestFetchSession) CommitShown(context.Context, string) bool { return false }

func (s requestFetchSession) CreateWorktree(_ context.Context, options repository.WorktreeCreateOptions) error {
	s.calls.record("worktree:" + options.Base + ">" + options.Branch)
	return nil
}

func TestRequestOpensInAWorktree(t *testing.T) {
	own := forge.ChangeRequest{Provider: forge.GitHub, Number: 42, State: forge.StateOpen, SourceBranch: "fix", URL: "https://github.com/octo/project/pull/42"}
	fork := own
	fork.CrossRepo = true
	merged := own
	merged.State = forge.StateMerged
	gitlab := forge.ChangeRequest{Provider: forge.GitLab, Number: 5, State: forge.StateOpen, SourceBranch: "fix", CrossRepo: true, URL: "https://gitlab.com/a/b/-/merge_requests/5"}
	for _, test := range []struct {
		name, call, base, branch string
		item                     forge.ChangeRequest
	}{
		{"same repository", "tracking:origin/fix", "origin/fix", "fix", own},
		{"fork", "head:origin refs/pull/42/head pr-42", "pr-42", "", fork},
		{"merged", "head:origin refs/pull/42/head pr-42", "pr-42", "", merged},
		{"merge request", "head:origin refs/merge-requests/5/head mr-5", "mr-5", "", gitlab},
	} {
		t.Run(test.name, func(t *testing.T) {
			h, base := actionTestApp(t)
			calls := &callRecorder{}
			h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"https://github.com/octo/project.git"}}}
			h.app.session = requestFetchSession{base, calls, nil}
			h.app.openRequestWorktree(test.item)
			want := []string{test.call, "worktree:" + test.base + ">" + test.branch}
			h.waitFor(t, "the worktree", func() bool { return len(calls.all()) == 2 && !h.app.actionBusy })
			if got := calls.all(); !slices.Equal(got, want) {
				t.Errorf("did %q, want %q", got, want)
			}
		})
	}
	if ref, _ := requestHeadRef(forge.ChangeRequest{Provider: forge.Gerrit, Number: 1205, PatchSet: 3}); ref != "refs/changes/05/1205/3" {
		t.Errorf("Gerrit ref %q", ref)
	}
}

func TestRequestWorktreeFailureIsTold(t *testing.T) {
	h, base := actionTestApp(t)
	h.app.snapshot.Remotes = []repository.Remote{{Name: "origin", URLs: []string{"https://github.com/octo/project.git"}}}
	calls := &callRecorder{}
	h.app.session = requestFetchSession{base, calls, errors.New("fatal: couldn't find remote ref")}
	h.app.openRequestWorktree(h.app.changeRequests.items[0])
	h.waitFor(t, "the failure", func() bool { return !h.app.actionBusy })
	h.refresh()
	if calls.hasPrefix("worktree:") || !slices.ContainsFunc(h.texts(), func(text string) bool { return strings.Contains(text, "origin has no branch feature any more") }) {
		t.Fatalf("did %q, says %q", calls.all(), h.texts())
	}
}
