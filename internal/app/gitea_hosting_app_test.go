package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestGiteaPullRequestRendersReview(t *testing.T) {
	const base = "{repository}/pulls/12"
	const user = `{"login":"reviewer","avatar_url":"https://gitea.example.com/avatars/r"}`
	const pull = `{"number":12,"title":"Update the project","body":"Review description","state":"open","mergeable":true,
		"html_url":"https://gitea.example.com/team/project/pulls/12","user":{"login":"author"},
		"head":{"ref":"feature","sha":"abcdef","repo":{"full_name":"team/project"}},
		"base":{"ref":"main","sha":"012345","repo":{"full_name":"team/project"}},"requested_reviewers":[` + user + `]}`
	assertBitbucketReviewRenders(t, repository.GiteaTool, map[string]string{
		"{repository}/pulls":                 `[` + pull + `]`,
		base:                                 pull,
		base + "/files":                      `[{"filename":"review.txt","status":"changed","additions":1,"deletions":1}]`,
		base + ".diff":                       bitbucketReviewDiff,
		base + "/commits":                    `[{"sha":"abcdef","commit":{"message":"Update review file","author":{"name":"author"}}}]`,
		"{repository}/issues/12/comments":    `[{"id":1,"body":"Review comment","user":` + user + `}]`,
		base + "/reviews":                    `[]`,
		"version":                            `{"version":"1.24.0"}`,
		"{repository}/commits/abcdef/status": `{"statuses":[{"context":"Project build","status":"failure","description":"Tests failed"}]}`,
	})
}
