package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
)

// scripted is a server that answers by method and path, "GET" being left out,
// and records what was written to it. A path without an answer is not there.
type scripted struct {
	tool    string
	answers map[string]string
	mu      sync.Mutex
	writes  []string
}

func (r *scripted) PullRequestTool(context.Context) (string, error) { return r.tool, nil }
func (r *scripted) GerritTarget(context.Context) (string, string, error) {
	return "https://gerrit.example", "app", nil
}
func (r *scripted) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	return r.RunHostingInput(ctx, tool, args, "")
}
func (r *scripted) RunHostingInput(_ context.Context, _ string, args []string, input string) (string, error) {
	method, endpoint, body := "", "", input
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--method":
			i++
			method = args[i]
		case "--body":
			i++
			body = args[i]
		case "--raw-field", "--field":
			i++
			if endpoint == "graphql" && method == "" {
				method = "POST"
			}
			body = strings.TrimSpace(body + " " + args[i])
		case "--input", "--header":
			i++
		default:
			if !strings.HasPrefix(args[i], "--") {
				endpoint = args[i]
			}
		}
	}
	path, _, _ := strings.Cut(endpoint, "?")
	key := path
	if method != "" && method != "GET" {
		key = method + " " + path
		r.mu.Lock()
		r.writes = append(r.writes, strings.TrimSpace(key+" "+body))
		r.mu.Unlock()
	}
	// A GraphQL call is told by a word of its query.
	for name, answer := range r.answers {
		if word, ok := strings.CutPrefix(name, "graphql "); ok && path == "graphql" && strings.Contains(body, word) {
			return refusal(answer)
		}
	}
	if answer, ok := r.answers[key]; ok {
		return refusal(answer)
	}
	if method != "" && method != "GET" {
		return "{}", nil
	}
	return "", errors.New("Not Found (HTTP 404)")
}

// refusal is an answer that begins with "!".
func refusal(answer string) (string, error) {
	if text, refused := strings.CutPrefix(answer, "!"); refused {
		return "", errors.New(text)
	}
	return answer, nil
}

// wrote compares the writes with the wanted ones, each of which is a
// beginning, a "…" and what else is in it.
func (r *scripted) wrote(t *testing.T, want ...string) {
	t.Helper()
	ok := len(r.writes) == len(want)
	for i := 0; ok && i < len(want); i++ {
		parts := strings.Split(want[i], "…")
		ok = strings.HasPrefix(r.writes[i], parts[0])
		for _, part := range parts[1:] {
			ok = ok && strings.Contains(r.writes[i], part)
		}
	}
	if !ok {
		t.Fatalf("wrote\n%s\nwant\n%s", strings.Join(r.writes, "\n"), strings.Join(want, "\n"))
	}
}

const (
	cloudPull = `{"id":7,"title":"Old","description":"Text","state":"OPEN","author":{"uuid":"{ada}"},
		"source":{"branch":{"name":"topic"},"commit":{"hash":"abc123"},"repository":{"full_name":"me/app"}},
		"destination":{"branch":{"name":"main","merge_strategies":["merge_commit","squash","fast_forward"],"default_merge_strategy":"squash"},"repository":{"full_name":"me/app"}},
		"reviewers":[{"uuid":"{bob}"}],"participants":[{"user":{"uuid":"{me}"},"approved":true,"state":"approved"}]}`
	centerPull = `{"id":7,"version":3,"title":"Old","description":"Text","state":"OPEN","open":true,
		"fromRef":{"id":"refs/heads/topic","latestCommit":"abc123"},"toRef":{"id":"refs/heads/main"},
		"reviewers":[{"user":{"name":"bob","slug":"bob"},"status":"NEEDS_WORK"}]}`
)

var twoComments = []LineComment{
	{Line: LineTarget{Path: "a.go", NewLine: 4, BaseSHA: "base", StartSHA: "start", HeadSHA: "abc123"}, Body: "first"},
	{Line: LineTarget{Path: "a.go", OldLine: 9, BaseSHA: "base", StartSHA: "start", HeadSHA: "abc123"}, Body: "second"},
}

