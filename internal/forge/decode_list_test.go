package forge

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// badListRunner answers every list with the same entries.
type badListRunner struct {
	tool   string
	answer func(args []string) string
}

func (r badListRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r badListRunner) GerritTarget(context.Context) (string, string, error) {
	return "https://review.example.com", "project", nil
}

func (r badListRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	return r.answer(args), nil
}

// One entry of a form the app does not know leaves the others listed, with its
// number told, whichever server sent it.
func TestListLeavesOutWhatItCannotRead(t *testing.T) {
	plain := func(list string) func([]string) string { return func([]string) string { return list } }
	node := func(number int, title string) string {
		return fmt.Sprintf(`{"cursor":"c%d","node":{"id":"PR_%d","number":%d,"title":%s,"state":"OPEN","updatedAt":"2026-12-0%dT00:00:00Z"}}`, number, number, number, title, number)
	}
	for _, c := range []struct {
		name, tool string
		answer     func([]string) string
	}{
		{"GitHub", "gh", plain(`{"data":{"search":{"pageInfo":{"hasNextPage":false},"edges":[` +
			node(3, `"c"`) + "," + node(2, `{"text":"b"}`) + "," + node(1, `"a"`) + `]}}}`)},
		{"old GitHub", "gh", func(args []string) string {
			if args[0] == "api" {
				return `{"data":{}}`
			}
			return `[{"number":3,"title":"c"},{"number":2,"title":{"text":"b"}},{"number":1,"title":"a"}]`
		}},
		{"Gitea", giteaTool, plain(`[{"id":93,"number":3,"title":"c"},{"id":92,"number":2,"title":"b","labels":[{"id":"LA_x"}]},{"id":91,"number":1,"title":"a"}]`)},
		{"Bitbucket Cloud", bitbucketCloudTool, plain(`{"values":[{"id":3,"title":"c"},{"id":2,"title":["b"]},{"id":1,"title":"a"}]}`)},
		{"Bitbucket Data Center", bitbucketServerTool, plain(`{"isLastPage":true,"values":[{"id":3,"title":"c"},{"id":2,"title":"b","createdDate":"today"},{"id":1,"title":"a"}]}`)},
		{"Gerrit", gerritTool, plain(`[{"id":"p~3","_number":3,"subject":"c"},{"id":"p~2","_number":2,"subject":7},{"id":"p~1","_number":1,"subject":"a"}]`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			page, err := NewCLIClient(badListRunner{c.tool, c.answer}).SearchPage(t.Context(), Query{State: FilterOpen}, "", 3)
			if err != nil {
				t.Fatal(err)
			}
			var numbers []int
			for _, item := range page.Items {
				numbers = append(numbers, item.Number)
			}
			if !slices.Equal(numbers, []int{3, 1}) || !slices.Equal(page.Skipped, []int{2}) {
				t.Errorf("listed %v and left out %v", numbers, page.Skipped)
			}
			// The server's page was full, so there may be another.
			if c.name != "GitHub" && page.Next == "" {
				t.Error("the list ends at the entry left out")
			}
		})
	}
}

func TestIssueListLeavesOutWhatItCannotRead(t *testing.T) {
	for tool, answer := range map[string]string{
		"gh": `{"data":{"repository":{"list":{"pageInfo":{"hasNextPage":false},"nodes":[{"number":3},{"number":2,"title":5},{"number":1}]}}}}`,
		// The pull request is no issue, read or not.
		"gh numbered": `[{"number":3},{"number":2,"title":5},{"number":9,"title":5,"pull_request":{}},{"number":1}]`,
		"glab":        `[{"id":93,"iid":3},{"id":92,"iid":2,"title":5},{"id":91,"iid":1}]`,
		giteaTool:     `[{"number":3,"pull_request":null},{"number":2,"title":5,"pull_request":null},{"number":1}]`,
	} {
		name, numbered := strings.CutSuffix(tool, " numbered")
		after := ""
		if numbered {
			after = numberedMark(1, 20)
		}
		runner := badListRunner{name, func([]string) string { return answer }}
		page, err := NewIssueClient(runner).ListIssuePage(t.Context(), IssueQuery{State: FilterOpen}, after, 20)
		if err != nil || len(page.Items) != 2 || !slices.Equal(page.Skipped, []int{2}) {
			t.Errorf("%s: %d issues, left out %v, %v", tool, len(page.Items), page.Skipped, err)
		}
	}
}

