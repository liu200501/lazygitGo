package app

import (
	"errors"
	"testing"
)

// A repository no hosting service is set up for gets advice, not an error.
func TestUnsupportedHostIsANoticeNotAnError(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.failChangeRequests(errors.New("pull request actions support GitHub (gh), GitLab (glab), Bitbucket and Gitea repositories; configure one of those remotes"))
	if a.changeRequests.errorTitle != "Git hosting setup required" {
		t.Errorf("panel title = %q", a.changeRequests.errorTitle)
	}
	if len(a.pendingToasts) != 1 || a.pendingToasts[0].kind != "info" || a.pendingToasts[0].title != "Set up Git hosting" {
		t.Fatalf("toasts = %+v", a.pendingToasts)
	}
}
