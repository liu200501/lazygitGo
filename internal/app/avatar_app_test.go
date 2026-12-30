package app

import (
	"testing"
)

func TestHistoryRowsShowAuthorAvatars(t *testing.T) {
	h, _ := historyHarness(t)
	// The fixture's commits are Ada's, so every row's avatar holds an A.
	if !containsText(h.texts(), "A") {
		t.Fatalf("History rows show no author initial: %q", h.texts())
	}
	// The detail pane names the author beside their avatar.
	if !containsText(h.texts(), "Ada <ada@example.com>") {
		t.Fatalf("the commit detail misses the author line: %q", h.texts())
	}
}

// The author picture follows its setting as it is changed, without the page
// being rebuilt.
func TestAuthorAvatarFollowsItsSettingAtOnce(t *testing.T) {
	h, _ := historyHarness(t)
	label := authorLabel("Ada", "ada@example.com")
	before, ok := h.tester.Find(label)
	if !ok {
		t.Fatalf("no author avatar in the history rows: %q", h.texts())
	}
	h.app.settings.AvatarSize = 18
	h.app.settingsChanged()
	h.refresh()
	h.tester.Frame()
	after, ok := h.tester.Find(label)
	if !ok {
		t.Fatal("the avatar went away when its size changed")
	}
	if after.W >= before.W-4 || after.W < 17 || after.W > 19 {
		t.Fatalf("avatar width %v -> %v, want it to shrink to 18", before.W, after.W)
	}
}