// Where nothing can be read, an empty list would be a lie.
func TestListFailsWhereNothingCanBeRead(t *testing.T) {
	for tool, answer := range map[string]string{
		"gh":      `{"data":{"search":{"edges":[{"node":{"number":"a"}},{"node":{"number":"b"}}]}}}`,
		giteaTool: `[{"number":"a"},{"number":"b"}]`,
	} {
		runner := badListRunner{tool, func([]string) string { return answer }}
		if page, err := NewCLIClient(runner).SearchPage(t.Context(), Query{State: FilterOpen}, "", 20); err == nil {
			t.Errorf("%s: no error, but %+v", tool, page)
		}
	}
}

// The inbox leaves out what it cannot read, and says how many.
func TestInboxLeavesOutWhatItCannotRead(t *testing.T) {
	for tool, answer := range map[string]string{
		"gh":      `{"items":[{"number":3},{"number":2,"title":5},{"number":1}]}`,
		"glab":    `[{"iid":3},{"iid":2,"title":5},{"iid":1}]`,
		giteaTool: `[{"number":3},{"number":2,"title":5},{"number":1}]`,
	} {
		ctx, skipped := CountSkipped(t.Context())
		items, err := NewRepositoryHost(badListRunner{tool, func([]string) string { return answer }}).Inbox(ctx, InboxCreated)
		if err != nil || len(items) != 2 || skipped() != 1 {
			t.Errorf("%s: %d requests, left out %d, %v", tool, len(items), skipped(), err)
		}
	}
	checks, err := NewRepositoryHost(badListRunner{"gh", func([]string) string {
		return `{"data":{"search":{"nodes":[{"number":3},null,{"number":2,"title":5},{"number":1}]}}}`
	}}).InboxChecks(t.Context())
	if err != nil || len(checks) != 2 {
		t.Errorf("%d requests with checks, %v", len(checks), err)
	}
}

