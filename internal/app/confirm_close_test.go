package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestConfirmCloseButtonIsInTheCorner(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.askConfirm(confirmRequest{title: "Review", message: "Do it?", confirmLabel: "Proceed", destructive: true, run: func() {}})
	h.refresh()
	panel, ok := h.tester.AccessByRole(ui.RoleDialog, "Review")
	closeButton, found := h.tester.AccessNamed("Close")
	if !ok || !found {
		t.Fatalf("panel=%v close=%v", ok, found)
	}
	b, c := panel.Bounds, closeButton.Bounds
	if c.X+c.W > b.X+b.W || c.X < b.X+b.W-80 || c.Y < b.Y || c.Y > b.Y+60 {
		t.Fatalf("close button is not in the panel's top right: panel %+v close %+v", b, c)
	}
}