func TestReviewIsSentTogether(t *testing.T) {
	review := Review{Verdict: VerdictChanges, Body: "Please fix", HeadSHA: "abc123", Comments: twoComments}
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		answers  map[string]string
		want     []string
	}{
		{"github", GitHub, "gh", nil, []string{
			`POST repos/{owner}/{repo}/pulls/7/reviews {"event":"REQUEST_CHANGES","body":"Please fix","commit_id":"abc123"…"side":"RIGHT"…"side":"LEFT"`}},
		{"gitea", Gitea, giteaTool, map[string]string{"POST {repository}/pulls/7/reviews": `{"id":5}`}, []string{
			`POST {repository}/pulls/7/reviews …"REQUEST_CHANGES"…"new_position":4…"old_position":9`}},
		{"gerrit", Gerrit, gerritTool, nil, []string{
			`POST changes/7/revisions/abc123/review …"Code-Review":-1…"line":4…"side":"PARENT"`}},
		{"gitlab", GitLab, "glab", map[string]string{
			"projects/:fullpath": `{"id":1,"path_with_namespace":"me/app"}`, "user": `{"id":2,"username":"me"}`,
			"projects/:fullpath/merge_requests/7":                               `{"iid":7,"sha":"abc123","reviewers":[{"id":2,"username":"me"}]}`,
			"projects/:fullpath/merge_requests/7/draft_notes":                   `[]`,
			"POST projects/:fullpath/merge_requests/7/draft_notes":              `{"id":11}`,
			"POST projects/:fullpath/merge_requests/7/draft_notes/bulk_publish": ``,
			"graphql mergeRequestRequestChanges":                                `{"data":{"mergeRequestRequestChanges":{"errors":[]}}}`,
		}, []string{
			"POST graphql …number=0", "POST projects/:fullpath/merge_requests/7/draft_notes note=first",
			"POST projects/:fullpath/merge_requests/7/draft_notes note=second", "POST projects/:fullpath/merge_requests/7/draft_notes note=Please fix",
			"POST projects/:fullpath/merge_requests/7/draft_notes/bulk_publish", "POST graphql …number=7"}},
		{"bitbucket cloud", Bitbucket, bitbucketCloudTool, map[string]string{"{repository}/pullrequests/7": cloudPull}, []string{
			`POST {repository}/pullrequests/7/comments …"first"…"to":4`, `POST {repository}/pullrequests/7/comments …"second"…"from":9`,
			`POST {repository}/pullrequests/7/comments {"content":{"raw":"Please fix"}}`, "POST {repository}/pullrequests/7/request-changes"}},
		{"bitbucket server", Bitbucket, bitbucketServerTool, map[string]string{
			bitbucketServerPath(7): centerPull, bitbucketServerPath(7) + "/review": `{"values":[]}`,
			"POST " + bitbucketServerPath(7) + "/comments": `{"id":21,"version":0}`,
		}, []string{
			"POST " + bitbucketServerPath(7) + `/comments …"state":"PENDING"`, "POST " + bitbucketServerPath(7) + `/comments …"fileType":"FROM"`,
			"PUT " + bitbucketServerPath(7) + `/review …"commentText":"Please fix"…"NEEDS_WORK"`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: test.answers}
			if err := NewCLIClient(server).Review(t.Context(), ChangeRequest{Provider: test.provider, Number: 7}, review); err != nil {
				t.Fatalf("%v, wrote %q", err, server.writes)
			}
			server.wrote(t, test.want...)
		})
	}
}

