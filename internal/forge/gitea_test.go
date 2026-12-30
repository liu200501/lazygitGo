package forge

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// The fixtures follow responses captured from Gitea 28.3.0 and Forgejo 17.0.2,
// trimmed and with the people and hosts renamed.
const giteaUserAda = `{"id":1,"login":"ada","full_name":"Ada Lovelace","avatar_url":"https://git.example.com/avatars/ada"}`
const giteaUserGrace = `{"id":2,"login":"grace","full_name":"","avatar_url":"https://git.example.com/avatars/grace"}`

const giteaRepo = `{"id":71,"full_name":"team/app","html_url":"https://git.example.com/team/app"}`

func giteaPullJSON(number int, title, state string, merged bool, head string) string {
	data, _ := json.Marshal(map[string]any{
		"id": number, "number": number, "title": title, "state": state, "merged": merged, "draft": false,
		"body": "Description with **markdown**.", "mergeable": true,
		"html_url":   "https://git.example.com/team/app/pulls/" + itoa(number),
		"user":       json.RawMessage(giteaUserAda),
		"labels":     []map[string]string{{"name": "bug", "color": "ee0701"}},
		"assignees":  []json.RawMessage{json.RawMessage(giteaUserAda)},
		"head":       map[string]any{"ref": head, "sha": "d21292902a05", "repo": json.RawMessage(giteaRepo)},
		"base":       map[string]any{"ref": "main", "sha": "7602646519841", "repo": json.RawMessage(giteaRepo)},
		"merge_base": "7602646519841", "updated_at": "2026-12-05T09:04:51Z",
		"requested_reviewers": []json.RawMessage{json.RawMessage(giteaUserGrace)},
		"milestone":           map[string]string{"title": "v1"},
	})
	return string(data)
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}

func giteaRunner(responses map[string]string) *bitbucketRunner {
	return &bitbucketRunner{tool: giteaTool, responses: responses}
}

func TestSearchGiteaListsPullRequests(t *testing.T) {
	runner := giteaRunner(map[string]string{
		"{repository}/pulls": "[" + giteaPullJSON(1, "Edit notes", "open", false, "feature/seed") + "]",
	})
	items, err := NewCLIClient(runner).Search(context.Background(), Query{State: FilterOpen, Author: "@ada", OrderBy: SortUpdated, Sort: SortAscending}, 20)
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	got := items[0]
	if got.Provider != Gitea || got.Number != 1 || got.State != StateOpen || got.SourceBranch != "feature/seed" || got.TargetBranch != "main" ||
		got.Author != "ada" || got.URL != "https://git.example.com/team/app/pulls/1" || got.CrossRepo || len(got.Labels) != 1 || got.UpdatedAt.IsZero() {
		t.Fatalf("request = %+v", got)
	}
	call := runner.find(t, "GET", "{repository}/pulls")
	for _, want := range []string{"state=open", "poster=ada", "sort=leastupdate", "limit=20", "page=1"} {
		if !strings.Contains(call.endpoint, want) {
			t.Fatalf("endpoint %q lacks %q", call.endpoint, want)
		}
	}
}

type giteaFailingRunner struct{ err error }

func (r giteaFailingRunner) PullRequestTool(context.Context) (string, error) { return giteaTool, nil }

func (r giteaFailingRunner) RunHostingCommand(context.Context, string, []string) (string, error) {
	return "", r.err
}

func TestSearchGiteaUnknownUserFindsNothing(t *testing.T) {
	unknown := giteaFailingRunner{errors.New("gitea: user does not exist [uid: 0, name: ad] (HTTP 400)")}
	for _, query := range []Query{{Author: "@ad"}, {Text: "notes", Assignee: "@ad"}} {
		items, err := NewCLIClient(unknown).Search(context.Background(), query, 20)
		if err != nil || len(items) != 0 {
			t.Fatalf("query %+v: items = %+v, %v", query, items, err)
		}
	}
	failing := giteaFailingRunner{errors.New("gitea: Internal Server Error (HTTP 500)")}
	if _, err := NewCLIClient(failing).Search(context.Background(), Query{Author: "@ada"}, 20); err == nil {
		t.Fatal("a server error must still fail the search")
	}
}

// giteaPagedRunner serves pulls page by page the way the server does.
type giteaPagedRunner struct {
	pulls []string
	pages []string
}

func (r *giteaPagedRunner) PullRequestTool(context.Context) (string, error) { return giteaTool, nil }

