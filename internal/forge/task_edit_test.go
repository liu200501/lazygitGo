package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A comment whose task is ticked is read again first, and is not written over
// when someone else has changed it.
func TestTickedCommentIsReadAgain(t *testing.T) {
	const was, ticked = "- [ ] one", "- [x] one"
	server := bitbucketServerPath(7) + "/comments/9"
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		kind     DiscussionKind
		path     string
		answer   string
		want     string
	}{
		{"github", GitHub, "gh", DiscussionGeneral, "repos/{owner}/{repo}/issues/comments/9", `{"body":"- [ ] one\r\n"}`, "PATCH repos/{owner}/{repo}/issues/comments/9"},
		{"github diff", GitHub, "gh", DiscussionCode, "repos/{owner}/{repo}/pulls/comments/9", `{"body":"- [ ] one"}`, "PATCH repos/{owner}/{repo}/pulls/comments/9"},
		{"gitlab", GitLab, "glab", DiscussionThread, "projects/:fullpath/merge_requests/7/notes/9", `{"id":9,"body":"- [ ] one"}`, "PUT projects/:fullpath/merge_requests/7/notes/9"},
		{"gitea", Gitea, giteaTool, DiscussionGeneral, "{repository}/issues/comments/9", `{"id":9,"body":"- [ ] one"}`, "PATCH {repository}/issues/comments/9"},
		{"gitea diff", Gitea, giteaTool, DiscussionCode, "{repository}/pulls/7/reviews/4/comments", `[{"id":8,"body":"x"},{"id":9,"body":"- [ ] one"}]`, "PATCH {repository}/issues/comments/9"},
		{"bitbucket cloud", Bitbucket, bitbucketCloudTool, DiscussionGeneral, "{repository}/pullrequests/7/comments/9", `{"content":{"raw":"- [ ] one"}}`, "PUT {repository}/pullrequests/7/comments/9"},
		{"bitbucket server", Bitbucket, bitbucketServerTool, DiscussionGeneral, server, `{"id":9,"version":2,"text":"- [ ] one"}`, "PUT " + server},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &scripted{tool: test.tool, answers: map[string]string{test.path: test.answer}}
			client, request := NewCLIClient(host), ChangeRequest{Provider: test.provider, Number: 7}
			tick := Mutation{Kind: MutationEdit, Body: ticked, WasBody: was, Discussion: Discussion{CommentID: "9", ReviewID: "4", Kind: test.kind}}
			if err := client.Mutate(t.Context(), request, tick); err != nil {
				t.Fatal(err)
			}
			host.wrote(t, test.want+" …"+ticked)
			host.writes = nil
			tick.WasBody = "- [ ] another"
			if err := client.Mutate(t.Context(), request, tick); !errors.Is(err, ErrTextChanged) || len(host.writes) > 0 {
				t.Fatalf("a tick over someone else's text: %v, wrote %q", err, host.writes)
			}
		})
	}
}

func TestTickedIssueTextsAreReadAgain(t *testing.T) {
	for _, test := range []struct {
		tool     string
		provider Provider
		issue    string
		comment  string
		method   string
		field    string
	}{
		{"gh", GitHub, "repos/{owner}/{repo}/issues/3", "repos/{owner}/{repo}/issues/comments/9", "PATCH", "body"},
		{"glab", GitLab, "projects/:fullpath/issues/3", "projects/:fullpath/issues/3/notes/9", "PUT", "description"},
		{giteaTool, Gitea, "{repository}/issues/3", "{repository}/issues/comments/9", "PATCH", "body"},
	} {
		t.Run(string(test.provider), func(t *testing.T) {
			host := &scripted{tool: test.tool, answers: map[string]string{
				test.issue: `{"` + test.field + `":"- [ ] one"}`, test.comment: `{"body":"- [ ] two"}`,
			}}
			client := NewIssueClient(host)
			issue := Issue{Provider: test.provider, Number: 3, Body: "- [ ] one"}
			comment := Discussion{CommentID: "9", Body: "- [ ] two"}
			if err := client.EditIssueBody(t.Context(), issue, "- [x] one"); err != nil {
				t.Fatal(err)
			}
			if err := client.EditIssueComment(t.Context(), issue, comment, "- [x] two"); err != nil {
				t.Fatal(err)
			}
			host.wrote(t, test.method+" "+test.issue+" …"+test.field+"…- [x] one", test.method+" "+test.comment+" …- [x] two")
			host.writes = nil
			issue.Body, comment.Body = "older", "older"
			if err := client.EditIssueBody(t.Context(), issue, "- [x] one"); !errors.Is(err, ErrTextChanged) {
				t.Errorf("the description: %v", err)
			}
			if err := client.EditIssueComment(t.Context(), issue, comment, "- [x] two"); !errors.Is(err, ErrTextChanged) {
				t.Errorf("the comment: %v", err)
			}
			if len(host.writes) > 0 {
				t.Errorf("wrote %q", host.writes)
			}
		})
	}
}

// The author of an issue may change its description, and who may write in the
// project. The project is only asked where that decides something.
func TestWhoMayTickAnIssue(t *testing.T) {
	for _, test := range []struct {
		name, tool   string
		issue, asked string
		project      string
		want         bool
	}{
		{"author", "gh", `{"number":3,"body":"- [ ] a","user":{"login":"me"}}`, "", "", true},
		{"writer", "gh", `{"number":3,"body":"- [ ] a","user":{"login":"ann"}}`, "repos/{owner}/{repo}", `{"permissions":{"push":true}}`, true},
		{"reader", "gh", `{"number":3,"body":"- [ ] a","user":{"login":"ann"}}`, "repos/{owner}/{repo}", `{"permissions":{"push":false}}`, false},
		{"no task", "gh", `{"number":3,"body":"a","user":{"login":"ann"}}`, "", "", false},
		{"planner", "glab", `{"iid":3,"description":"- [ ] a","author":{"username":"ann"}}`, gitlabProject, `{"permissions":{"project_access":{"access_level":15}}}`, true},
		{"guest", "glab", `{"iid":3,"description":"- [ ] a","author":{"username":"ann"}}`, gitlabProject, `{"permissions":{"project_access":{"access_level":10}}}`, false},
		{"gitea writer", giteaTool, `{"number":3,"body":"- [ ] a","user":{"login":"ann"}}`, "{repository}", `{"permissions":{"push":true}}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &projectRunner{tool: test.tool, project: test.project, answers: map[string]string{
				issuePath(test.tool, 3): test.issue, "user": `{"login":"me","username":"me"}`,
			}}
			detail, err := NewIssueClient(host).GetIssue(t.Context(), Issue{Provider: toolProvider(test.tool), Number: 3})
			if err != nil {
				t.Fatal(err)
			}
			if detail.CanEdit != test.want || host.asked != test.asked {
				t.Errorf("may edit = %v, asked for %q", detail.CanEdit, host.asked)
			}
		})
	}
}

// projectRunner answers for an issue, and notes that the project was asked for.
type projectRunner struct {
	tool, project, asked string
	answers              map[string]string
}

func (r *projectRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *projectRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	switch answer, ok := r.answers[args[1]]; {
	case ok:
		return answer, nil
	case strings.Contains(args[1], "/comments") || strings.Contains(args[1], "/notes"):
		return "[]", nil
	}
	r.asked = args[1]
	return r.project, nil
}