// What was posted before a failure is told, so that it is not sent twice.
func TestReviewSentByHalfSaysWhatWasSent(t *testing.T) {
	path := "{repository}/pullrequests/7"
	server := &scripted{tool: bitbucketCloudTool, answers: map[string]string{path: cloudPull, "POST " + path + "/request-changes": "!no (HTTP 403)"}}
	client, request := NewCLIClient(server), ChangeRequest{Provider: Bitbucket, Number: 7}
	review := Review{Verdict: VerdictChanges, Body: "Fix", HeadSHA: "abc123", Comments: twoComments}
	var half *PartlySentError
	if err := client.Review(t.Context(), request, review); !errors.As(err, &half) || half.Sent != 2 || !half.Text {
		t.Fatalf("got %#v", err)
	}
	server.writes = nil
	review.HeadSHA = "other"
	if err := client.Review(t.Context(), request, review); !errors.Is(err, ErrHeadMoved) || len(server.writes) > 0 {
		t.Fatalf("a review of another commit: %v, wrote %q", err, server.writes)
	}

	// Drafts that cannot be published are taken away again.
	path = bitbucketServerPath(7)
	server = &scripted{tool: bitbucketServerTool, answers: map[string]string{
		path: centerPull, path + "/review": `{"values":[]}`, "POST " + path + "/comments": `{"id":21}`,
		path + "/comments/21": `{"id":21,"version":1,"state":"PENDING"}`, "PUT " + path + "/review": "!no (HTTP 500)"}}
	review.HeadSHA, review.Comments = "abc123", twoComments[:1]
	if err := NewCLIClient(server).Review(t.Context(), request, review); err == nil || errors.As(err, &half) {
		t.Fatalf("got %v", err)
	}
	server.wrote(t, "POST "+path+"/comments", "PUT "+path+"/review", "DELETE "+path+"/comments/21")
}

func TestReviewIsCheckedBeforeItIsSent(t *testing.T) {
	for _, review := range []Review{
		{Verdict: VerdictChanges, HeadSHA: "a"}, {Verdict: VerdictComment, HeadSHA: "a"}, {Verdict: VerdictApprove},
		{Verdict: "maybe", Body: "x", HeadSHA: "a"}, {Verdict: VerdictComment, HeadSHA: "a", Comments: []LineComment{{Line: LineTarget{Path: "a", NewLine: 1}}}},
	} {
		server := &scripted{tool: "gh"}
		if NewCLIClient(server).Review(t.Context(), ChangeRequest{Provider: GitHub, Number: 7}, review) == nil || len(server.writes) > 0 {
			t.Errorf("%+v was sent: %q", review, server.writes)
		}
	}
}

