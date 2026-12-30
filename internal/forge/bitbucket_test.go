package forge

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

// bitbucketRunner answers the built-in Bitbucket client's api requests by
// endpoint and records every request with its method and body.
type bitbucketRunner struct {
	tool      string
	responses map[string]string
	calls     []bitbucketCall
}

type bitbucketCall struct {
	method, endpoint, body string
}

func (r *bitbucketRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *bitbucketRunner) RunHostingCommand(_ context.Context, tool string, args []string) (string, error) {
	if tool != r.tool || len(args) == 0 || args[0] != "api" {
		return "", errors.New("unexpected command")
	}
	call := bitbucketCall{method: "GET"}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--method":
			call.method = args[i+1]
			i++
		case "--body":
			call.body = args[i+1]
			if call.method == "GET" {
				call.method = "POST"
			}
			i++
		default:
			call.endpoint = args[i]
		}
	}
	r.calls = append(r.calls, call)
	path, _, _ := strings.Cut(call.endpoint, "?")
	if response, ok := r.responses[call.method+" "+path]; ok {
		return response, nil
	}
	if response, ok := r.responses[path]; ok && call.method == "GET" {
		return response, nil
	}
	return "", errors.New("bitbucket: Not Found (HTTP 404)")
}

func (r *bitbucketRunner) find(t *testing.T, method, path string) bitbucketCall {
	t.Helper()
	for _, call := range r.calls {
		if p, _, _ := strings.Cut(call.endpoint, "?"); call.method == method && p == path {
			return call
		}
	}
	t.Fatalf("no %s %s in %+v", method, path, r.calls)
	return bitbucketCall{}
}

// The Cloud fixtures follow responses captured from api.bitbucket.org, with
// the people renamed.
const cloudUser = `{"display_name":"Ada Lovelace","nickname":"ada","links":{"avatar":{"href":"https://avatar.example/ada.png"}}}`

const cloudListing = `{"pagelen":50,"page":1,"values":[{
  "id":615,"title":"Disable Renovate","state":"MERGED","draft":false,
  "author":` + cloudUser + `,
  "source":{"branch":{"name":"feature/renovate"},"commit":{"hash":"13fada9ab078"},
    "repository":{"full_name":"team/app","links":{"html":{"href":"https://bitbucket.org/team/app"}}}},
  "destination":{"branch":{"name":"master"},"commit":{"hash":"9c5c85803bfb"},
    "repository":{"full_name":"team/app","links":{"html":{"href":"https://bitbucket.org/team/app"}}}},
  "updated_on":"2026-11-24T01:28:06.035432+00:00",
  "links":{"html":{"href":"https://bitbucket.org/team/app/pull-requests/615"}},
  "participants":[{"user":` + cloudUser + `,"role":"PARTICIPANT","approved":true,"state":"approved"}]
},{
  "id":616,"title":"From a fork","state":"OPEN","draft":true,
  "author":` + cloudUser + `,
  "source":{"branch":{"name":"fix"},"repository":{"full_name":"ada/app-fork","links":{"html":{"href":"https://bitbucket.org/ada/app-fork"}}}},
  "destination":{"branch":{"name":"master"},"repository":{"full_name":"team/app","links":{"html":{"href":"https://bitbucket.org/team/app"}}}},
  "updated_on":"2026-11-25T00:00:00+00:00",
  "links":{"html":{"href":"https://bitbucket.org/team/app/pull-requests/616"}},
  "participants":[{"user":` + cloudUser + `,"role":"REVIEWER","approved":false,"state":"changes_requested"}]
}]}`

