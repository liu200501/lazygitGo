package sshworkspace

import "testing"

func TestUntrustedPathInGitsWords(t *testing.T) {
	for output, want := range map[string]string{
		"fatal: detected dubious ownership in repository at '/srv/my app'\nTo add an exception": "/srv/my app",
		"fatal: unsafe repository ('/srv/app' is owned by someone else)":                        "/srv/app",
		"fatal: not a git repository": "",
	} {
		got := ""
		if found := untrustedPath.FindStringSubmatch(output); found != nil {
			got = found[1]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", output, got, want)
		}
	}
}