// A request is shown without the comments, files and fields that cannot be read,
// and says so.
func TestDetailLeavesOutWhatItCannotRead(t *testing.T) {
	const sha = "0123456789012345678901234567890123456789"
	for _, c := range []struct {
		name     string
		provider Provider
		tool     string
		// answers are by what the endpoint has in it; the first that fits is used.
		answers [][2]string
		unread  map[string]int
	}{
		{"GitHub", GitHub, "gh", [][2]string{
			{"/files", `[{"filename":"a"},{"filename":5}]`},
			{"/commits?", `[{"sha":"a"},{"sha":5}]`},
			{"/issues/", `[{"id":1,"body":"hello"},{"id":"x"}]`},
			{"/comments", `[{"id":"y"}]`}, {"/reviews", `[]`},
			{"check-runs", `{"check_runs":[{"name":"build"},{"name":5}]}`},
			{"/pulls/2", `{"state":"open","title":"b","milestone":5,"body":"text","head":{"sha":"` + sha + `"}}`},
		}, map[string]int{PartDetails: 0, PartChanges: 1, PartCommits: 1, PartDiscussions: 2, PartChecks: 1}},
		{"GitLab", GitLab, "glab", [][2]string{
			{"/diffs", `[{"new_path":"a"},{"new_path":5}]`}, {"/commits", `[{"id":"a"},{"id":5}]`},
			{"/discussions", `[{"id":"a","notes":[{"id":1,"body":"hello"}]},{"id":5}]`},
			{"/jobs", `[{"id":1,"name":"build"},{"id":"x"}]`}, {"/bridges", `[]`}, {"label", `[]`}, {"participants", `[]`}, {"approvals", `{}`},
			{"merge_requests/2", `{"state":"opened","description":"text","time_stats":5,"diff_refs":{"head_sha":"` + sha + `"},"head_pipeline":{"id":4,"project_id":5}}`},
		}, map[string]int{PartDetails: 0, PartChanges: 1, PartCommits: 1, PartDiscussions: 1, PartChecks: 1}},
		{"Gitea", Gitea, giteaTool, [][2]string{
			{"/files", `[{"filename":"a"},{"filename":5}]`}, {"/pulls/2/commits", `[{"sha":"a"},{"sha":5}]`},
			{"/issues/2/comments", `[{"id":1,"body":"hello"},{"id":"x"}]`}, {"/reviews", `[]`},
			{"/status", `{"statuses":[{"context":"build"},{"context":5}]}`}, {".diff", ``},
			{"/pulls/2", `{"state":"open","body":"text","mergeable":"yes","head":{"sha":"` + sha + `"}}`},
		}, map[string]int{PartDetails: 0, PartChanges: 1, PartCommits: 1, PartDiscussions: 1, PartChecks: 1}},
		{"Bitbucket Cloud", Bitbucket, bitbucketCloudTool, [][2]string{
			{"/diffstat", `{"values":[{"new":{"path":"a"}},{"new":5}]}`}, {"/diff", ``},
			{"/commits", `{"values":[{"hash":"a"},{"hash":5}]}`},
			{"/comments", `{"values":[{"id":1,"content":{"raw":"hello"}},{"id":"x"}]}`},
			{"/statuses", `{"values":[{"key":"build"},{"key":5}]}`},
			{"/pullrequests/2", `{"state":"OPEN","title":5,"description":"text","source":{"commit":{"hash":"` + sha + `"}}}`},
		}, map[string]int{PartDetails: 0, PartChanges: 1, PartCommits: 1, PartDiscussions: 1, PartChecks: 1}},
		{"Bitbucket Data Center", Bitbucket, bitbucketServerTool, [][2]string{
			{"/changes", `{"values":[{"path":{"toString":"a"}},{"path":5}]}`}, {".diff", ``},
			{"/commits?", `{"values":[{"id":"a"},{"id":5}]}`}, {"/merge", `{}`},
			{"/activities", `{"isLastPage":true,"values":[{"action":"COMMENTED","comment":{"id":1,"text":"hello"}},{"action":5}]}`},
			{"build-status", `{"values":[{"key":"build"},{"key":5}]}`},
			{"/pull-requests/2", `{"state":"OPEN","title":5,"description":"text","fromRef":{"latestCommit":"` + sha + `"}}`},
		}, map[string]int{PartDetails: 0, PartChanges: 1, PartCommits: 1, PartDiscussions: 1, PartChecks: 1}},
		{"Gerrit", Gerrit, gerritTool, [][2]string{
			{"/patch", ``}, {"/comments", `{"a":[{"id":"1","message":"hello"},{"id":5}]}`},
			{"/detail", `{"_number":2,"subject":5,"current_revision":"` + sha + `","revisions":{"` + sha + `":{"_number":1,"files":{"a":{}},"commit":{"message":"text"}}}}`},
		}, map[string]int{PartDetails: 0, PartDiscussions: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			runner := badListRunner{c.tool, func(args []string) string {
				if args[1] != "graphql" {
					for _, answer := range c.answers {
						if strings.Contains(args[1], answer[0]) {
							return answer[1]
						}
					}
				}
				return "{}"
			}}
			detail, err := NewCLIClient(runner).Get(t.Context(), ChangeRequest{Provider: c.provider, Number: 2})
			if err != nil {
				t.Fatal(err)
			}
			if detail.HeadSHA != sha || detail.Description != "text" || len(detail.Files) != 1 || len(detail.Commits) != 1 || len(detail.Discussions) != 1 {
				t.Errorf("shown: %+v", detail)
			}
			unread := map[string]int{}
			for _, part := range detail.Unread {
				unread[part.Part] = 0
				if skipped, ok := part.Err.(*SkippedError); ok {
					unread[part.Part] = skipped.Count
				}
			}
			if !maps.Equal(unread, c.unread) {
				t.Errorf("unread %v, want %v", unread, c.unread)
			}
		})
	}
}

// Without its head commit, a review or a merge could not say what it is of.
func TestDetailNeedsItsHeadCommit(t *testing.T) {
	runner := badListRunner{"gh", func(args []string) string {
		if strings.HasSuffix(args[1], "/pulls/2") {
			return `{"state":"open","head":{"sha":5}}`
		}
		return `[]`
	}}
	if detail, err := NewCLIClient(runner).Get(t.Context(), ChangeRequest{Provider: GitHub, Number: 2}); err == nil {
		t.Errorf("shown: %+v", detail)
	}
}

func TestIssueLeavesOutWhatItCannotRead(t *testing.T) {
	for tool, comments := range map[string]string{
		"gh":      `[{"id":1,"body":"hello"},{"id":"x"}]`,
		"glab":    `[{"id":1,"body":"hello"},{"id":"x"}]`,
		giteaTool: `[{"id":1,"body":"hello"},{"id":"x"}]`,
	} {
		runner := badListRunner{tool, func(args []string) string {
			switch {
			case strings.Contains(args[1], "/comments"), strings.Contains(args[1], "/notes"):
				return comments
			case args[1] == "user":
				return `{}`
			}
			return `{"number":2,"iid":2,"title":"b","state":"open","milestone":5}`
		}}
		detail, err := NewIssueClient(runner).GetIssue(t.Context(), Issue{Provider: toolProvider(tool), Number: 2})
		if err != nil || detail.Issue.Title != "b" || len(detail.Comments) != 1 || len(detail.Unread) != 2 {
			t.Errorf("%s: %+v, %v", tool, detail, err)
		}
	}
}
