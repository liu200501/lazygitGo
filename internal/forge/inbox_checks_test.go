package forge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestInboxChecksReadsEachHost(t *testing.T) {
	github := func(states ...string) string {
		var nodes []string
		for i, state := range states {
			rollup := "null"
			if state != "" {
				rollup = fmt.Sprintf(`{"state":%q}`, state)
			}
			nodes = append(nodes, fmt.Sprintf(`{"number":%d,"title":"Fix it","url":"https://github.com/octo/app/pull/%d","updatedAt":"2026-12-01T10:00:00Z","author":{"login":"ada"},"repository":{"nameWithOwner":"octo/app"},"commits":{"nodes":[{"commit":{"oid":"abc","statusCheckRollup":%s}}]}}`, i+1, i+1, rollup))
		}
		return `{"data":{"search":{"nodes":[null,{},` + strings.Join(nodes, ",") + `]}}}`
	}
	for _, test := range []struct {
		name, tool string
		answer     func(string) (string, error)
		want       []CheckResult
		calls      int
	}{
		{"github", "gh", func(string) (string, error) {
			return github("SUCCESS", "FAILURE", "ERROR", "PENDING", "EXPECTED", ""), nil
		}, []CheckResult{ChecksPassed, ChecksFailed, ChecksFailed, ChecksRunning, ChecksRunning, ChecksNone}, 1},
		// One organization refuses the token, and gh exits with an error for it.
		{"github in part", "gh", func(string) (string, error) {
			return github("SUCCESS") + "\ngh: Resource protected by organization SAML enforcement", errors.New("exit status 1")
		}, []CheckResult{ChecksPassed}, 1},
		{"gitlab", "glab", func(string) (string, error) {
			node := func(pipeline string) string {
				return `{"iid":"3","title":"Fix it","webUrl":"https://gitlab.com/team/app/-/merge_requests/3","headPipeline":` + pipeline + `}`
			}
			return `{"data":{"currentUser":{"username":"ada","authoredMergeRequests":{"nodes":[` + strings.Join([]string{
				node(`{"sha":"abc","status":"SUCCESS"}`), node(`{"sha":"abc","status":"FAILED"}`), node(`{"sha":"abc","status":"RUNNING"}`),
				node(`{"sha":"abc","status":"CANCELED"}`), node(`null`)}, ",") + `]}}}}`, nil
		}, []CheckResult{ChecksPassed, ChecksFailed, ChecksRunning, ChecksNone, ChecksNone}, 1},
		{"gitea", giteaTool, func(call string) (string, error) {
			switch {
			case strings.Contains(call, "issues/search"):
				return `[{"number":5,"title":"Fix it","html_url":"https://git.example.com/octo/app/pulls/5","repository":{"full_name":"octo/app"}},
					{"number":6,"title":"No checks","html_url":"https://git.example.com/octo/app/pulls/6","repository":{"full_name":"octo/app"}}]`, nil
			case strings.HasSuffix(call, "repos/octo/app/pulls/5"):
				return `{"number":5,"head":{"sha":"abc"}}`, nil
			case strings.HasSuffix(call, "repos/octo/app/pulls/6"):
				return `{"number":6,"head":{"sha":"def"}}`, nil
			case strings.HasSuffix(call, "repos/octo/app/commits/abc/status"):
				return `{"state":"failure","statuses":[{}]}`, nil
			case strings.HasSuffix(call, "repos/octo/app/commits/def/status"):
				return `{"state":"pending","statuses":[]}`, nil
			}
			return "", errors.New("unexpected call " + call)
		}, []CheckResult{ChecksFailed, ChecksNone}, 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &hostRunner{tool: test.tool, answer: test.answer}
			items, err := NewRepositoryHost(runner).InboxChecks(context.Background())
			if err != nil || len(items) != len(test.want) {
				t.Fatalf("%+v, %v", items, err)
			}
			for i, item := range items {
				if item.Result != test.want[i] {
					t.Errorf("request %d is %q, want %q", i, item.Result, test.want[i])
				}
				if item.Repository == "" || item.URL == "" || item.Number == 0 {
					t.Errorf("request %d lacks its place: %+v", i, item)
				}
			}
			if len(runner.calls) != test.calls {
				t.Errorf("%d calls, want %d: %q", len(runner.calls), test.calls, runner.calls)
			}
		})
	}
}

func TestInboxChecksTellsOfRefusals(t *testing.T) {
	read := func(tool, output string, err error) error {
		runner := &hostRunner{tool: tool, answer: func(string) (string, error) { return output, err }}
		_, got := NewRepositoryHost(runner).InboxChecks(context.Background())
		return got
	}
	var access *AccessError
	if err := read("gh", `{"data":null,"errors":[{"message":"API rate limit exceeded"}]}`, errors.New("gh: API rate limit exceeded")); !errors.As(err, &access) || access.Hint != HintRateLimit {
		t.Errorf("a rate limit is %v", err)
	}
	if err := read("glab", `{"data":{"currentUser":null}}`, nil); !errors.As(err, &access) || access.Hint != HintSignInRejected {
		t.Errorf("a stranger is told %v", err)
	}
	if err := read("gh", `<html>`, nil); err == nil {
		t.Error("a web page passed for an answer")
	}
	if err := read("gh", `{"data":{"search":{"nodes":[]}}}`, nil); err != nil {
		t.Errorf("no requests is a failure: %v", err)
	}
}

func TestSignedInAsksNoServer(t *testing.T) {
	for _, test := range []struct {
		tool, token string
		err         error
		want        bool
		calls       int
	}{{"gh", "", nil, true, 0}, {"glab", "abc\n", nil, true, 1}, {"glab", "\n", nil, false, 1}, {"glab", "", errors.New("no glab"), false, 1}} {
		runner := &hostRunner{tool: test.tool, answer: func(string) (string, error) { return test.token, test.err }}
		if got := NewRepositoryHost(runner).SignedIn(context.Background(), "gitlab.com"); got != test.want || len(runner.calls) != test.calls {
			t.Errorf("%s %q: %v after %q", test.tool, test.token, got, runner.calls)
		}
	}
}