func TestReviewersAreAddedAndRemoved(t *testing.T) {
	change := ReviewerChange{Add: []Person{{ID: "{eve}", Username: "eve"}}, Remove: []Person{{ID: "{bob}", Username: "bob"}}}
	gitlab := map[string]string{
		"projects/:fullpath": `{"id":1,"path_with_namespace":"me/app"}`, "projects/:fullpath/merge_requests/7": `{"iid":7,"reviewers":[]}`,
		"graphql REMOVE": `{"data":{"mergeRequestSetReviewers":{"errors":[]}}}`,
		"graphql APPEND": `{"data":{"mergeRequestSetReviewers":{"errors":[],"mergeRequest":{"reviewers":{"nodes":[{"username":"eve"}]}}}}}`,
	}
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		answers  map[string]string
		want     []string
	}{
		{"github", GitHub, "gh", map[string]string{"POST repos/{owner}/{repo}/pulls/7/requested_reviewers": `{"requested_reviewers":[{"login":"eve"}]}`}, []string{
			`DELETE repos/{owner}/{repo}/pulls/7/requested_reviewers {"reviewers":["bob"]`, `POST repos/{owner}/{repo}/pulls/7/requested_reviewers {"reviewers":["eve"]`}},
		{"gitlab", GitLab, "glab", gitlab, []string{`POST graphql …"bob"`, `POST graphql …"eve"`}},
		{"gitea", Gitea, giteaTool, nil, []string{`DELETE {repository}/pulls/7/requested_reviewers {"reviewers":["bob"]}`, `POST {repository}/pulls/7/requested_reviewers {"reviewers":["eve"]}`}},
		{"gerrit", Gerrit, gerritTool, map[string]string{"POST changes/7/reviewers": `{"reviewers":[{}]}`}, []string{
			"POST changes/7/reviewers/%7Bbob%7D/delete", `POST changes/7/reviewers {"reviewer":"{eve}"}`}},
		{"bitbucket cloud", Bitbucket, bitbucketCloudTool, map[string]string{"{repository}/pullrequests/7": cloudPull}, []string{
			`PUT {repository}/pullrequests/7 {"reviewers":[{"uuid":"{eve}"}],"title":"Old"}`}},
		{"bitbucket server", Bitbucket, bitbucketServerTool, map[string]string{bitbucketServerPath(7): centerPull}, []string{
			"PUT " + bitbucketServerPath(7) + ` …"reviewers":[{"user":{"name":"eve"}}]…"version":3`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: test.answers}
			if err := NewCLIClient(server).SetReviewers(t.Context(), ChangeRequest{Provider: test.provider, Number: 7}, change); err != nil {
				t.Fatalf("%v, wrote %q", err, server.writes)
			}
			server.wrote(t, test.want...)
		})
	}
	// GitLab answers without an error where it did not take them: its free plan
	// keeps the one it has, and one who may only read has nobody asked.
	for listed, want := range map[string]error{`{"username":"bob"}`: ErrReviewerNotTaken, "": ErrReviewersNeedAccess} {
		gitlab["graphql APPEND"] = `{"data":{"mergeRequestSetReviewers":{"errors":[],"mergeRequest":{"reviewers":{"nodes":[` + listed + `]}}}}}`
		err := NewCLIClient(&scripted{tool: "glab", answers: gitlab}).SetReviewers(t.Context(), ChangeRequest{Provider: GitLab, Number: 7}, ReviewerChange{Add: change.Add})
		if !errors.Is(err, want) {
			t.Errorf("GitLab listing %q: %v, want %v", listed, err, want)
		}
	}
}

func TestRequestTextIsEdited(t *testing.T) {
	message := "Old\n\nText\n\nChange-Id: I" + strings.Repeat("a", 40) + "\n"
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		path     string
		answer   string
		want     string
	}{
		{"github", GitHub, "gh", "repos/{owner}/{repo}/pulls/7", `{"title":"Old","body":"Text"}`, `PATCH repos/{owner}/{repo}/pulls/7 {"title":"New"}`},
		{"gitlab", GitLab, "glab", "projects/:fullpath/merge_requests/7", `{"title":"Old","description":"Text"}`, `PUT projects/:fullpath/merge_requests/7 {"title":"New"}`},
		{"gitea", Gitea, giteaTool, "{repository}/pulls/7", `{"title":"Old","body":"Text"}`, `PATCH {repository}/pulls/7 {"title":"New"}`},
		{"bitbucket cloud", Bitbucket, bitbucketCloudTool, "{repository}/pullrequests/7", cloudPull, `PUT {repository}/pullrequests/7 {"reviewers":[{"uuid":"{bob}"}],"title":"New"}`},
		{"bitbucket server", Bitbucket, bitbucketServerTool, bitbucketServerPath(7), centerPull, "PUT " + bitbucketServerPath(7) + ` …"description":"Text"…"name":"bob"…"title":"New"`},
		{"gerrit", Gerrit, gerritTool, "changes/7", `{"current_revision":"r","revisions":{"r":{"commit":{"message":` + quoted(message) + `}}}}`,
			`PUT changes/7/message …New\n\nText\n\nChange-Id: I`},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: map[string]string{test.path: test.answer}}
			client, request := NewCLIClient(server), ChangeRequest{Provider: test.provider, Number: 7}
			edit := RequestEdit{Title: "New", WasTitle: "Old", Body: "Text", WasBody: "Text"}
			if test.provider == Gerrit {
				edit.Body = strings.TrimSpace(strings.TrimPrefix(message, "Old"))
				edit.WasBody = edit.Body
			}
			if err := client.EditRequest(t.Context(), request, edit); err != nil {
				t.Fatal(err)
			}
			server.wrote(t, test.want)
			server.writes = nil
			edit.WasTitle = "Older"
			if err := client.EditRequest(t.Context(), request, edit); !errors.Is(err, ErrEditedMeanwhile) || len(server.writes) > 0 {
				t.Fatalf("an edit over someone else's: %v, wrote %q", err, server.writes)
			}
		})
	}
}

