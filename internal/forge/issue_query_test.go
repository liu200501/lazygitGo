package forge

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func fullIssueQuery() IssueQuery {
	return IssueQuery{State: FilterClosed, Text: "crash", Author: "@mira", Assignee: "sam", Label: "help wanted", Milestone: "v1.52",
		UpdatedAfter: "2026-12-01", UpdatedBefore: "2026-12-20", OrderBy: SortCreated, Sort: SortAscending}
}

// issueAddress is the query of the one address a list was read from.
func issueAddress(t *testing.T, tool string, query IssueQuery) (path string, values url.Values) {
	t.Helper()
	path, raw, _ := strings.Cut(issueListPath(tool, query, 2, 30), "?")
	values, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return path, values
}

func TestIssueFiltersInEachServersWords(t *testing.T) {
	query := fullIssueQuery()
	from, to := query.updatedRange()
	begin, end := from.Format("2006-01-02T15:04:05Z07:00"), to.Format("2006-01-02T15:04:05Z07:00")
	for tool, want := range map[string]map[string]string{
		"gh": {"q": `repo:{owner}/{repo} is:issue state:closed author:mira assignee:sam label:"help wanted" milestone:v1.52 updated:` + begin + ".." + end + " crash",
			"sort": "created", "order": "asc", "page": "2", "per_page": "30"},
		"glab": {"search": "crash", "author_username": "mira", "assignee_username": "sam", "labels": "help wanted", "milestone": "v1.52",
			"updated_after": begin, "updated_before": end, "order_by": "created_at", "sort": "asc", "state": "closed", "page": "2", "per_page": "30"},
		giteaTool: {"q": "crash", "created_by": "mira", "assigned_by": "sam", "labels": "help wanted", "milestones": "v1.52",
			"since": begin, "before": end, "state": "closed", "type": "issues", "page": "2", "limit": "30"},
	} {
		_, got := issueAddress(t, tool, query)
		for key, value := range want {
			if got.Get(key) != value {
				t.Errorf("%s: %s = %q, want %q", tool, key, got.Get(key), value)
			}
		}
	}
}

func TestAnIssueOrderAloneNeedsNoSearch(t *testing.T) {
	query := IssueQuery{State: FilterOpen, OrderBy: SortComments}
	if path, values := issueAddress(t, "gh", query); path != "repos/{owner}/{repo}/issues" || values.Get("sort") != "comments" || values.Get("direction") != "desc" {
		t.Errorf("listed from %s %v", path, values)
	}
	r := &issueRunner{tool: "gh"}
	_, _ = NewIssueClient(r).ListIssuePage(context.Background(), query, "", 20)
	if !strings.Contains(r.calls[0], "orderBy:{field:COMMENTS,direction:DESC}") {
		t.Errorf("asked %s", r.calls[0])
	}
	// An order the server does not have is left out.
	if _, values := issueAddress(t, "glab", query); values.Get("order_by") != "updated_at" {
		t.Errorf("GitLab was asked for %v", values)
	}
}

func TestFilteredIssuesArePagedThroughGitHubsSearch(t *testing.T) {
	r := &issueRunner{tool: "gh", answers: map[string]string{
		"graphql": `{"data":{"list":{"pageInfo":{"hasNextPage":true,"endCursor":"abc"},"nodes":[{"number":3}]}}}`,
	}}
	client, query := NewIssueClient(r), IssueQuery{State: FilterOpen, Author: "dependabot[bot]", Label: "a,b"}
	page, err := client.ListIssuePage(context.Background(), query, "", 20)
	if err != nil || len(page.Items) != 1 || page.Next != "abc" {
		t.Fatalf("%+v, %v", page, err)
	}
	if _, err := client.ListIssuePage(context.Background(), query, page.Next, 20); err != nil {
		t.Fatal(err)
	}
	for i, call := range r.calls {
		if !strings.Contains(call, `sort:updated-desc is:issue state:open author:app/dependabot label:"a,b"`) {
			t.Errorf("page %d asked %s", i+1, call)
		}
	}
	if !strings.Contains(r.calls[1], "after=abc") {
		t.Errorf("the second page asked %s", r.calls[1])
	}
}

func TestIssueCountsTakeTheFilters(t *testing.T) {
	for tool, test := range map[string]struct{ prefix, answer, want string }{
		"gh":   {"search/issues", `{"total_count":4}`, "label%3Abug"},
		"glab": {"projects/:fullpath/issues_statistics", `{"statistics":{"counts":{"opened":4,"closed":4}}}`, "labels=bug"},
	} {
		r := &issueRunner{tool: tool, answers: map[string]string{test.prefix: test.answer}}
		counts, err := NewIssueClient(r).CountIssues(context.Background(), IssueQuery{State: FilterClosed, Label: "bug"})
		if err != nil || counts.Open != 4 || counts.Closed != 4 {
			t.Errorf("%s: %+v, %v", tool, counts, err)
		}
		all := strings.Join(r.calls, "\n")
		if !strings.Contains(all, test.want) || tool == "gh" && !(strings.Contains(all, "state%3Aopen") && strings.Contains(all, "state%3Aclosed")) {
			t.Errorf("%s asked %s", tool, all)
		}
	}
}

