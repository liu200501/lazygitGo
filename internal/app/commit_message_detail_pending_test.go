package app

import (
	"context"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestCommitMessageDividerUsesUserChosenHeight(t *testing.T) {
	session := &commitMessageDetailSession{read: func(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
		return repository.CommitMessage{Summary: commit.Subject, Description: "A short body."}, nil
	}}
	h, _ := commitMessageDetailHarness(t, sectionHistory, session)
	h.refresh()
	h.waitFor(t, "the short body", func() bool { return h.tester.HasText("A short body.") })
	h.refresh()
	h.refresh()
	before, found := h.tester.Find("Commit message")
	if !found {
		t.Fatal("the short commit body is missing")
	}
	height := h.app.commitDetailMessage.height
	grip := gripRect(t, h.tester, true)
	centerY := grip.Y + grip.H/2
	filesHeader, found := h.tester.Find("Commit files")
	if !found {
		t.Fatal("the changed-files header is missing")
	}
	topGap := centerY - (before.Y + before.H)
	bottomGap := filesHeader.Y - centerY
	if topGap < commitDetailsPaneGap/2-1 || bottomGap < commitDetailsPaneGap/2-1 {
		t.Fatalf("middle divider is pressed against the panes: top=%.1f bottom=%.1f, want about %.1f DIP on both sides",
			topGap, bottomGap, commitDetailsPaneGap/2)
	}
	dragVerticalPaneGrip(t, h.tester, ui.Rect{X: before.X, W: before.W}, before.Y+before.H, 160)
	chosen := h.app.commitDetailMessage.height
	if chosen <= height {
		t.Fatalf("the user could not enlarge an already-complete body: before=%v after=%v", height, chosen)
	}
	for range 3 {
		h.refresh()
		if h.app.commitDetailMessage.height != chosen {
			t.Fatalf("the outer divider changed the user's height without further dragging: chosen=%v after=%v", chosen, h.app.commitDetailMessage.height)
		}
	}
}