func quoted(text string) string { return `"` + strings.ReplaceAll(text, "\n", `\n`) + `"` }

func TestVerdictIsTakenBack(t *testing.T) {
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		answers  map[string]string
		want     string
	}{
		{"github", GitHub, "gh", map[string]string{"user": `{"login":"me"}`, "repos/{owner}/{repo}/pulls/7/reviews": `[{"id":1,"state":"CHANGES_REQUESTED","user":{"login":"me"}},{"id":2,"state":"CHANGES_REQUESTED","user":{"login":"bob"}}]`},
			"PUT repos/{owner}/{repo}/pulls/7/reviews/1/dismissals"},
		{"bitbucket cloud", Bitbucket, bitbucketCloudTool, map[string]string{"{repository}/pullrequests/7": cloudPull}, "DELETE {repository}/pullrequests/7/request-changes"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: test.answers}
			err := NewCLIClient(server).Mutate(t.Context(), ChangeRequest{Provider: test.provider, Number: 7}, Mutation{Kind: MutationWithdraw, Verdict: VerdictChanges})
			if err != nil {
				t.Fatal(err)
			}
			server.wrote(t, test.want)
		})
	}
}

func TestSuggestionIsReadAndApplied(t *testing.T) {
	text := "Look:\n```suggestion\nnew\n```\nand\n````go\n```suggestion\n````\n"
	parts := CommentParts(text)
	if len(parts) != 3 || parts[1].Suggestion != 0 || parts[1].Text != "```suggestion\nnew\n```" {
		t.Fatalf("parts = %+v", parts)
	}
	if block := SuggestionBlock(GitLab, []string{"a ``` b"}, 3); block != "````suggestion:-2+0\na ``` b\n````" || len(suggestionBlocks(block)) != 1 {
		t.Errorf("block = %q", block)
	}
	detail := Detail{Discussions: []Discussion{
		{Path: "a.go", Line: 6, Body: "```suggestion:-2+1\nx\n```"}, {Path: "a.go", Line: 6, StartLine: 5, Body: text, Outdated: true},
		{Path: "a.go", Line: 6, OldSide: true, Body: text}}}
	detail.findSuggestions()
	if got := detail.Discussions[0].Suggestions; len(got) != 1 || got[0].First != 4 || got[0].Last != 7 || !got[0].Open {
		t.Errorf("GitLab's range = %+v", got)
	}
	if got := detail.Discussions[1].Suggestions; len(got) != 1 || got[0].First != 5 || got[0].Last != 6 || got[0].Open {
		t.Errorf("an outdated one = %+v", got)
	}
	if got := detail.Discussions[2].Suggestions; got != nil {
		t.Errorf("one on the old side = %+v", got)
	}

	for _, test := range []struct {
		name, content string
		first, last   int
		lines         []string
		want          string
		err           error
	}{
		{"one line", "a\nb\nc\n", 2, 2, []string{"B"}, "a\nB\nc\n", nil},
		{"removes lines", "a\nb\nc\n", 1, 2, nil, "c\n", nil},
		{"keeps CRLF", "a\r\nb\r\n", 2, 2, []string{"x", "y"}, "a\r\nx\r\ny\r\n", nil},
		{"keeps an end without a break", "a\nb", 2, 2, []string{"B"}, "a\nB", nil},
		{"past the end", "a\n", 2, 2, []string{"B"}, "", ErrSuggestionMoved},
	} {
		got, err := Suggestion{First: test.first, Last: test.last, Lines: test.lines}.apply(test.content)
		if got != test.want || !errors.Is(err, test.err) {
			t.Errorf("%s: %q, %v", test.name, got, err)
		}
	}
	if _, err := (Suggestion{First: 1, Last: 1, Lines: []string{"a"}}).apply("a\n"); err == nil {
		t.Error("one that changes nothing is applied")
	}
}

