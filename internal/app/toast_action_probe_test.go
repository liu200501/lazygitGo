package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestDivergedPullToastRebaseOpensConfirmation(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.notifyError(repository.ErrPullDiverged)
	if len(h.app.pendingToasts) == 0 {
		t.Fatal("no toast queued")
	}
	toast := h.app.pendingToasts[0]
	var rebase func()
	for _, extra := range toast.moreActions {
		if extra.label == "Rebase" {
			rebase = extra.onAction
		}
	}
	if rebase == nil {
		t.Fatal("no Rebase action")
	}
	rebase()
	if h.app.confirm == nil {
		t.Fatalf("Rebase opened no confirmation (busy=%v session=%v)", h.app.actionBusy, h.app.session != nil)
	}
}
