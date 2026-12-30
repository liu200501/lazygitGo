package forge

import (
	"context"
	"strings"
	"testing"
)

func TestInboxReadsEachHost(t *testing.T) {
	for _, test := range []struct {
		tool, answer, repository string
		calls                    map[InboxKind]string
		want                     ChangeRequest
	}{
		{"gh", `{"total_count":1,"items":[{"number":7,"title":"Fix it","html_url":"https://github.com/octo/app/pull/7","draft":true,"user":{"login":"ada"},"updated_at":"2026-12-01T10:00:00Z"}]}`,
			"octo/app", map[InboxKind]string{InboxReview: "review-requested%3A%40me", InboxCreated: "author%3A%40me", InboxAssigned: "assignee%3A%40me"},
			ChangeRequest{Provider: GitHub, Number: 7, Title: "Fix it", Draft: true, Author: "ada"}},
		{"glab", `[{"iid":3,"title":"Fix it","web_url":"https://gitlab.com/team/sub/app/-/merge_requests/3","author":{"username":"ada"},"source_branch":"fix","target_branch":"main","source_project_id":1,"target_project_id":2,"updated_at":"2026-12-01T10:00:00Z"}]`,
			"team/sub/app", map[InboxKind]string{InboxReview: "reviewer_username=me", InboxCreated: "scope=created_by_me", InboxAssigned: "scope=assigned_to_me"},
			ChangeRequest{Provider: GitLab, Number: 3, Title: "Fix it", Author: "ada", SourceBranch: "fix", TargetBranch: "main", CrossRepo: true}},
		{giteaTool, `[{"number":5,"title":"WIP: Fix it","html_url":"https://git.example.com/octo/app/pulls/5","user":{"login":"ada"},"repository":{"full_name":"octo/app"},"pull_request":{},"updated_at":"2026-12-01T10:00:00Z"}]`,
			"octo/app", map[InboxKind]string{InboxReview: "review_requested=true", InboxCreated: "created=true", InboxAssigned: "assigned=true"},
			ChangeRequest{Provider: Gitea, Number: 5, Title: "WIP: Fix it", Draft: true, Author: "ada"}},
	} {
		for kind, part := range test.calls {
			runner := &hostRunner{tool: test.tool, answer: func(call string) (string, error) {
				if call == "api user" {
					return `{"username":"me"}`, nil
				}
				return test.answer, nil
			}}
			items, err := NewRepositoryHost(runner).Inbox(context.Background(), kind)
			if err != nil || len(items) != 1 {
				t.Fatalf("%s %s: %v, %v", test.tool, kind, items, err)
			}
			if call := runner.calls[len(runner.calls)-1]; !strings.Contains(call, part) {
				t.Errorf("%s %s asked %q, want %q in it", test.tool, kind, call, part)
			}
			got := items[0]
			if got.Repository != test.repository || got.State != StateOpen || got.UpdatedAt.IsZero() || got.URL == "" {
				t.Errorf("%s: %+v", test.tool, got)
			}
			w := test.want
			if got.Provider != w.Provider || got.Number != w.Number || got.Title != w.Title || got.Draft != w.Draft || got.Author != w.Author ||
				got.SourceBranch != w.SourceBranch || got.TargetBranch != w.TargetBranch || got.CrossRepo != w.CrossRepo {
				t.Errorf("%s: %+v, want %+v", test.tool, got.ChangeRequest, w)
			}
		}
	}
}

func TestRequestProjectURL(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/octo/app/pull/7":                  "https://github.com/octo/app",
		"https://gitlab.com/a/b/c/-/merge_requests/3":         "https://gitlab.com/a/b/c",
		"https://git.example.com/octo/app/pulls/5":            "https://git.example.com/octo/app",
		"https://github.com/octo/app/issues/7":                "",
		"https://bitbucket.org/team/app/pull-requests/2/diff": "https://bitbucket.org/team/app",
	} {
		if got := RequestProjectURL(address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}