func TestSuggestionIsCommitted(t *testing.T) {
	file := `{"type":"file","encoding":"base64","sha":"blob","content":"` + base64.StdEncoding.EncodeToString([]byte("a\nb\n")) + `"}`
	changed := base64.StdEncoding.EncodeToString([]byte("a\nB\n"))
	for _, test := range []struct {
		name     string
		provider Provider
		tool     string
		answers  map[string]string
		want     []string
	}{
		{"github", GitHub, "gh", map[string]string{"repos/{owner}/{repo}/pulls/7": `{"head":{"ref":"topic","sha":"abc123","repo":{"full_name":"eve/app"}}}`,
			"repos/{owner}/{repo}/contents/a.go": file}, []string{`POST graphql …createCommitOnBranch…"contents":"` + changed + `"…"expectedHeadOid":"abc123"…"repositoryNameWithOwner":"eve/app"`}},
		{"gitea, from a fork", Gitea, giteaTool, map[string]string{"{repository}/pulls/7": `{"head":{"ref":"topic","sha":"abc123","repo":{"full_name":"eve/app"}},"base":{"repo":{"full_name":"me/app"}}}`,
			"{repository}/contents/a.go": file}, []string{`PUT repos/eve/app/contents/a.go …"branch":"topic","content":"` + changed + `"…"sha":"blob"`}},
		{"gitlab", GitLab, "glab", nil, []string{"PUT suggestions/31/apply"}},
		{"bitbucket server", Bitbucket, bitbucketServerTool, map[string]string{bitbucketServerPath(7): centerPull, bitbucketServerPath(7) + "/comments/21": `{"id":21,"version":2}`},
			[]string{"POST " + bitbucketServerPath(7) + `/comments/21/apply-suggestion …"commentVersion":2…"pullRequestVersion":3,"suggestionIndex":0`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: test.answers}
			client, request := NewCLIClient(server), ChangeRequest{Provider: test.provider, Number: 7}
			choice := SuggestionChoice{Suggestion: Suggestion{ID: "31", Path: "a.go", First: 2, Last: 2, Lines: []string{"B"}, Open: true}, CommentID: "21", HeadSHA: "abc123"}
			if err := client.ApplySuggestion(t.Context(), request, choice); err != nil {
				t.Fatalf("%v, wrote %q", err, server.writes)
			}
			server.wrote(t, test.want...)
			if test.provider == GitLab {
				return // It looks at the commit itself.
			}
			server.writes, choice.HeadSHA = nil, "old"
			if err := client.ApplySuggestion(t.Context(), request, choice); !errors.Is(err, ErrSuggestionMoved) || len(server.writes) > 0 {
				t.Errorf("on another commit: %v, wrote %q", err, server.writes)
			}
		})
	}
}

