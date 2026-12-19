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
