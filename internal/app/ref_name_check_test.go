package app

import "testing"

func TestRefNameProblemFollowsGitsRules(t *testing.T) {
	for _, name := range []string{"main", "feature/my-branch", "fix_1.2", "release/1.0.0", "ünï", ""} {
		if got := refNameProblem(name); got != "" {
			t.Errorf("%q is a fine branch name, got problem %q", name, got)
		}
	}
	for _, name := range []string{
		"bad name", "-x", "/x", "x/", "a//b", "a..b", "x.", "x.lock", "a/.b", "a@{b", "@", "a~b", "a^b", "a:b", "a?b", "a*b", "a[b", `a\b`, "tab\tname",
	} {
		if refNameProblem(name) == "" {
			t.Errorf("%q is not a valid branch name but no problem was reported", name)
		}
	}
}