func TestRequestIsCreatedFromAFork(t *testing.T) {
	for _, test := range []struct {
		name    string
		tool    string
		answers map[string]string
		want    string
	}{
		{"github", "gh", map[string]string{"POST repos/{owner}/{repo}/pulls": `{"number":8}`}, "POST repos/{owner}/{repo}/pulls …head=eve/x:topic…head_repo=app…draft=true"},
		{"gitlab", "glab", map[string]string{"projects/:fullpath": `{"id":31}`, "POST projects/eve%2Fx%2Fapp/merge_requests": `{"iid":8}`},
			"POST projects/eve%2Fx%2Fapp/merge_requests title=Draft: New…target_project_id=31"},
		{"gitea", giteaTool, map[string]string{"POST {repository}/pulls": `{"number":8}`}, `POST {repository}/pulls …"head":"eve/x:topic"…"title":"WIP: New"`},
		{"bitbucket cloud", bitbucketCloudTool, map[string]string{"POST {repository}/pullrequests": `{"id":8}`, "user": `{"uuid":"{me}"}`,
			"{repository}/effective-default-reviewers": `{"values":[{"user":{"uuid":"{me}"}},{"user":{"uuid":"{bob}"}}]}`},
			`POST {repository}/pullrequests …"draft":true…"reviewers":[{"uuid":"{bob}"}]…"full_name":"eve/x/app"`},
		{"bitbucket server", bitbucketServerTool, map[string]string{"POST {repository}/pull-requests": `{"id":8}`},
			`POST {repository}/pull-requests …"draft":true…"project":{"key":"eve/x"},"slug":"app"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := &scripted{tool: test.tool, answers: test.answers}
			created, err := NewCLIClient(server).Create(t.Context(), NewRequest{Title: " New ", Body: "Why", Source: "topic", Target: "topic", SourceProject: "eve/x/app", Draft: true})
			if err != nil || created.Number != 8 {
				t.Fatalf("%+v, %v, wrote %q", created, err, server.writes)
			}
			server.wrote(t, test.want)
		})
	}
	for _, request := range []NewRequest{{Source: "a", Target: "b"}, {Title: "x", Source: "a"}, {Title: "x", Source: "a", Target: "a"}} {
		if _, err := NewCLIClient(&scripted{tool: "gh"}).Create(t.Context(), request); err == nil {
			t.Errorf("%+v was sent", request)
		}
	}
}

func TestReviewersNotAskedKeepsTheRequest(t *testing.T) {
	server := &scripted{tool: "gh", answers: map[string]string{"POST repos/{owner}/{repo}/pulls": `{"number":8}`,
		"POST repos/{owner}/{repo}/pulls/8/requested_reviewers": "!no (HTTP 422)"}}
	created, err := NewCLIClient(server).Create(t.Context(), NewRequest{Title: "New", Source: "topic", Target: "main", Reviewers: []Person{{Username: "bob"}}})
	if created.Number != 8 || !errors.Is(err, ErrReviewersNotAsked) {
		t.Fatalf("%+v, %v", created, err)
	}
}

func TestTemplatesOfAProject(t *testing.T) {
	names := func(templates []Template) (names []string) {
		for _, template := range templates {
			names = append(names, template.Path)
		}
		return names
	}
	github := []string{"docs/pull_request_template.md", ".github/PULL_REQUEST_TEMPLATE.md", ".github/PULL_REQUEST_TEMPLATE/fix.md", ".github/ISSUE_TEMPLATE/bug.md", ".github/ISSUE_TEMPLATE/config.yml", ".github/ISSUE_TEMPLATE/form.yml"}
	if got := names(RequestTemplates(GitHub, github)); !slices.Equal(got, github[1:3]) {
		t.Errorf("GitHub's = %q", got)
	}
	if got := names(IssueTemplates(GitHub, github)); !slices.Equal(got, github[3:4]) {
		t.Errorf("GitHub's for issues = %q", got)
	}
	if got := names(RequestTemplates(GitLab, []string{".gitlab/merge_request_templates/a.md", ".gitlab/merge_request_templates/Default.md"})); len(got) != 2 || !strings.HasSuffix(got[0], "Default.md") {
		t.Errorf("GitLab's = %q", got)
	}
	if got := RequestTemplates(Bitbucket, github); got != nil {
		t.Errorf("Bitbucket's = %q", got)
	}
}

func TestBitbucketCloudStanding(t *testing.T) {
	path := "{repository}/pullrequests/7"
	answers := map[string]string{path: cloudPull, "user": `{"uuid":"{me}","nickname":"me"}`, "{repository}": `{"mainbranch":{"name":"main"}}`,
		"user/workspaces/{owner}/permissions/repositories": `{"values":[{"permission":"write"}]}`,
		path + "/mergeability/checks":                      `{"values":[{"type":"git_mergeability_check","blocking":true}]}`}
	stand := func() Standing {
		t.Helper()
		standing, err := NewCLIClient(&scripted{tool: bitbucketCloudTool, answers: answers}).Standing(t.Context(), ChangeRequest{Provider: Bitbucket, Number: 7})
		if err != nil {
			t.Fatal(err)
		}
		return standing
	}
	s := stand()
	if merge, _ := s.Offer(ActionMerge); merge.Blocked != BlockedConflicts || s.Verdict != VerdictApprove || !s.CanDeleteBranch || len(s.Methods) != 2 || s.Methods[0] != MergeSquash {
		t.Errorf("standing = %+v", s)
	}
	answers["user/workspaces/{owner}/permissions/repositories"] = `{"values":[{"permission":"read"}]}`
	if s = stand(); s.Offers == nil {
		t.Fatal("no offers")
	}
	for _, kind := range []ActionKind{ActionMerge, ActionEdit, ActionClose, ActionReviewers} {
		if _, ok := s.Offer(kind); ok {
			t.Errorf("a reader is offered %q", kind)
		}
	}
	answers["user"] = "!Unauthorized (HTTP 401)"
	if s = stand(); s.ReadOnly == "" || len(s.Offers) > 0 {
		t.Errorf("without an account: %+v", s)
	}
}

func TestBitbucketCloudActions(t *testing.T) {
	path := "{repository}/pullrequests/7"
	client := func() (Client, *scripted) {
		server := &scripted{tool: bitbucketCloudTool, answers: map[string]string{path: cloudPull}}
		return NewCLIClient(server), server
	}
	request := ChangeRequest{Provider: Bitbucket, Number: 7}
	for _, test := range []struct {
		action Action
		want   string
	}{
		{Action{Kind: ActionMerge, Method: MergeSquash, Message: "M", ExpectedHead: "abc123ffff", DeleteBranch: true}, "POST " + path + `/merge {"close_source_branch":true,"merge_strategy":"squash","message":"M"`},
		{Action{Kind: ActionClose}, "POST " + path + "/decline"},
		{Action{Kind: ActionDraft}, "PUT " + path + ` {"draft":true,"reviewers":[{"uuid":"{bob}"}],"title":"Old"}`},
	} {
		c, server := client()
		if err := c.Perform(t.Context(), request, test.action); err != nil {
			t.Fatal(err)
		}
		server.wrote(t, test.want)
	}
	for _, action := range []Action{{Kind: ActionMerge, Method: MergeSquash, ExpectedHead: "fff"}, {Kind: ActionMerge, Method: MergeRebase, ExpectedHead: "abc123"}} {
		c, server := client()
		if c.Perform(t.Context(), request, action) == nil || len(server.writes) > 0 {
			t.Errorf("%+v went out: %q", action, server.writes)
		}
	}
	for _, test := range []struct {
		mutation Mutation
		want     string
	}{
		{Mutation{Kind: MutationReply, Body: "b", Discussion: Discussion{ID: "4"}}, "POST " + path + `/comments …"parent":{"id":4}`},
		{Mutation{Kind: MutationResolve, Discussion: Discussion{ID: "4", Resolvable: true}, Resolved: true}, "POST " + path + "/comments/4/resolve"},
		{Mutation{Kind: MutationResolve, Discussion: Discussion{ID: "4", Resolvable: true}}, "DELETE " + path + "/comments/4/resolve"},
		{Mutation{Kind: MutationLineComment, Body: "b", Line: LineTarget{Path: "a.go", NewLine: 5, StartNewLine: 3, HeadSHA: "abc123"}}, "POST " + path + `/comments …"start_to":3,"to":5`},
		{Mutation{Kind: MutationApprove, HeadSHA: "abc123"}, "POST " + path + "/approve"},
		{Mutation{Kind: MutationEdit, Body: "b", Discussion: Discussion{CommentID: "4"}}, "PUT " + path + "/comments/4"},
		{Mutation{Kind: MutationDelete, Discussion: Discussion{CommentID: "4"}}, "DELETE " + path + "/comments/4"},
	} {
		c, server := client()
		if err := c.Mutate(t.Context(), request, test.mutation); err != nil {
			t.Errorf("%s: %v", test.mutation.Kind, err)
			continue
		}
		server.wrote(t, test.want)
	}
}