func TestBitbucketCloudSearchMapsListingAndFilters(t *testing.T) {
	inZone(t, 0)
	runner := &bitbucketRunner{tool: bitbucketCloudTool, responses: map[string]string{"{repository}/pullrequests": cloudListing}}
	items, err := NewCLIClient(runner).Search(context.Background(), Query{
		State: FilterClosed, Text: `say "hi"`, Author: "ada", SourceBranch: "fix", UpdatedAfter: "2026-11-01", Draft: DraftExclude, OrderBy: SortCreated, Sort: SortAscending,
	}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	merged := items[0]
	if merged.Provider != Bitbucket || merged.Number != 615 || merged.State != StateMerged || merged.Author != "ada" ||
		merged.SourceBranch != "feature/renovate" || merged.TargetBranch != "master" || merged.CrossRepo ||
		merged.URL != "https://bitbucket.org/team/app/pull-requests/615" || merged.ReviewDecision != "Approved" || merged.UpdatedAt.IsZero() {
		t.Fatalf("merged = %+v", merged)
	}
	fork := items[1]
	if !fork.Draft || !fork.CrossRepo || fork.SourceRepoURL != "https://bitbucket.org/ada/app-fork" || fork.ReviewDecision != "Changes requested" {
		t.Fatalf("fork = %+v", fork)
	}
	_, rawQuery, _ := strings.Cut(runner.calls[0].endpoint, "?")
	values, _ := url.ParseQuery(rawQuery)
	if got := values["state"]; len(got) != 2 || got[0] != "DECLINED" || got[1] != "SUPERSEDED" {
		t.Fatalf("state = %q", got)
	}
	wantQ := `(title ~ "say \"hi\"" OR description ~ "say \"hi\"") AND author.nickname = "ada" AND source.branch.name = "fix" AND updated_on >= 2026-11-01T00:00:00+00:00 AND draft = false`
	if values.Get("q") != wantQ || values.Get("sort") != "created_on" || values.Get("pagelen") != "50" || values.Get("page") != "1" ||
		values.Get("fields") != "+values.participants" {
		t.Fatalf("query = %v", values)
	}
}

func TestBitbucketCloudSearchSpansPagesForLargeLimits(t *testing.T) {
	runner := &bitbucketRunner{tool: bitbucketCloudTool, responses: map[string]string{
		"{repository}/pullrequests": strings.Replace(cloudListing, `"page":1`, `"page":1,"next":"https://api.bitbucket.org/2.0/x"`, 1),
	}}
	if _, err := NewCLIClient(runner).Search(context.Background(), Query{Page: 2}, 100); err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, call := range runner.calls {
		_, rawQuery, _ := strings.Cut(call.endpoint, "?")
		values, _ := url.ParseQuery(rawQuery)
		pages = append(pages, values.Get("page")+"/"+values.Get("pagelen"))
	}
	if strings.Join(pages, ",") != "3/50,4/50" {
		t.Fatalf("pages = %v", pages)
	}
}

const cloudDiff = `diff --git a/renovate.json b/renovate.json
index b0e7fee..f702665 100644
--- a/renovate.json
+++ b/renovate.json
@@ -1,3 +1,2 @@
 {
-  "extends": []
+  "enabled": false
diff --git a/old.txt b/old.txt
deleted file mode 100644
--- a/old.txt
+++ /dev/null
@@ -1 +0,0 @@
-gone
`

func TestBitbucketCloudDetail(t *testing.T) {
	base := "{repository}/pullrequests/557"
	runner := &bitbucketRunner{tool: bitbucketCloudTool, responses: map[string]string{
		base: `{"id":557,"title":"T","state":"OPEN","description":"Body",
		  "author":` + cloudUser + `,
		  "source":{"branch":{"name":"f"},"commit":{"hash":"13fada9ab078"}},
		  "destination":{"branch":{"name":"master"},"commit":{"hash":"9c5c85803bfb"}},
		  "reviewers":[{"display_name":"Grace Hopper","nickname":"grace","links":{"avatar":{"href":"https://avatar.example/g.png"}}}],
		  "participants":[{"user":{"display_name":"Grace Hopper","nickname":"grace"},"role":"REVIEWER","approved":true,"state":"approved"},
		                  {"user":` + cloudUser + `,"role":"PARTICIPANT","approved":false,"state":null}]}`,
		base + "/diffstat": `{"values":[
		  {"status":"modified","lines_added":1,"lines_removed":1,"old":{"path":"renovate.json"},"new":{"path":"renovate.json"}},
		  {"status":"removed","lines_added":0,"lines_removed":1,"old":{"path":"old.txt"},"new":null}]}`,
		base + "/diff": cloudDiff,
		base + "/commits": `{"values":[{"hash":"5ca91b2e5e58","date":"2026-11-24T01:26:16+00:00","message":"Disable\n\nbody",
		  "author":{"raw":"Ada Lovelace <ada@example.com>","user":` + cloudUser + `}}]}`,
		base + "/comments": `{"values":[
		  {"id":1,"created_on":"2026-11-24T01:00:00+00:00","content":{"raw":"Looks good"},"user":` + cloudUser + `,"deleted":false,"pending":false,"parent":null,"inline":null,"resolution":null},
		  {"id":2,"created_on":"2026-11-24T02:00:00+00:00","content":{"raw":"Why?"},"user":` + cloudUser + `,"parent":null,
		   "inline":{"from":null,"to":18,"path":"renovate.json"},"resolution":{"user":` + cloudUser + `,"created_on":"2026-11-24T04:00:00+00:00"}},
		  {"id":3,"created_on":"2026-11-24T03:00:00+00:00","content":{"raw":"Because"},"user":` + cloudUser + `,"parent":{"id":2},
		   "inline":{"from":null,"to":18,"path":"renovate.json"}},
		  {"id":4,"created_on":"2026-11-24T03:30:00+00:00","content":{"raw":"Old line"},"user":` + cloudUser + `,"parent":null,
		   "inline":{"from":104,"to":null,"path":"old.txt"}},
		  {"id":5,"created_on":"2026-11-24T03:40:00+00:00","content":{"raw":""},"user":` + cloudUser + `,"deleted":true},
		  {"id":6,"created_on":"2026-11-24T03:50:00+00:00","content":{"raw":"draft"},"user":` + cloudUser + `,"pending":true}]}`,
		base + "/statuses": `{"values":[{"state":"SUCCESSFUL","key":"default","name":"Pipeline - default","url":"https://bitbucket.org/team/app/pipelines/results/1","description":""},
		  {"state":"INPROGRESS","key":"lint","name":"","url":"","description":"running"}]}`,
	}}
	detail, err := NewCLIClient(runner).Get(context.Background(), ChangeRequest{Provider: Bitbucket, Number: 557})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description != "Body" || detail.HeadSHA != "13fada9ab078" || detail.BaseSHA != "9c5c85803bfb" || detail.MergeStatus != "Approved" {
		t.Fatalf("detail = %+v", detail)
	}
	if len(detail.Files) != 2 || detail.Files[0].Status != "Modified" || !strings.HasPrefix(detail.Files[0].Patch, "@@ -1,3 +1,2 @@") ||
		detail.Files[1].Status != "Deleted" || detail.Files[1].Path != "old.txt" || detail.Files[1].Patch != "@@ -1 +0,0 @@\n-gone" {
		t.Fatalf("files = %+v", detail.Files)
	}
	if len(detail.Commits) != 1 || detail.Commits[0].Title != "Disable" || detail.Commits[0].Author != "ada" {
		t.Fatalf("commits = %+v", detail.Commits)
	}
	if len(detail.Side.Reviewers) != 1 || detail.Side.Reviewers[0].Username != "grace" || !detail.Side.Reviewers[0].Approved {
		t.Fatalf("reviewers = %+v", detail.Side.Reviewers)
	}
	if len(detail.Discussions) != 3 {
		t.Fatalf("discussions = %+v", detail.Discussions)
	}
	general, inline, old := detail.Discussions[0], detail.Discussions[1], detail.Discussions[2]
	if general.Body != "Looks good" || general.Path != "" || general.ReplyID != "1" {
		t.Fatalf("general = %+v", general)
	}
	if inline.Path != "renovate.json" || inline.Line != 18 || inline.OldSide || !inline.Resolved || inline.ResolvedBy != "ada" ||
		len(inline.Replies) != 1 || inline.Replies[0].Body != "Because" || !inline.Resolvable {
		t.Fatalf("inline = %+v", inline)
	}
	if old.Line != 104 || !old.OldSide {
		t.Fatalf("old-side = %+v", old)
	}
	if len(detail.Checks) != 2 || detail.Checks[0].Conclusion != "success" || detail.Checks[1].Status != "in_progress" || detail.Checks[1].Name != "lint" {
		t.Fatalf("checks = %+v", detail.Checks)
	}
}

func TestBitbucketRefusesOtherProvidersRequests(t *testing.T) {
	runner := &bitbucketRunner{tool: bitbucketCloudTool}
	if err := NewCLIClient(runner).Mutate(context.Background(), ChangeRequest{Provider: GitHub, Number: 1}, Mutation{Kind: MutationApprove}); err == nil {
		t.Fatal("a GitHub request was sent to Bitbucket")
	}
	if len(runner.calls) != 0 {
		t.Fatalf("calls = %+v", runner.calls)
	}
}

// The Data Center fixtures follow the documented REST 1.0 shapes.
const serverUser = `{"name":"jdoe","slug":"jdoe","displayName":"Jane Doe","avatarUrl":"/users/jdoe/avatar.png?s=64"}`

const serverPull = `{"id":12,"version":3,"title":"Add feature","description":"Desc","state":"OPEN","draft":false,
  "updatedDate":1764000000000,
  "fromRef":{"id":"refs/heads/feature","displayId":"feature","latestCommit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "repository":{"slug":"app","project":{"key":"PRJ"},"links":{"self":[{"href":"https://git.example.com/bb/projects/PRJ/repos/app/browse"}]}}},
  "toRef":{"id":"refs/heads/main","displayId":"main","latestCommit":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    "repository":{"slug":"app","project":{"key":"PRJ"}}},
  "author":{"user":` + serverUser + `,"role":"AUTHOR","approved":false,"status":"UNAPPROVED"},
  "reviewers":[{"user":{"name":"rev","displayName":"Rev"},"role":"REVIEWER","approved":false,"status":"NEEDS_WORK"}],
  "participants":[],
  "links":{"self":[{"href":"https://git.example.com/bb/projects/PRJ/repos/app/pull-requests/12"}]}}`

func TestBitbucketServerSearch(t *testing.T) {
	runner := &bitbucketRunner{tool: bitbucketServerTool, responses: map[string]string{
		"{repository}/pull-requests": `{"size":1,"limit":50,"isLastPage":true,"start":50,"values":[` + serverPull + `]}`,
	}}
	items, err := NewCLIClient(runner).Search(context.Background(), Query{
		State: FilterOpen, Text: "feature", Author: "jdoe", Reviewer: "rev", TargetBranch: "main", Page: 2,
	}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	item := items[0]
	if item.Provider != Bitbucket || item.Number != 12 || item.State != StateOpen || item.Author != "jdoe" ||
		item.AuthorAvatar != "https://git.example.com/bb/users/jdoe/avatar.png?s=64" ||
		item.SourceBranch != "feature" || item.TargetBranch != "main" || item.CrossRepo ||
		item.ReviewDecision != "Changes requested" || item.UpdatedAt.IsZero() {
		t.Fatalf("item = %+v", item)
	}
	_, rawQuery, _ := strings.Cut(runner.calls[0].endpoint, "?")
	values, _ := url.ParseQuery(rawQuery)
	if values.Get("state") != "OPEN" || values.Get("filterText") != "feature" || values.Get("at") != "refs/heads/main" ||
		values.Get("direction") != "INCOMING" || values.Get("role.1") != "AUTHOR" || values.Get("username.1") != "jdoe" ||
		values.Get("role.2") != "REVIEWER" || values.Get("username.2") != "rev" || values.Get("start") != "50" || values.Get("limit") != "50" {
		t.Fatalf("query = %v", values)
	}
}

func TestBitbucketServerSearchFiltersDatesLocally(t *testing.T) {
	inZone(t, 0)
	runner := &bitbucketRunner{tool: bitbucketServerTool, responses: map[string]string{
		"{repository}/pull-requests": `{"values":[` + serverPull + `]}`,
	}}
	// updatedDate 1764000000000 is 2025-11-24.
	items, err := NewCLIClient(runner).Search(context.Background(), Query{UpdatedAfter: "2025-11-25"}, 50)
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	items, err = NewCLIClient(runner).Search(context.Background(), Query{UpdatedBefore: "2025-11-24"}, 50)
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
}

func TestBitbucketServerDetail(t *testing.T) {
	base := "{repository}/pull-requests/12"
	runner := &bitbucketRunner{tool: bitbucketServerTool, responses: map[string]string{
		base:            serverPull,
		base + "/merge": `{"canMerge":false,"conflicted":true,"outcome":"CONFLICTED"}`,
		base + "/changes": `{"values":[
		  {"type":"MODIFY","path":{"toString":"src/a.go"}},
		  {"type":"MOVE","path":{"toString":"src/new.go"},"srcPath":{"toString":"src/old.go"}}]}`,
		base + ".diff":    "diff --git src://src/a.go dst://src/a.go\n--- src://src/a.go\n+++ dst://src/a.go\n@@ -1,2 +1,2 @@\n-x\n+y\n z\n",
		base + "/commits": `{"values":[{"id":"cccc","message":"Do it\nmore","author":{"name":"jdoe","displayName":"Jane"},"authorTimestamp":1764000000000}]}`,
		base + "/activities": `{"isLastPage":true,"values":[
		  {"action":"COMMENTED","createdDate":1764000300000,"user":` + serverUser + `,
		   "comment":{"id":20,"version":0,"text":"reply","author":` + serverUser + `,"createdDate":1764000300000,"comments":[]}},
		  {"action":"COMMENTED","createdDate":1764000200000,"user":` + serverUser + `,
		   "comment":{"id":10,"version":2,"text":"Please rename","author":` + serverUser + `,"createdDate":1764000100000,"threadResolved":true,
		     "threadResolver":{"name":"rev"},"comments":[{"id":20,"text":"reply","author":` + serverUser + `,"createdDate":1764000300000,"comments":[]}]},
		   "commentAnchor":{"path":"src/a.go","line":1,"lineType":"REMOVED","fileType":"FROM"}},
		  {"action":"APPROVED","createdDate":1764000400000,"user":{"name":"rev"}},
		  {"action":"RESCOPED","createdDate":1764000500000,"user":{"name":"rev"}}]}`,
		"rest/build-status/1.0/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": `{"values":[{"state":"FAILED","key":"ci","name":"CI","url":"https://ci.example/1","description":"broken"}]}`,
	}}
	detail, err := NewCLIClient(runner).Get(context.Background(), ChangeRequest{Provider: Bitbucket, Number: 12})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Description != "Desc" || detail.MergeStatus != "Conflict" || detail.HeadSHA != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("detail = %+v", detail)
	}
	if len(detail.Files) != 2 || detail.Files[0].Additions != 1 || detail.Files[0].Deletions != 1 || detail.Files[0].Truncated ||
		detail.Files[1].Status != "Renamed" || detail.Files[1].PreviousPath != "src/old.go" || detail.Files[1].Truncated {
		t.Fatalf("files = %+v", detail.Files)
	}
	if len(detail.Commits) != 1 || detail.Commits[0].Title != "Do it" || detail.Commits[0].Author != "jdoe" {
		t.Fatalf("commits = %+v", detail.Commits)
	}
	if len(detail.Discussions) != 2 {
		t.Fatalf("discussions = %+v", detail.Discussions)
	}
	thread, approval := detail.Discussions[0], detail.Discussions[1]
	if thread.ID != "10" || thread.Path != "src/a.go" || thread.Line != 1 || !thread.OldSide || !thread.Resolved ||
		thread.ResolvedBy != "rev" || len(thread.Replies) != 1 || thread.Replies[0].ID != "20" ||
		thread.AuthorAvatar != "https://git.example.com/bb/users/jdoe/avatar.png?s=64" {
		t.Fatalf("thread = %+v", thread)
	}
	if !approval.System || approval.Body != "approved" || approval.Author != "rev" {
		t.Fatalf("approval = %+v", approval)
	}
	if len(detail.Checks) != 1 || detail.Checks[0].Conclusion != "failure" || detail.Checks[0].Summary != "broken" {
		t.Fatalf("checks = %+v", detail.Checks)
	}
	if len(detail.Side.Reviewers) != 1 || detail.Side.Reviewers[0].Approved {
		t.Fatalf("reviewers = %+v", detail.Side.Reviewers)
	}
}

func TestBitbucketFacetsHaveNoLabels(t *testing.T) {
	runner := &bitbucketRunner{tool: bitbucketCloudTool, responses: map[string]string{
		"workspaces/{owner}/members": `{"values":[{"user":{"nickname":"zed"}},{"user":{"nickname":"ada"}},{"user":{"nickname":"ada"}}]}`,
	}}
	facets, err := NewCLIClient(runner).Facets(context.Background())
	if err != nil || strings.Join(facets.People, ",") != "ada,zed" || len(facets.Labels) != 0 {
		t.Fatalf("facets = %+v, %v", facets, err)
	}
}

func TestSplitUnifiedDiffKeepsHunkLinesThatLookLikeHeaders(t *testing.T) {
	diff := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n--- not a header\n+++ also not\n"
	if got := splitUnifiedDiff(diff)["x"]; got != "@@ -1,2 +1,2 @@\n--- not a header\n+++ also not" {
		t.Fatalf("patch = %q", got)
	}
}

func sameJSON(got, want string) bool {
	if got == "" || want == "" {
		return got == want
	}
	var a, b any
	return json.Unmarshal([]byte(got), &a) == nil && json.Unmarshal([]byte(want), &b) == nil && jsonEqual(a, b)
}

func jsonEqual(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

type bitbucketPagesRunner struct{ asked []string }

func (*bitbucketPagesRunner) PullRequestTool(context.Context) (string, error) {
	return bitbucketServerTool, nil
}

// RunHostingCommand serves three pages, of which only the last has a request
// into main.
func (r *bitbucketPagesRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	endpoint, _ := url.Parse(args[1])
	start := endpoint.Query().Get("start")
	r.asked = append(r.asked, start)
	pull := func(id, target string) string {
		return `{"id":` + id + `,"state":"MERGED","updatedDate":1764000000000,"closedDate":1764000000000,"fromRef":{"displayId":"topic"},"toRef":{"displayId":"` + target + `"}}`
	}
	switch start {
	case "0":
		return `{"isLastPage":false,"nextPageStart":2,"values":[` + pull("9", "old") + `,` + pull("8", "old") + `]}`, nil
	case "2":
		return `{"isLastPage":false,"nextPageStart":4,"values":[` + pull("7", "old") + `,` + pull("6", "old") + `]}`, nil
	}
	return `{"isLastPage":true,"values":[` + pull("5", "main") + `]}`, nil
}

func TestBitbucketServerReadsOnForWhatItFiltersItself(t *testing.T) {
	runner := &bitbucketPagesRunner{}
	items, err := NewCLIClient(runner).Search(t.Context(), Query{State: FilterMerged, SourceBranch: "topic", TargetBranch: "main"}, 2)
	if err != nil || len(items) != 1 || items[0].Number != 5 || items[0].EndedAt.IsZero() || len(runner.asked) != 3 {
		t.Fatalf("items = %+v, %v after pages %v", items, err, runner.asked)
	}
	// Filtered by the server alone, a page is one page.
	runner.asked = nil
	if _, err := NewCLIClient(runner).Search(t.Context(), Query{State: FilterMerged, SourceBranch: "topic", Page: 2}, 2); err != nil || len(runner.asked) != 1 || runner.asked[0] != "2" {
		t.Fatalf("second page asked for %v, %v", runner.asked, err)
	}
}
