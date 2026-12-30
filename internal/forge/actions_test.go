package forge

import (
	"context"
	"slices"
	"strings"
	"testing"
)

type actionRunner struct {
	tool      string
	responses map[string]string // by the endpoint argument
	calls     []string
}

func (r *actionRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *actionRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.calls = append(r.calls, strings.Join(args, " "))
	if len(args) == 2 {
		return r.responses[args[1]], nil
	}
	return "{}", nil
}

func TestMergeNamesTheHeadCommit(t *testing.T) {
	tests := []struct {
		tool     string
		provider Provider
		want     string
	}{
		{"gh", GitHub, "api --method PUT repos/{owner}/{repo}/pulls/3/merge --raw-field merge_method=squash --raw-field sha=abc --raw-field commit_title=Title --raw-field commit_message=Body"},
		{"glab", GitLab, "api --method PUT projects/:fullpath/merge_requests/3/merge --raw-field sha=abc --raw-field squash=true --raw-field should_remove_source_branch=false --raw-field squash_commit_message=Title\n\nBody"},
	}
	for _, test := range tests {
		runner := &actionRunner{tool: test.tool}
		client := NewCLIClient(runner)
		request := ChangeRequest{Provider: test.provider, Number: 3}
		action := Action{Kind: ActionMerge, Method: MergeSquash, Message: "Title\n\nBody", ExpectedHead: "abc"}
		if err := client.Perform(context.Background(), request, action); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(runner.calls, []string{test.want}) {
			t.Errorf("%s calls = %q", test.tool, runner.calls)
		}
		action.ExpectedHead = ""
		if client.Perform(context.Background(), request, action) == nil || len(runner.calls) != 1 {
			t.Errorf("%s merged without naming a commit", test.tool)
		}
	}
}

func TestGitHubStanding(t *testing.T) {
	var repo githubRepoSettings
	repo.FullName, repo.DefaultBranch = "me/app", "main"
	repo.AllowSquash, repo.AllowRebase = true, true
	repo.Permissions.Push = true
	var pull githubPullState
	mergeable := true
	pull.State, pull.Mergeable, pull.MergeableState = "open", &mergeable, "clean"
	pull.User.Login = "me"
	pull.Head.Ref = "topic"

	s := githubStanding(repo, pull, "me")
	if !slices.Equal(s.Methods, []MergeMethod{MergeSquash, MergeRebase}) {
		t.Errorf("methods = %v", s.Methods)
	}
	if o, _ := s.Offer(ActionApprove); o.Blocked != BlockedOwnRequest {
		t.Errorf("own approval = %+v", o)
	}
	if o, ok := s.Offer(ActionMerge); !ok || o.Blocked != "" {
		t.Errorf("merge = %+v %v", o, ok)
	}
	if s.CanDeleteBranch {
		t.Error("a branch of an unknown repository must not be deletable")
	}

	pull.Draft = true
	if o, _ := githubStanding(repo, pull, "me").Offer(ActionMerge); o.Blocked != BlockedDraft {
		t.Errorf("draft merge = %+v", o)
	}

	repo.Permissions.Push = false
	s = githubStanding(repo, pull, "someone")
	for _, kind := range []ActionKind{ActionMerge, ActionClose, ActionReady} {
		if _, ok := s.Offer(kind); ok {
			t.Errorf("%s offered without access", kind)
		}
	}

	pull.State = "closed"
	pull.Merged = true
	if _, ok := githubStanding(repo, pull, "me").Offer(ActionReopen); ok {
		t.Error("a merged request cannot be reopened")
	}
}

func TestGitLabStanding(t *testing.T) {
	var project gitlabProjectSettings
	project.SquashOption, project.DefaultBranch = "default_on", "main"
	project.Permissions.Group = &gitlabAccess{Level: 40}
	merge := gitlabState{State: "opened", MergeStatus: "ci_must_pass", SHA: "abc", SourceBranch: "topic", RemoveBranch: true}
	merge.User.CanMerge = true

	s := gitlabStanding(project, merge, &gitlabApprovalState{HasApproved: true}, "me")
	if !slices.Equal(s.Methods, []MergeMethod{MergeSquash, MergeCommit}) || !s.DeleteBranch || s.Head != "abc" {
		t.Errorf("standing = %+v", s)
	}
	if o, _ := s.Offer(ActionMerge); o.Blocked != BlockedPipeline {
		t.Errorf("merge = %+v", o)
	}
	if o, _ := s.Offer(ActionApprove); o.Blocked != BlockedApproved {
		t.Errorf("approve = %+v", o)
	}

	merge.State = "closed"
	s = gitlabStanding(project, merge, nil, "me")
	if _, ok := s.Offer(ActionReopen); !ok {
		t.Error("a closed request can be reopened")
	}
}

func TestGitLabDraftTitle(t *testing.T) {
	for _, title := range []string{"Draft: Fix", "[Draft] Fix", "(draft) Draft: Fix", "Fix"} {
		if got := gitlabDraftTitle(title, false); got != "Fix" {
			t.Errorf("ready %q = %q", title, got)
		}
		if got := gitlabDraftTitle(title, true); got != "Draft: Fix" {
			t.Errorf("draft %q = %q", title, got)
		}
	}
}

func TestAnUnknownToolOffersNothing(t *testing.T) {
	client := NewCLIClient(&actionRunner{tool: "svn"})
	s, err := client.Standing(context.Background(), ChangeRequest{Provider: Bitbucket, Number: 1})
	if err != nil || len(s.Offers) != 0 {
		t.Fatalf("standing = %+v, %v", s, err)
	}
}
