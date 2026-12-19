package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCompareCommitDetailMaximizesWithoutBindingHandlesTwice(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.openCompare()
	h.app.compare.appliedFrom, h.app.compare.appliedTo = "HEAD~1", "HEAD"
	h.app.compare.files = []repository.CommitFile{}
	h.app.setCompareCommits(repository.CommitComparison{
		Ahead: []repository.Commit{{Hash: "abc1234abc", ShortHash: "abc1234", Subject: "Add the thing"}},
	})
	h.tester.Resize(1280, 900)
	h.refresh()
	h.refresh()

	if err := h.tester.Click("Maximize"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if !h.app.compare.detailMax {
		t.Fatal("Maximize did not open the full-size view")
	}
	if !slices.Contains(h.texts(), "Shown in the full-size view.") {
		t.Errorf("the pane should step aside while the modal is open: %q", h.texts())
	}
	if err := h.tester.Click("Close"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if h.app.compare.detailMax {
		t.Fatal("Close did not close the full-size view")
	}
}
