package app

import "testing"

func TestForkRemoteURL(t *testing.T) {
	cases := []struct{ base, owner, want string }{
		{"https://github.com/upstream/repo.git", "me", "https://github.com/me/repo.git"},
		{"git@github.com:upstream/repo.git", "me", "git@github.com:me/repo.git"},
		{"ssh://git@host.example/upstream/repo", "me", "ssh://git@host.example/me/repo"},
		{"https://gitlab.com/group/sub/repo.git", "me", "https://gitlab.com/me/repo.git"},
	}
	for _, c := range cases {
		got, ok := forkRemoteURL(c.base, c.owner)
		if !ok || got != c.want {
			t.Errorf("forkRemoteURL(%q,%q) = %q,%v; want %q", c.base, c.owner, got, ok, c.want)
		}
	}
	for _, bad := range [][2]string{{"/srv/git/repo.git", "me"}, {"https://github.com/repo", "me"}, {"https://github.com/a/b", "a b"}, {"https://github.com/a/b", ""}} {
		if got, ok := forkRemoteURL(bad[0], bad[1]); ok {
			t.Errorf("forkRemoteURL(%q,%q) = %q; want no result", bad[0], bad[1], got)
		}
	}
}
