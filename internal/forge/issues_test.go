package forge

import (
	"context"
	"strings"
	"testing"
)

type issueRunner struct {
	tool    string
	answers map[string]string
	calls   []string
}

func (r *issueRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *issueRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.calls = append(r.calls, strings.Join(args, " "))
	for prefix, answer := range r.answers {
		if strings.HasPrefix(args[1], prefix) {
			return answer, nil
		}
	}
	return `{}`, nil
}

func TestListIssuesLeavesOutPullRequests(t *testing.T) {
	r := &issueRunner{tool: "gh", answers: map[string]string{
		"repos/{owner}/{repo}/issues?": `[{"number":2,"title":"A","state":"open","labels":[{"name":"bug","color":"ff0000"}]},{"number":1,"pull_request":{}}]`,
	}}
	issues, more, err := NewIssueClient(r).ListIssues(context.Background(), IssueQuery{State: FilterOpen}, 50)
	if err != nil || more || len(issues) != 1 || issues[0].Number != 2 || issues[0].LabelStyles["bug"].Color != "#ff0000" {
		t.Fatalf("issues %+v, more %v, err %v", issues, more, err)
	}
}

func TestIssueWritesNameEachServersEndpoint(t *testing.T) {
	for _, test := range []struct {
		tool     string
		provider Provider
		want     []string
	}{
		{"gh", GitHub, []string{"PATCH repos/{owner}/{repo}/issues/3 ", "state=closed", "DELETE repos/{owner}/{repo}/issues/comments/9"}},
		{"glab", GitLab, []string{"PUT projects/:fullpath/issues/3 ", "state_event=close", "DELETE projects/:fullpath/issues/3/notes/9"}},
		{giteaTool, Gitea, []string{"PATCH {repository}/issues/3 ", `{"state":"closed"}`, "DELETE {repository}/issues/comments/9"}},
	} {
		r := &issueRunner{tool: test.tool}
		client, issue := NewIssueClient(r), Issue{Provider: test.provider, Number: 3}
		if err := client.SetIssueOpen(context.Background(), issue, false); err != nil {
			t.Fatal(err)
		}
		if err := client.DeleteIssueComment(context.Background(), issue, Discussion{CommentID: "9"}); err != nil {
			t.Fatal(err)
		}
		all := strings.Join(r.calls, "\n")
		for _, want := range test.want {
			if !strings.Contains(all, want) {
				t.Errorf("%s: %q is not in %q", test.tool, want, all)
			}
		}
	}
}

func TestIssuesAreRefusedWhereThereAreNone(t *testing.T) {
	_, _, err := NewIssueClient(&issueRunner{tool: gerritTool}).ListIssues(context.Background(), IssueQuery{}, 10)
	if err != ErrNoIssues {
		t.Fatalf("err %v", err)
	}
}
