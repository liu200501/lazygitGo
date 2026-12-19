package forge

import (
	"context"
	"slices"
	"strings"
	"testing"
)

type countRunner struct {
	tool    string
	answers func(args []string) string
	calls   [][]string
}

func (r *countRunner) PullRequestTool(context.Context) (string, error) { return r.tool, nil }

func (r *countRunner) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	r.calls = append(r.calls, args)
	return r.answers(args), nil
}

func countWith(t *testing.T, runner *countRunner, query Query) map[StateFilter]int {
	t.Helper()
	counts, err := NewCLIClient(runner).(Counter).Count(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func TestCountGitHubInOneRequest(t *testing.T) {
	runner := &countRunner{tool: "gh", answers: func([]string) string {
		return `{"data":{"open":{"issueCount":8},"merged":{"issueCount":300},"closed":{"issueCount":12},"all":{"issueCount":320}}}`
	}}
	counts := countWith(t, runner, Query{State: FilterOpen, Author: "octo"})
	if counts[FilterOpen] != 8 || counts[FilterMerged] != 300 || counts[FilterClosed] != 12 || counts[FilterAll] != 320 {
		t.Fatalf("counts = %v", counts)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("calls = %q", runner.calls)
	}
	if !slices.Contains(runner.calls[0], "closed=repo:{owner}/{repo} is:pr is:closed author:octo is:unmerged sort:updated-desc") {
		t.Fatalf("closed search missing: %q", runner.calls[0])
	}
}

func TestCountGitLabReadsTotalHeader(t *testing.T) {
	runner := &countRunner{tool: "glab", answers: func(args []string) string {
		total := "320"
		if strings.Contains(args[2], "state=opened") {
			total = "8"
		}
		if strings.Contains(args[2], "state=merged") {
			return "HTTP/2.0 200 OK\nContent-Type: application/json\n\n[]"
		}
		return "HTTP/2.0 200 OK\r\nX-Total: " + total + "\r\nX-Total-Pages: 9\r\n\r\n[]"
	}}
	counts := countWith(t, runner, Query{})
	if counts[FilterOpen] != 8 || counts[FilterAll] != 320 {
		t.Fatalf("counts = %v", counts)
	}
	if got := counts[FilterMerged]; got != CountOver10000 {
		t.Fatalf("a total the server left out = %d, want CountOver10000: %v", got, counts)
	}
}
