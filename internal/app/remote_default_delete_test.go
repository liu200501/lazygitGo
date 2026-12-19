package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestDeletingADefaultBranchIsExplainedFirst(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	remote := repository.Remote{Name: "origin", DefaultBranch: "main"}
	h.app.confirmDeleteRemoteBranch(remote, repository.RemoteBranch{Name: "main"})
	if h.app.confirm == nil || h.app.confirm.confirmLabel != "Delete anyway" || !strings.Contains(h.app.confirm.detail, "default branch") {
		t.Fatalf("no warning: %+v", h.app.confirm)
	}
	h.app.confirm = nil
	h.app.confirmDeleteRemoteBranch(remote, repository.RemoteBranch{Name: "topic"})
	if h.app.confirm == nil || h.app.confirm.confirmLabel != "Delete remote branch" {
		t.Fatalf("an ordinary branch: %+v", h.app.confirm)
	}
}

func TestRefusedDefaultBranchDeletionIsSaidPlainly(t *testing.T) {
	refused := errors.New("! [remote rejected] main (refusing to delete the current branch: refs/heads/main)")
	if got := remoteDeleteError(refused, "origin", "main").Error(); !strings.Contains(got, "default branch of origin") {
		t.Errorf("got %q", got)
	}
	other := errors.New("could not read from remote")
	if got := remoteDeleteError(other, "origin", "main"); got != other {
		t.Errorf("got %v", got)
	}
}