func (r *giteaPagedRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	_, query, _ := strings.Cut(args[len(args)-1], "?")
	values, _ := url.ParseQuery(query)
	page, _ := strconv.Atoi(values.Get("page"))
	limit, _ := strconv.Atoi(values.Get("limit"))
	r.pages = append(r.pages, values.Get("page"))
	from, to := min((page-1)*limit, len(r.pulls)), min(page*limit, len(r.pulls))
	return "[" + strings.Join(r.pulls[from:to], ",") + "]", nil
}

func TestSearchGiteaPagesAndFiltersOnTheClient(t *testing.T) {
	// 300 closed requests, one in three merged: 100 merged in all.
	runner := &giteaPagedRunner{}
	for i := 1; i <= 300; i++ {
		runner.pulls = append(runner.pulls, giteaPullJSON(i, "PR", "closed", i%3 == 0, "topic"))
	}
	items, err := NewCLIClient(runner).Search(context.Background(), Query{State: FilterMerged, Page: 1}, 60)
	if err != nil {
		t.Fatal(err)
	}
	// A merged page is filled from as many server pages as it takes.
	if len(items) != 60 || items[0].Number != 3 || items[59].Number != 180 {
		t.Fatalf("page 1 = %d items, %d..%d", len(items), items[0].Number, items[len(items)-1].Number)
	}
	items, _ = NewCLIClient(runner).Search(context.Background(), Query{State: FilterMerged, Page: 2}, 60)
	if len(items) != 40 || items[0].Number != 183 || items[39].Number != 300 {
		t.Fatalf("page 2 = %d items", len(items))
	}
	items, _ = NewCLIClient(runner).Search(context.Background(), Query{State: FilterMerged, Page: 3}, 60)
	if len(items) != 0 {
		t.Fatalf("page 3 = %d items", len(items))
	}

	// Without client-side filters a listing page reads only its own server pages.
	runner.pages = nil
	items, _ = NewCLIClient(runner).Search(context.Background(), Query{State: FilterAll, Page: 2}, 100)
	if len(items) != 100 || items[0].Number != 101 || strings.Join(runner.pages, ",") != "3,4" {
		t.Fatalf("unfiltered page 2 = %d items from pages %v", len(items), runner.pages)
	}

	filtered := giteaRunner(map[string]string{"{repository}/pulls": "[" + giteaPullJSON(1, "A", "open", false, "one") + "," + giteaPullJSON(2, "WIP: B", "open", false, "two") + "]"})
	items, _ = NewCLIClient(filtered).Search(context.Background(), Query{SourceBranch: "two", Draft: DraftOnly, Reviewer: "grace"}, 20)
	if len(items) != 1 || items[0].Number != 2 || !items[0].Draft {
		t.Fatalf("filtered = %+v", items)
	}
	items, _ = NewCLIClient(runner).Search(context.Background(), Query{Reviewer: "nobody"}, 20)
	if len(items) != 0 {
		t.Fatalf("reviewer filter = %+v", items)
	}
}

func TestSearchGiteaUsesIssueSearchForText(t *testing.T) {
	inZone(t, 0)
	runner := giteaRunner(map[string]string{
		"{repository}/issues":  `[{"number":7,"pull_request":{"merged":false},"labels":[{"name":"bug"}]},{"number":8,"pull_request":null,"labels":[{"name":"bug"}]}]`,
		"{repository}/pulls/7": giteaPullJSON(7, "Edit notes", "open", false, "feature/seed"),
	})
	items, err := NewCLIClient(runner).Search(context.Background(), Query{Text: "notes", Assignee: "ada", Label: "bug", UpdatedAfter: "2026-12-01"}, 20)
	if err != nil || len(items) != 1 || items[0].Number != 7 || items[0].SourceBranch != "feature/seed" {
		t.Fatalf("items = %+v, %v", items, err)
	}
	call := runner.find(t, "GET", "{repository}/issues")
	for _, want := range []string{"type=pulls", "q=notes", "assigned_by=ada", "labels=bug", "since=2026-12-01T00%3A00%3A00Z"} {
		if !strings.Contains(call.endpoint, want) {
			t.Fatalf("endpoint %q lacks %q", call.endpoint, want)
		}
	}
}

