package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// pagedRunner serves total items of every list, the way gh and glab print them.
type pagedRunner struct {
	tool  string
	total int
	item  func(endpoint string, n int) string
}

func (r pagedRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r pagedRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	endpoint := args[1]
	if endpoint == "graphql" {
		// Two pages of threads: comment 1's, then comment 250's.
		if strings.Contains(strings.Join(args, " "), "after=next") {
			return threadsPage("250", false), nil
		}
		return threadsPage("1", true), nil
	}
	path, query, _ := strings.Cut(endpoint, "?")
	if strings.HasSuffix(path, "/labels") {
		return "[]", nil
	}
	if query == "" || strings.HasSuffix(path, "/check-runs") {
		return `{"head":{"sha":"abc"},"comments":250,"number":7,"iid":7}`, nil
	}
	if !slices.Contains(args, "--paginate") {
		return "", fmt.Errorf("only the first page of %s was asked for", endpoint)
	}
	// Pages are short of 100, as GitLab's are when it hides an item, and glab
	// prints each as its own list where gh prints one.
	var pages []string
	var items []string
	for n := 1; n <= r.total; n++ {
		items = append(items, r.item(path, n))
		if r.tool == "glab" && n%99 == 0 {
			pages, items = append(pages, "["+strings.Join(items, ",")+"]"), nil
		}
	}
	return strings.Join(append(pages, "["+strings.Join(items, ",")+"]"), ""), nil
}

func threadsPage(comment string, more bool) string {
	return fmt.Sprintf(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":%t,"endCursor":"next"},
		"nodes":[{"id":"thread-%s","viewerCanResolve":true,"comments":{"nodes":[{"fullDatabaseId":"%s"}]}}]}}}}}`, more, comment, comment)
}

func TestLongRequestsAreReadWhole(t *testing.T) {
	for _, total := range []int{99, 100, 250} {
		github := pagedRunner{tool: "gh", total: total, item: func(path string, n int) string {
			return fmt.Sprintf(`{"id":%d,"filename":"f%d","sha":"%d","body":"b","state":"APPROVED","user":{"login":"u"}}`, n, n, n)
		}}
		detail, err := NewCLIClient(github).Get(context.Background(), ChangeRequest{Provider: GitHub, Number: 7})
		if err != nil {
			t.Fatal(err)
		}
		// Comments, reviews and code comments.
		if len(detail.Files) != total || len(detail.Commits) != total || len(detail.Discussions) != 3*total {
			t.Errorf("GitHub with %d of each: %d files, %d commits, %d discussions", total, len(detail.Files), len(detail.Commits), len(detail.Discussions))
		}
		if total == 250 {
			if last := detail.Discussions[len(detail.Discussions)-1]; last.ID != "thread-250" || !last.Resolvable {
				t.Errorf("the thread on the second page: %+v", last)
			}
		}

		gitlab := pagedRunner{tool: "glab", total: total, item: func(path string, n int) string {
			if strings.HasSuffix(path, "/discussions") {
				return fmt.Sprintf(`{"id":"%d","notes":[{"id":%d}]}`, n, n)
			}
			if strings.HasSuffix(path, "/commits") {
				return fmt.Sprintf(`{"id":"%d"}`, n)
			}
			return fmt.Sprintf(`{"id":%d,"new_path":"f%d"}`, n, n)
		}}
		detail, err = NewCLIClient(gitlab).Get(context.Background(), ChangeRequest{Provider: GitLab, Number: 7})
		if err != nil {
			t.Fatal(err)
		}
		if len(detail.Files) != total || len(detail.Commits) != total || len(detail.Discussions) != total {
			t.Errorf("GitLab with %d of each: %d files, %d commits, %d discussions", total, len(detail.Files), len(detail.Commits), len(detail.Discussions))
		}

		for tool, provider := range map[string]Provider{"gh": GitHub, "glab": GitLab} {
			runner := github
			runner.tool = tool
			issue, err := NewIssueClient(runner).GetIssue(context.Background(), Issue{Provider: provider, Number: 7})
			if err != nil || len(issue.Comments) != total {
				t.Errorf("%s issue with %d comments: %d read, %v", tool, total, len(issue.Comments), err)
			}
		}
	}
}

func TestReviewerKeepsVerdictAfterCommenting(t *testing.T) {
	read := func(states ...string) []Reviewer {
		var reviews []githubReview
		for _, state := range states {
			var review githubReview
			_ = json.Unmarshal([]byte(`{"state":"`+state+`","user":{"login":"bob"}}`), &review)
			reviews = append(reviews, review)
		}
		return githubSidebar(githubPull{}, reviews, nil, nil).Reviewers
	}
	if got := read("APPROVED", "COMMENTED"); len(got) != 1 || !got[0].Approved {
		t.Errorf("approved then commented: %+v", got)
	}
	if got := read("APPROVED", "CHANGES_REQUESTED", "COMMENTED"); len(got) != 1 || got[0].Approved {
		t.Errorf("changes requested last: %+v", got)
	}
	if got := read("APPROVED", "DISMISSED"); len(got) != 1 || got[0].Approved {
		t.Errorf("dismissed: %+v", got)
	}
	if got := read("COMMENTED"); len(got) != 0 {
		t.Errorf("only commented: %+v", got)
	}
}

func TestDiffPathsWithSpacesAndQuotes(t *testing.T) {
	diff := "diff --git a/my file.txt b/my file.txt\n--- a/my file.txt\t\n+++ b/my file.txt\t\n@@ -1 +1 @@\n-a\n+b\n" +
		"diff --git \"a/\\344\\270\\255.txt\" \"b/\\344\\270\\255.txt\"\n--- \"a/\\344\\270\\255.txt\"\n+++ \"b/\\344\\270\\255.txt\"\n@@ -1 +1 @@\n-a\n+c\n" +
		"diff --git a/old name.txt b/old name.txt\n--- a/old name.txt\t\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n"
	patches := splitUnifiedDiff(diff)
	for path, want := range map[string]string{"my file.txt": "+b", "中.txt": "+c", "old name.txt": "-gone"} {
		if !strings.HasSuffix(patches[path], want) {
			t.Errorf("%q: %q, of %q", path, patches[path], patches)
		}
	}
}
