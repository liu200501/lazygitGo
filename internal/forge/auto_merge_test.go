package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func offers(s Standing, kind ActionKind) bool { _, ok := s.Offer(kind); return ok }

func TestGitHubOffersAutoMergeWhereItWouldWait(t *testing.T) {
	mergeable := true
	repo := githubRepoSettings{AllowMerge: true, AllowAuto: true}
	repo.Permissions.Push = true
	pull := githubPullState{State: "open", Mergeable: &mergeable, MergeableState: "blocked"}
	if !offers(githubStanding(repo, pull, "me"), ActionAutoMerge) {
		t.Error("not offered while a required check runs")
	}
	pull.MergeableState = "clean"
	if offers(githubStanding(repo, pull, "me"), ActionAutoMerge) {
		t.Error("offered with nothing to wait for")
	}
	pull.MergeableState, pull.Draft = "blocked", true
	if offers(githubStanding(repo, pull, "me"), ActionAutoMerge) {
		t.Error("offered for a draft")
	}
	pull.Draft, repo.AllowAuto = false, false
	if offers(githubStanding(repo, pull, "me"), ActionAutoMerge) {
		t.Error("offered where the repository does not allow it")
	}
	pull.AutoMerge = &struct{}{}
	if s := githubStanding(repo, pull, "me"); !s.AutoMerging || !offers(s, ActionCancelAutoMerge) || offers(s, ActionAutoMerge) {
		t.Errorf("while waiting = %+v", s)
	}
}

func TestGitHubAutoMergeNamesTheHeadCommit(t *testing.T) {
	runner := &hostRunner{tool: "gh", answer: func(string) (string, error) { return `{"node_id":"N1"}`, nil }}
	client := NewCLIClient(runner)
	request := ChangeRequest{Provider: GitHub, Number: 3}
	action := Action{Kind: ActionAutoMerge, Method: MergeSquash, Message: "Title\n\nBody"}
	if client.Perform(context.Background(), request, action) == nil || len(runner.calls) != 0 {
		t.Fatal("asked without naming a commit")
	}
	action.ExpectedHead = "abc"
	if err := client.Perform(context.Background(), request, action); err != nil {
		t.Fatal(err)
	}
	call := runner.calls[len(runner.calls)-1]
	for _, want := range []string{"id=N1", "method=SQUASH", "head=abc", "title=Title", "body=Body", "expectedHeadOid:$head", "enablePullRequestAutoMerge"} {
		if !strings.Contains(call, want) {
			t.Errorf("%q is missing from %s", want, call)
		}
	}
}

func TestGitLabAutoMergeNeedsARunningPipeline(t *testing.T) {
	status := "running"
	runner := &hostRunner{tool: "glab"}
	runner.answer = func(string) (string, error) {
		return `{"state":"opened","head_pipeline":{"status":"` + status + `"}}`, nil
	}
	client := NewCLIClient(runner)
	request := ChangeRequest{Provider: GitLab, Number: 3}
	action := Action{Kind: ActionAutoMerge, Method: MergeCommit, ExpectedHead: "abc"}
	if err := client.Perform(context.Background(), request, action); err != nil {
		t.Fatal(err)
	}
	if call := runner.calls[len(runner.calls)-1]; !strings.Contains(call, "auto_merge=true") || !strings.Contains(call, "sha=abc") {
		t.Errorf("call = %s", call)
	}
	// It ended meanwhile: asking now would merge at once, checks or no checks.
	status, runner.calls = "failed", nil
	if err := client.Perform(context.Background(), request, action); !errors.Is(err, ErrNothingToWaitFor) || len(runner.calls) != 1 {
		t.Errorf("after the pipeline = %v, calls %q", err, runner.calls)
	}
}

func TestGiteaAutoMergeReadsTheTimeline(t *testing.T) {
	timeline, state, required := `[{"type":"pull_scheduled_merge"}]`, "pending", "true"
	runner := &hostRunner{tool: giteaTool}
	runner.answer = func(call string) (string, error) {
		switch {
		case strings.HasSuffix(call, "timeline?limit=50&page=1"):
			return timeline, nil
		case strings.Contains(call, "timeline"):
			return "[]", nil
		case strings.HasSuffix(call, "/branches/main"):
			return `{"enable_status_check":` + required + `}`, nil
		case strings.HasSuffix(call, "/status"):
			return `{"state":"` + state + `","total_count":1}`, nil
		case strings.HasSuffix(call, "/pulls/3"):
			return `{"number":3,"state":"open","mergeable":true,"head":{"sha":"abc"},"base":{"ref":"main"}}`, nil
		case call == "api {repository}":
			return `{"allow_merge_commits":true,"permissions":{"push":true}}`, nil
		}
		return "{}", nil
	}
	client := NewCLIClient(runner)
	request := ChangeRequest{Provider: Gitea, Number: 3}
	standing := func() Standing {
		t.Helper()
		s, err := client.Standing(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := standing(); !s.AutoMerging || !offers(s, ActionCancelAutoMerge) {
		t.Errorf("scheduled = %+v", s)
	}
	timeline = `[{"type":"pull_scheduled_merge"},{"type":"pull_cancel_scheduled_merge"}]`
	if s := standing(); s.AutoMerging || !offers(s, ActionAutoMerge) {
		t.Errorf("taken back = %+v", s)
	}
	// Without a rule that requires them, the server would not wait for checks.
	required = "false"
	if s := standing(); offers(s, ActionAutoMerge) {
		t.Errorf("offered with no required check = %+v", s)
	}
	required, state = "true", "success"
	if s := standing(); offers(s, ActionAutoMerge) {
		t.Errorf("offered after the checks = %+v", s)
	}
	err := client.Perform(context.Background(), request, Action{Kind: ActionAutoMerge, Method: MergeCommit, ExpectedHead: "abc"})
	if !errors.Is(err, ErrNothingToWaitFor) {
		t.Errorf("after the checks = %v", err)
	}
}
