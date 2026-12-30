package app

import (
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

// A token that may only read says so where the comment box would be, and leads
// to the settings that hold it.
func TestReadOnlyTokenSaysWhyThereIsNoCommentBox(t *testing.T) {
	h, _ := actionTestApp(t)
	cr := &h.app.changeRequests
	cr.items[0].Provider = forge.GitLab
	cr.detail = &forge.Detail{Discussions: []forge.Discussion{{Author: "octo", Body: "assigned to someone", System: true}}}
	h.refresh()
	h.refresh()
	if !h.tester.HasText("Post comment") || h.tester.HasText(forge.HintGitLabReadOnly) {
		t.Fatalf("a token that may write has no comment box: %q", h.texts())
	}
	// Only the token's rights change: the open page has to notice.
	cr.readOnly = forge.HintGitLabReadOnly
	h.refresh()
	h.refresh()
	if h.tester.HasText("Post comment") || !h.tester.HasText(forge.HintGitLabReadOnly) {
		t.Fatalf("no reason in place of the comment box: %q", h.texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "request-locked", h.tester)
	}
	if err := h.tester.Click("Git setup"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.hostingAccess.open {
		t.Fatal("the Git setup did not open")
	}
}