func TestGiteaCrossRepositoryRequest(t *testing.T) {
	var pull giteaPull
	if err := json.Unmarshal([]byte(giteaPullJSON(3, "Fork", "open", false, "topic")), &pull); err != nil {
		t.Fatal(err)
	}
	pull.Head.Repo.FullName, pull.Head.Repo.HTMLURL = "grace/app", "https://git.example.com/grace/app"
	if got := pull.changeRequest(); !got.CrossRepo || got.SourceRepoURL != "https://git.example.com/grace/app" {
		t.Fatalf("fork = %+v", got)
	}
	pull.Head.Repo = nil
	if got := pull.changeRequest(); !got.CrossRepo || got.SourceRepoURL != "" {
		t.Fatalf("deleted fork = %+v", got)
	}
}

const giteaDiff = `diff --git a/docs/new.md b/docs/new.md
new file mode 100644
index 0000000..e65f941
--- /dev/null
+++ b/docs/new.md
@@ -0,0 +1 @@
+# New
diff --git a/notes.txt b/notes.txt
index c4352f8..bd926e8 100644
--- a/notes.txt
+++ b/notes.txt
@@ -2,14 +2,13 @@ line 1
 line 2
 line 3
 line 4
-line 5
+line five
 line 6
`

func giteaDetailRunner(version string) *bitbucketRunner {
	base := "{repository}/pulls/1"
	return giteaRunner(map[string]string{
		base:                             giteaPullJSON(1, "Edit notes", "open", false, "feature/seed"),
		base + "/files":                  `[{"filename":"docs/new.md","status":"added","additions":1,"deletions":0},{"filename":"notes.txt","status":"changed","additions":2,"deletions":2}]`,
		base + ".diff":                   giteaDiff,
		base + "/commits":                `[{"sha":"e3a1","commit":{"message":"Tidy notes","author":{"name":"Ada L","date":"2026-12-05T09:05:49Z"}},"author":null},{"sha":"d21292902a05","commit":{"message":"Edit notes\n\nLonger body.","author":{"name":"Ada L","date":"2026-12-05T09:04:49Z"}},"author":` + giteaUserAda + `}]`,
		"{repository}/issues/1/comments": `[{"id":1049,"body":"General comment.","user":` + giteaUserAda + `,"created_at":"2026-12-05T09:04:50Z"}]`,
		base + "/reviews":                `[{"id":22,"state":"COMMENT","body":"","comments_count":3,"user":` + giteaUserGrace + `,"submitted_at":"2026-12-05T09:04:50Z"},{"id":23,"state":"APPROVED","body":"Looks good.","comments_count":0,"user":` + giteaUserGrace + `,"submitted_at":"2026-12-05T09:05:00Z"},{"id":24,"state":"REQUEST_REVIEW","body":"","comments_count":0,"user":` + giteaUserAda + `}]`,
		base + "/reviews/22/comments":    `[{"id":1051,"body":"Old-side comment.","path":"notes.txt","position":0,"original_position":12,"user":` + giteaUserGrace + `,"created_at":"2026-12-05T09:04:50Z"},{"id":1050,"body":"New-side comment.","path":"notes.txt","position":5,"original_position":0,"resolver":` + giteaUserGrace + `,"user":` + giteaUserGrace + `,"created_at":"2026-12-05T09:04:50Z","updated_at":"2026-12-05T09:06:00Z"},{"id":1053,"body":"A reply.","path":"notes.txt","position":5,"original_position":0,"user":` + giteaUserAda + `,"created_at":"2026-12-05T09:04:51Z"}]`,
		"{repository}/commits/d21292902a05/status": `{"state":"success","statuses":[{"context":"ci/build","status":"success","target_url":"https://git.example.com/ci/1","description":"Build passed"},{"context":"ci/lint","status":"pending","target_url":"javascript:alert(1)"}]}`,
		"version": `{"version":"` + version + `"}`,
	})
}

