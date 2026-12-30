package repository

import "testing"

func TestWSLRepoOverride(t *testing.T) {
	remotes := []string{"/tmp/local.git", "git@github.com:o/r.git"}
	for _, test := range []struct {
		program string
		env     []string
		want    string
	}{
		{"gh", nil, "GH_REPO=github.com/o/r"},
		{"glab", nil, "GITLAB_REPO=https://github.com/o/r"},
		{"gh", []string{"GH_REPO=a/b"}, ""},
	} {
		if got := wslRepoOverride(test.program, test.env, remotes); got != test.want {
			t.Errorf("%s %v: %q", test.program, test.env, got)
		}
	}
}
