package repository

import "testing"

// Of everything a PUT could replace and a DELETE remove, the app may only touch
// what belongs to a pull request or an issue, and a file by a new commit.
func TestGiteaReplacesAndDeletesOnlyWhatIsListed(t *testing.T) {
	for endpoint, allowed := range map[[2]string]bool{
		{"DELETE", "{repository}/issues/comments/3"}:            true,
		{"DELETE", "{repository}/pulls/1/reviews/2/comments/3"}: true,
		{"DELETE", "{repository}/pulls/1/reviews/2"}:            true,
		{"DELETE", "{repository}/pulls/1/requested_reviewers"}:  true,
		{"DELETE", "{repository}/pulls/1/merge"}:                true,
		{"DELETE", "{repository}/issues/3/labels/7"}:            true,
		{"DELETE", "{repository}/issues/3/labels"}:              false,
		{"DELETE", "{repository}/labels/7"}:                     false,
		{"DELETE", "{repository}"}:                              false,
		{"DELETE", "{repository}/branches/main"}:                false,
		{"DELETE", "{repository}/issues/3"}:                     false,
		{"DELETE", "{repository}/pulls/1"}:                      false,
		{"DELETE", "{repository}/contents/a.go"}:                false,
		{"DELETE", "{repository}/issues/comments/3/../../.."}:   false,
		{"PUT", "{repository}/contents/dir/a%20b.go"}:           true,
		{"PUT", "repos/someone/fork/contents/a.go"}:             true,
		{"PUT", "{repository}/issues/3/labels"}:                 true,
		{"PUT", "{repository}/contents/../topics/x"}:            false,
		{"PUT", "{repository}/contents/.."}:                     false,
		{"PUT", "{repository}/topics"}:                          false,
		{"PUT", "repos/someone/fork/collaborators/me"}:          false,
		{"PUT", "user/starred/someone/fork"}:                    false,
	} {
		_, err := parseGiteaArguments([]string{"api", "--method", endpoint[0], endpoint[1]})
		if (err == nil) != allowed {
			t.Errorf("%v: err = %v, want allowed %v", endpoint, err, allowed)
		}
	}
}

func TestGerritReplacesAndDeletesOnlyWhatIsListed(t *testing.T) {
	for endpoint, allowed := range map[[2]string]bool{
		{"PUT", "changes/25/message"}:            true,
		{"DELETE", "changes/25/edit"}:            true,
		{"DELETE", "changes/25"}:                 false,
		{"PUT", "changes/25/topic"}:              false,
		{"DELETE", "projects/app/branches/main"}: false,
		{"PUT", "accounts/self/password.http"}:   false,
	} {
		_, err := parseGerritArguments([]string{"api", "--method", endpoint[0], endpoint[1]})
		if (err == nil) != allowed {
			t.Errorf("%v: err = %v, want allowed %v", endpoint, err, allowed)
		}
	}
}