// Gitea and Forgejo list everything when they do not know a label or milestone.
func TestGiteaPassingOverANameIsNoMatch(t *testing.T) {
	r := &issueRunner{tool: giteaTool, answers: map[string]string{
		"{repository}/issues?": `[{"number":3,"labels":[{"name":"bug"},{"name":"ui"}],"milestone":{"title":"v2"}},{"number":2,"labels":[{"name":"bug"}],"milestone":{"title":"v2"}}]`,
	}}
	for _, test := range []struct {
		query IssueQuery
		want  int
	}{
		{IssueQuery{}, 2}, {IssueQuery{Label: "bug"}, 2}, {IssueQuery{Milestone: "V2"}, 2}, {IssueQuery{Label: "bug", Milestone: "v2"}, 2},
		{IssueQuery{Label: "no-such"}, 0}, {IssueQuery{Label: "bug, no-such"}, 0}, {IssueQuery{Milestone: "v3"}, 0},
	} {
		page, err := NewIssueClient(r).ListIssuePage(context.Background(), test.query, "", 2)
		if err != nil || len(page.Items) != test.want || (page.Next != "") != (test.want > 0) {
			t.Errorf("%+v listed %d, next %q, %v", test.query, len(page.Items), page.Next, err)
		}
	}
	r.answers["{repository}/issues?"] = `[{"number":3,"pull_request":{},"labels":[{"name":"ui"}]}]`
	r.calls = nil
	requests, err := NewCLIClient(r).Search(context.Background(), Query{State: FilterOpen, Label: "no-such"}, 20)
	if err != nil || len(requests) != 0 || len(r.calls) != 1 {
		t.Errorf("found %d requests in %d calls, %v", len(requests), len(r.calls), err)
	}
}

func TestOnlyForgejoOrdersItsIssues(t *testing.T) {
	for version, want := range map[string]int{
		"15.0.1+gitea-1.22.0": 3, "11.0.0+gitea-1.22.0": 3, "10.0.3+gitea-1.22.0": 0, "1.26.0": 0, "29.0.0+dev-661-gf2968818eb": 0, "": 0,
	} {
		r := &issueRunner{tool: giteaTool, answers: map[string]string{"version": `{"version":"` + version + `"}`}}
		if got := NewIssueClient(r).IssueSorts(context.Background()); len(got) != want {
			t.Errorf("%q orders by %v", version, got)
		}
	}
	for query, want := range map[IssueQuery]string{
		{}: "recentupdate", {OrderBy: SortCreated}: "latest", {OrderBy: SortCreated, Sort: SortAscending}: "oldest", {OrderBy: SortComments}: "mostcomment",
	} {
		if _, values := issueAddress(t, giteaTool, query); values.Get("sort") != want {
			t.Errorf("%+v sorts by %q", query, values.Get("sort"))
		}
	}
}

// The total comes with a page of one issue, which also tells whether the server
// passed over the label.
func TestGiteaIssuesAreCountedByTheirTotal(t *testing.T) {
	r := &issueRunner{tool: giteaTool, answers: map[string]string{
		"--include": "X-Total-Count: 1735\n\n" + `[{"number":3,"labels":[{"name":"bug"}]}]`,
	}}
	for label, want := range map[string]int{"": 1735, "bug": 1735, "no-such": 0} {
		r.calls = nil
		counts, err := NewIssueClient(r).CountIssues(context.Background(), IssueQuery{Label: label})
		if err != nil || counts != (IssueCounts{Open: want, Closed: want}) || len(r.calls) != 2 {
			t.Errorf("%q: %+v in %d calls, %v", label, counts, len(r.calls), err)
		}
	}
}

type unknownUserRunner struct{ issueRunner }

func (r *unknownUserRunner) RunHostingCommand(context.Context, string, []string) (string, error) {
	return "", errUnknownUser
}

var errUnknownUser = Notice("user does not exist [name: nobody]")

// Gitea refuses a name it does not know, which only means that nothing matches.
func TestGiteaIssuesOfAnUnknownPersonAreNone(t *testing.T) {
	client := NewIssueClient(&unknownUserRunner{issueRunner{tool: giteaTool}})
	page, err := client.ListIssuePage(context.Background(), IssueQuery{Author: "nobody"}, "", 20)
	if err != nil || len(page.Items) != 0 || page.Next != "" {
		t.Errorf("%+v, %v", page, err)
	}
	if _, err := client.ListIssuePage(context.Background(), IssueQuery{}, "", 20); err == nil {
		t.Error("the same answer without a name was taken for an empty list")
	}
}
