package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A permission error from a clean offers to run the same command with sudo in a
// terminal, typed but not run.
func TestPermissionErrorOffersRunAsSudoInATerminal(t *testing.T) {
	h := menuTestApp(t)
	h.app.notifyError(&repository.PermissionError{Command: "git clean -fdx", Err: errString("clean: Permission denied")})
	var found *appToast
	for i := range h.app.pendingToasts {
		if h.app.pendingToasts[i].action == tr("Run as sudo") {
			found = &h.app.pendingToasts[i]
		}
	}
	if found == nil {
		t.Fatalf("no Run as sudo action in %+v", h.app.pendingToasts)
	}
	found.onAction()
	session := h.app.activeTerminal()
	if session == nil {
		t.Fatal("Run as sudo opened no terminal")
	}
	typed := session.pendingInput
	if session.pane != nil {
		t.Skip("the shell started at once; its input cannot be read back")
	}
	if typed != "sudo git clean -fdx" || strings.Contains(typed, "\r") || strings.Contains(typed, "\n") {
		t.Fatalf("typed %q; want the sudo line without Enter", typed)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
