package forge

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGitLabQueryUsesRequestedSort(t *testing.T) {
	endpoint := (Query{OrderBy: SortMilestoneDue, Sort: SortAscending}).gitlabEndpoint(FilterOpen, 50)
	query, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if got := query.Query().Get("order_by"); got != "milestone_due" {
		t.Fatalf("order_by = %q", got)
	}
	if got := query.Query().Get("sort"); got != "asc" {
		t.Fatalf("sort = %q", got)
	}
}

func TestGitHubQueryUsesSupportedRequestedSort(t *testing.T) {
	search := (Query{OrderBy: SortCreated, Sort: SortAscending}).githubSearches()[0]
	if !strings.Contains(search, "sort:created-asc") {
		t.Fatalf("search = %q", search)
	}
}

func TestGitHubQueryOmitsGitLabOnlySort(t *testing.T) {
	search := (Query{OrderBy: SortPriority, Sort: SortDescending}).githubSearches()[0]
	if strings.Contains(search, "sort:") {
		t.Fatalf("search = %q", search)
	}
}

// inZone reads dates as a person hours ahead of UTC would.
func inZone(t *testing.T, hours int) {
	t.Helper()
	was := time.Local
	time.Local = time.FixedZone("test", hours*3600)
	t.Cleanup(func() { time.Local = was })
}

// A day is the reader's: in a zone behind UTC its evening is the next day there.
func TestQueryDatesAreTheReadersDays(t *testing.T) {
	inZone(t, -7)
	query := Query{UpdatedAfter: "2026-12-01", UpdatedBefore: "2026-12-23"}
	if got := query.githubSearch(""); !strings.Contains(got, "updated:2026-12-01T07:00:00Z..2026-12-24T06:59:59Z") {
		t.Errorf("GitHub: %q", got)
	}
	_, values, _ := strings.Cut(query.gitlabEndpoint(FilterOpen, 50), "?")
	gitlab, err := url.ParseQuery(values)
	if err != nil || gitlab.Get("updated_after") != "2026-12-01T07:00:00Z" || gitlab.Get("updated_before") != "2026-12-24T06:59:59Z" {
		t.Errorf("GitLab: %v, %v", gitlab, err)
	}
	if got := bitbucketCloudQuery(query); got != "updated_on >= 2026-12-01T07:00:00+00:00 AND updated_on <= 2026-12-24T06:59:59+00:00" {
		t.Errorf("Bitbucket: %q", got)
	}
	endpoint, err := gerritChangeQuery(query, "p", 50)
	if err != nil {
		t.Fatal(err)
	}
	_, values, _ = strings.Cut(endpoint, "?")
	gerrit, _ := url.ParseQuery(values)
	if got := gerrit.Get("q"); !strings.Contains(got, `after:"2026-12-01 07:00:00 +0000" before:"2026-12-24 06:59:59.999 +0000"`) {
		t.Errorf("Gerrit: %q", got)
	}
}

type reviewerRunner struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *reviewerRunner) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (r *reviewerRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, args)
	reviewed := strings.Contains(strings.Join(args, " "), " reviewed-by:ada -author:ada")
	if args[0] == "api" {
		if reviewed {
			return `{"data":{"open":{"issueCount":5}}}`, nil
		}
		return `{"data":{"open":{"issueCount":2}}}`, nil
	}
	item := func(number, day int) string {
		return fmt.Sprintf(`{"number":%d,"state":"OPEN","updatedAt":"2026-12-%02dT00:00:00Z"}`, number, day)
	}
	if reviewed {
		return "[" + item(4, 9) + "," + item(2, 5) + "]", nil
	}
	return "[" + item(3, 7) + "," + item(1, 3) + "]", nil
}

// GitHub forgets that a reviewer was asked once they have reviewed.
func TestGitHubReviewerFindsThoseAskedAndThoseWhoReviewed(t *testing.T) {
	runner := &reviewerRunner{}
	client := NewCLIClient(runner)
	numbers := func(query Query) (all []int) {
		items, err := client.Search(context.Background(), query, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			all = append(all, item.Number)
		}
		return all
	}
	if got := numbers(Query{State: FilterOpen, Reviewer: "@ada"}); !slices.Equal(got, []int{4, 3, 2}) {
		t.Fatalf("first page = %v", got)
	}
	if got := numbers(Query{State: FilterOpen, Reviewer: "ada", Page: 2}); !slices.Equal(got, []int{1}) {
		t.Fatalf("second page = %v", got)
	}
	if got := numbers(Query{State: FilterOpen, Reviewer: "ada", Sort: SortAscending}); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("oldest first = %v", got)
	}
	counts, err := client.(Counter).Count(context.Background(), Query{Reviewer: "ada"})
	if err != nil || counts[FilterOpen] != 7 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}

type facetRunner struct{ failPages bool }

func (facetRunner) PullRequestTool(context.Context) (string, error) { return "glab", nil }

func (r facetRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	paged := slices.Contains(args, "--paginate")
	switch {
	case args[1] == "user":
		return `{"username":"ada"}`, nil
	case paged && r.failPages:
		return "", context.DeadlineExceeded
	case strings.Contains(args[1], "members"):
		if paged {
			return `[{"username":"bob"}][{"username":"cy"}]`, nil
		}
		return `[{"username":"bob"}]`, nil
	}
	return `[{"name":"bug"}]`, nil
}

func TestFacetsReadEveryPageAndTheAccount(t *testing.T) {
	facets, err := NewCLIClient(facetRunner{}).Facets(context.Background())
	if err != nil || !slices.Equal(facets.People, []string{"bob", "cy"}) || facets.Viewer != "ada" {
		t.Fatalf("facets = %+v, %v", facets, err)
	}
	// A list too long to read in time still offers its first page.
	facets, err = NewCLIClient(facetRunner{failPages: true}).Facets(context.Background())
	if err != nil || !slices.Equal(facets.People, []string{"bob"}) || !slices.Equal(facets.Labels, []string{"bug"}) {
		t.Fatalf("first page = %+v, %v", facets, err)
	}
}