func TestGetGiteaDetail(t *testing.T) {
	runner := giteaDetailRunner("28.3.0")
	detail, err := NewCLIClient(runner).Get(context.Background(), ChangeRequest{Provider: Gitea, Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description == "" || detail.MergeStatus != "Mergeable" || detail.BaseSHA != "7602646519841" || detail.HeadSHA != "d21292902a05" {
		t.Fatalf("detail = %+v", detail)
	}
	if len(detail.Files) != 2 || detail.Files[0].Status != "Added" || detail.Files[1].Status != "Modified" ||
		!strings.HasPrefix(detail.Files[1].Patch, "@@ -2,14") || detail.Files[1].Truncated {
		t.Fatalf("files = %+v", detail.Files)
	}
	// Gitea answers newest first; the detail reads oldest first.
	if len(detail.Commits) != 2 || detail.Commits[0].Title != "Edit notes" || detail.Commits[0].Author != "ada" ||
		detail.Commits[1].Title != "Tidy notes" || detail.Commits[1].Author != "Ada L" {
		t.Fatalf("commits = %+v", detail.Commits)
	}
	var general, reviews, code []Discussion
	for _, discussion := range detail.Discussions {
		switch discussion.Kind {
		case DiscussionGeneral:
			general = append(general, discussion)
		case DiscussionReview:
			reviews = append(reviews, discussion)
		case DiscussionCode:
			code = append(code, discussion)
		}
	}
	if len(general) != 1 || general[0].Body != "General comment." {
		t.Fatalf("general = %+v", general)
	}
	// The body-less comment review and the review request are not listed.
	if len(reviews) != 1 || reviews[0].State != "Approved" || reviews[0].Body != "Looks good." {
		t.Fatalf("reviews = %+v", reviews)
	}
	if len(code) != 2 {
		t.Fatalf("code = %+v", code)
	}
	newSide, oldSide := code[0], code[1]
	if newSide.Line != 5 {
		newSide, oldSide = oldSide, newSide
	}
	if newSide.ID != "1050" || newSide.ReplyID != "1050" || newSide.Path != "notes.txt" || newSide.OldSide || !newSide.Resolved ||
		newSide.ResolvedBy != "grace" || !newSide.Resolvable || len(newSide.Replies) != 1 || newSide.Replies[0].Body != "A reply." {
		t.Fatalf("new side = %+v", newSide)
	}
	if oldSide.ID != "1051" || oldSide.Line != 12 || !oldSide.OldSide || oldSide.Resolved || len(oldSide.Replies) != 0 {
		t.Fatalf("old side = %+v", oldSide)
	}
	side := detail.Side
	if len(side.Reviewers) != 1 || side.Reviewers[0].Username != "grace" || !side.Reviewers[0].Approved || side.Reviewers[0].Name != "grace" ||
		len(side.Assignees) != 1 || side.Milestone != "v1" || side.Labels["bug"].Color != "#ee0701" || len(side.Participants) != 2 || side.ApprovalsLeft != -1 {
		t.Fatalf("side = %+v", side)
	}
	if len(detail.Checks) != 2 || detail.Checks[0].Conclusion != "success" || detail.Checks[0].URL != "https://git.example.com/ci/1" ||
		detail.Checks[1].Status != "in_progress" || detail.Checks[1].URL != "" {
		t.Fatalf("checks = %+v", detail.Checks)
	}
	comments := 0
	for _, call := range runner.calls {
		if call.method != "GET" {
			t.Fatalf("detail wrote: %+v", call)
		}
		if strings.HasPrefix(call.endpoint, "{repository}/issues/1/comments") {
			comments++
			// The server ignores paging here and always answers with every comment.
			if strings.Contains(call.endpoint, "page=") {
				t.Fatalf("comments read with paging: %s", call.endpoint)
			}
		}
	}
	if comments != 1 {
		t.Fatalf("comments read %d times", comments)
	}
}

func TestGetForgejoDetailCannotResolve(t *testing.T) {
	detail, err := NewCLIClient(giteaDetailRunner("17.0.2+gitea-1.22.0")).Get(context.Background(), ChangeRequest{Provider: Gitea, Number: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, discussion := range detail.Discussions {
		if discussion.Resolvable {
			t.Fatalf("Forgejo conversation is resolvable: %+v", discussion)
		}
	}
}

func TestGiteaFacets(t *testing.T) {
	runner := giteaRunner(map[string]string{
		"{repository}/assignees": "[" + giteaUserGrace + "," + giteaUserAda + "]",
		"{repository}/labels":    `[{"name":"bug"},{"name":"docs"},{"name":"bug"}]`,
		"user":                   giteaUserAda,
	})
	facets, err := NewCLIClient(runner).Facets(context.Background())
	if err != nil || strings.Join(facets.People, ",") != "ada,grace" || strings.Join(facets.Labels, ",") != "bug,docs" || facets.Viewer != "ada" {
		t.Fatalf("facets = %+v, %v", facets, err)
	}
}

func TestGiteaMutations(t *testing.T) {
	request := ChangeRequest{Provider: Gitea, Number: 4}
	code := Discussion{ID: "1050", Kind: DiscussionCode, Path: "notes.txt", Line: 12, OldSide: true, Resolvable: true}
	tests := []struct {
		name     string
		mutation Mutation
		endpoint string
		body     string
	}{
		{"comment", Mutation{Kind: MutationComment, Body: " Hello "}, "{repository}/issues/4/comments", `{"body":"Hello"}`},
		{"reply to a general comment", Mutation{Kind: MutationReply, Body: "Yes", Discussion: Discussion{ID: "9", Kind: DiscussionGeneral}},
			"{repository}/issues/4/comments", `{"body":"Yes"}`},
		{"reply to a code conversation", Mutation{Kind: MutationReply, Body: "Yes", Discussion: code, HeadSHA: "abc"},
			"{repository}/pulls/4/reviews", `{"event":"COMMENT","body":"","commit_id":"abc","comments":[{"path":"notes.txt","body":"Yes","old_position":12}]}`},
		{"line comment", Mutation{Kind: MutationLineComment, Body: "Why?", Line: LineTarget{Path: "notes.txt", NewLine: 5, HeadSHA: "abc"}},
			"{repository}/pulls/4/reviews", `{"event":"COMMENT","body":"","commit_id":"abc","comments":[{"path":"notes.txt","body":"Why?","new_position":5}]}`},
		{"approve", Mutation{Kind: MutationApprove, HeadSHA: "abc"}, "{repository}/pulls/4/reviews", `{"event":"APPROVED","body":"","commit_id":"abc"}`},
		{"resolve", Mutation{Kind: MutationResolve, Discussion: code, Resolved: true}, "{repository}/pulls/comments/1050/resolve", ``},
		{"unresolve", Mutation{Kind: MutationResolve, Discussion: code}, "{repository}/pulls/comments/1050/unresolve", ``},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := giteaRunner(map[string]string{"POST " + test.endpoint: `{}`})
			if err := NewCLIClient(runner).Mutate(context.Background(), request, test.mutation); err != nil {
				t.Fatal(err)
			}
			if call := runner.find(t, "POST", test.endpoint); call.body != test.body {
				t.Fatalf("body = %s", call.body)
			}
		})
	}
	for _, mutation := range []Mutation{
		{Kind: MutationResolve, Discussion: Discussion{ID: "1", Kind: DiscussionCode}},
		{Kind: MutationReply, Body: "x", Discussion: Discussion{ID: "1", Kind: DiscussionCode}},
		{Kind: MutationLineComment, Body: "x", Line: LineTarget{Path: "a.go"}},
	} {
		if err := NewCLIClient(giteaRunner(nil)).Mutate(context.Background(), request, mutation); err == nil {
			t.Fatalf("%+v was accepted", mutation)
		}
	}
	if err := NewCLIClient(giteaRunner(nil)).Mutate(context.Background(), ChangeRequest{Provider: GitHub, Number: 4}, Mutation{Kind: MutationComment, Body: "x"}); err == nil {
		t.Fatal("a GitHub request was sent to Gitea")
	}
}

func TestGiteaSidebarSkipsTheAuthorAsReviewer(t *testing.T) {
	var pull giteaPull
	if err := json.Unmarshal([]byte(giteaPullJSON(1, "Edit notes", "open", false, "feature/seed")), &pull); err != nil {
		t.Fatal(err)
	}
	pull.RequestedReviewers = append(pull.RequestedReviewers, pull.User)
	side := giteaSidebar(pull, []giteaReview{{State: "COMMENT", User: pull.User}}, nil, nil)
	if len(side.Reviewers) != 1 || side.Reviewers[0].Username != "grace" {
		t.Fatalf("reviewers = %+v", side.Reviewers)
	}
}

func TestGiteaNamesADeletedSourceBranch(t *testing.T) {
	var pull giteaPull
	if err := json.Unmarshal([]byte(`{"number":9,"state":"closed","merged":true,"head":{"label":"topic/a","ref":"refs/pull/9/head"},"base":{"label":"main","ref":"main"}}`), &pull); err != nil {
		t.Fatal(err)
	}
	if got := pull.changeRequest(); got.SourceBranch != "topic/a" || got.TargetBranch != "main" {
		t.Fatalf("branches = %q into %q", got.SourceBranch, got.TargetBranch)
	}
}
