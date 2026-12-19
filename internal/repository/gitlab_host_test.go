package repository

import "testing"

func TestGitlabRepoOverride(t *testing.T) {
	scp := []string{"git@git.corp.example.com:group/sub/project.git"}
	for name, c := range map[string]struct {
		environment, remotes []string
		want                 string
	}{
		"host differs":       {[]string{"GITLAB_HOST=gitlab.corp.example.com"}, scp, "GITLAB_REPO=https://gitlab.corp.example.com/group/sub/project"},
		"host with a scheme": {[]string{"GITLAB_HOST=http://gitlab.local/"}, []string{"https://git.local/group/project.git"}, "GITLAB_REPO=http://gitlab.local/group/project"},
		"host matches":       {[]string{"GITLAB_HOST=git.corp.example.com"}, scp, ""},
		"a later remote matches": {[]string{"GITLAB_HOST=gitlab.com"},
			append(append([]string{}, scp...), "git@gitlab.com:group/project.git"), ""},
		"repository named": {[]string{"GITLAB_HOST=other", "GITLAB_REPO=a/b"}, scp, ""},
		"no host":          {[]string{"PATH=/bin"}, scp, ""},
		"local remote":     {[]string{"GITLAB_HOST=gitlab.example.com"}, []string{"/srv/git/project.git"}, ""},
	} {
		if got := gitlabRepoOverride(c.environment, c.remotes); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
