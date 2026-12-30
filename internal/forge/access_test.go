package forge

import (
	"errors"
	"testing"
)

func TestExplainAccessSaysWhatToFix(t *testing.T) {
	for _, test := range []struct {
		provider Provider
		message  string
		hint     string
	}{
		{GitHub, "gh: Resource not accessible by personal access token (HTTP 403)", HintGitHubNoAccess},
		{GitLab, "glab: 403 Forbidden", HintGitLabNoAccess},
		{Gitea, "gitea: token does not have at least one of required scope(s), required=[write:repository] (HTTP 403)", HintGiteaNoAccess},
		{Gerrit, "gerrit: abandon not permitted (HTTP 403)", HintGerritNoAccess},
		{Gitea, "gitea: invalid token (HTTP 401)", HintSignInRejected},
		{GitHub, "gh: API rate limit exceeded (HTTP 403)", HintRateLimit},
		{GitHub, "gh: Head branch was modified (HTTP 409)", ""},
	} {
		err := explainAccess(test.provider, errors.New(test.message))
		var access *AccessError
		got := ""
		if errors.As(err, &access) {
			got = access.Hint
		}
		if got != test.hint {
			t.Errorf("%q: hint = %q, want %q", test.message, got, test.hint)
		}
	}
}
