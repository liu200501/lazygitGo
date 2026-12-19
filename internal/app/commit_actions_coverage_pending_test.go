package app

import (
	"testing"
)

// The commands that act on the app's own state, rather than on the repository,
// still do their job: copy, mark a base, select for a batch, and Custom Patch.
func TestCommitMenuCommandsThatActOnAppState(t *testing.T) {
	t.Run("copy commit hash", func(t *testing.T) {
		h, _ := historyHarness(t)
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Copy commit hash")
		if got := h.tester.Clipboard(); got != coverageHash {
			t.Fatalf("clipboard = %q, want the full commit hash %q", got, coverageHash)
		}
	})
	t.Run("toggle batch selection", func(t *testing.T) {
		h, _ := historyHarness(t)
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Toggle batch selection")
		if !h.app.commitSelection[coverageHash] || !h.app.commitSelectionMode {
			t.Fatalf("the commit was not selected for a batch: %v", h.app.commitSelection)
		}
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Toggle batch selection")
		if h.app.commitSelection[coverageHash] {
			t.Fatal("toggling twice left the commit selected")
		}
	})
	t.Run("mark a base, open the rebase todo, and cancel the mark", func(t *testing.T) {
		h, _ := historyHarness(t)
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Mark as base commit for rebase")
		if h.app.markedBaseCommit.Hash != coverageHash {
			t.Fatalf("marked base = %q, want %q", h.app.markedBaseCommit.Hash, coverageHash)
		}
		h.rightClick(t, coverageCommit)
		h.requireMenuLabels(t, "Cancel marked base commit", "Open Rebase TODO")
		h.chooseMenuItem(t, "Open Rebase TODO")
		if !h.app.rebaseModalOpen {
			t.Fatal("Open Rebase TODO did not open the Rebase TODO dialog")
		}
		h.app.closeRebaseModal()
		h.refresh()
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Cancel marked base commit")
		if h.app.markedBaseCommit.Hash != "" {
			t.Fatalf("the mark survived Cancel: %q", h.app.markedBaseCommit.Hash)
		}
	})
	t.Run("add all files to Custom Patch, then review it", func(t *testing.T) {
		h, calls := historyHarness(t)
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Add all files to Custom Patch")
		h.waitFor(t, "the files to be added", func() bool { return len(h.app.customPatch.entries) == 2 })
		for _, call := range []string{"commit-files:" + coverageHash, "commit-file-patch:" + coverageHash + ":one.txt", "commit-file-patch:" + coverageHash + ":two.txt"} {
			if !calls.has(call) {
				t.Fatalf("Custom Patch never asked for %q: %q", call, calls.all())
			}
		}
		h.rightClick(t, coverageCommit)
		h.chooseMenuItem(t, "Review Custom Patch")
		if !h.app.customPatch.open {
			t.Fatal("Review Custom Patch did not open the builder")
		}
	})
}
