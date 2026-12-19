package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Turned off, the panes show no tabs above a diff; zen mode keeps them, with
// its way out.
func TestDiffTabsCanBeTurnedOff(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.waitFor(t, "the diff", func() bool { _, ok := h.tester.Find("Zen mode"); return ok })
	if !h.tester.HasText("Open diffs") {
		t.Fatalf("no tabs by default: %q", h.texts())
	}
	h.app.settings.HideDiffTabs = true
	redraw()
	h.refresh()
	h.refresh()
	if h.tester.HasText("Open diffs") {
		t.Fatal("the tabs stay over the pane's diff")
	}
	if err := h.tester.Click("Zen mode"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if !h.tester.HasText("Open diffs") || !h.tester.HasText("Close zen mode") {
		t.Fatalf("zen mode lost its tabs or its way out: %q", h.texts())
	}
}

// Without the strip, a commit's Blame tab has a row of its own, or there
// would be no way back to the diff.
func TestBlameOfACommitFileWithoutDiffTabs(t *testing.T) {
	commitHash := "c2c2c2c2"
	h, calls := menuTestAppWithCalls(t)
	useRealCodeWorkspace(t, h, map[string]string{"one.txt": "current\n"})
	h.app.session = &codeBlameTestSession{
		fakeSession: fakeSession{calls: calls},
		lines:       []repository.BlameLine{{Hash: strings.Repeat("c", 40), Author: "Current", Text: "current"}},
		revisions: map[string]repository.RevisionBlame{
			commitHash + "\x00one.txt": {
				Content: "as committed\n",
				Lines:   []repository.BlameLine{{Hash: strings.Repeat("b", 40), Author: "Earlier", Subject: "Earlier change", Text: "as committed"}},
			},
		},
	}
	h.app.settings.HideDiffTabs = true
	h.press(t, sectionKeys[sectionHistory])
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })

	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Blame in a tab")
	waitForCodeDocument(t, h, "one.txt")
	h.refresh()
	h.refresh()
	if h.tester.HasText("Open diffs") || !h.tester.HasText("Blame-one.txt") || !h.tester.HasText("Close blame") {
		t.Fatalf("the Blame tab has no row of its own: %q", h.texts())
	}
	h.clickAndSettle(t, "Diff")
	if h.app.blameTabShown {
		t.Fatal("the row does not return to the diff")
	}
}
