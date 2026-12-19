package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestStashSelectedLinesUsesOnlyTheirIndependentChanges(t *testing.T) {
	h, calls := twoHunkChangesApp(t, unstagedTrackedFile())
	h.app.startLineSelection()
	h.refresh()
	clickDiffLine(t, h, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	clickDiffLine(t, h, editor.DiffLineRange{Side: editor.DiffNew, Start: 5, End: 5})
	if err := h.tester.Click("Stash selected lines"); err != nil {
		t.Fatal(err)
	}
	if !h.app.showStashForm || h.app.stashPatch == "" {
		t.Fatal("selected-line stash did not open its scoped form")
	}
	if !h.tester.HasText("Save only the selected lines to restore them later.") {
		t.Fatalf("form does not identify selected-line scope: %q", h.texts())
	}
	if err := h.tester.Click("Stash message"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("two changes")
	if err := h.tester.Click("Stash changes"); err != nil {
		t.Fatal(err)
	}
	h.expectNoConfirmForTest(t)
	h.waitFor(t, "selected lines stashed", func() bool { return findCall(calls, "stash-patch:two changes:") != "" })
	call := findCall(calls, "stash-patch:two changes:")
	if !strings.Contains(call, "+TWO") || !strings.Contains(call, "+ten and a half") || strings.Contains(call, "+FOUR") {
		t.Fatalf("stash patch has more than the two selected changes:\n%s", call)
	}
	h.settle(t)
	if h.app.showStashForm || h.app.stashPatch != "" {
		t.Fatal("successful selected-line stash left stale form scope")
	}
}

func TestStashSelectedFileKeepsScopeThroughConfirmation(t *testing.T) {
	h, calls := twoHunkChangesApp(t, unstagedTrackedFile())
	change, ok := h.app.selectedChange()
	if !ok {
		t.Fatal("no changed file")
	}
	h.app.openSelectedFileStash(change.file)
	h.refresh()
	if !h.tester.HasText("Save only the selected file to restore it later.") {
		t.Fatalf("form does not identify selected-file scope: %q", h.texts())
	}
	if err := h.tester.Click("Stash message"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("one file")
	if err := h.tester.Click("Stash changes"); err != nil {
		t.Fatal(err)
	}
	h.expectNoConfirmForTest(t)
	h.waitFor(t, "selected file stashed", func() bool {
		return calls.has("stash-files:one file:changed.txt:false")
	})
	if len(calls.all()) == 0 || calls.has("stash") {
		t.Fatalf("selected-file stash used the whole-tree action: %#v", calls.all())
	}
}

func TestStashOnlyUnstagedLineUsesPatchOnPartiallyStagedFile(t *testing.T) {
	const diff = "diff --git a/changed.txt b/changed.txt\n--- a/changed.txt\n+++ b/changed.txt\n@@ -1 +1,2 @@\n staged\n+picked\n\\ No newline at end of file\n"
	h, calls := changesHunkApp(t, []repository.File{{Path: "changed.txt", Status: "MM", Staged: true, Unstaged: true, Tracked: true}}, diff)
	h.app.selectedFile = changeRowIndex(h.app.changeRows, "changed.txt", false)
	h.app.resetFileDiff()
	h.refresh()
	h.waitFor(t, "unstaged diff", func() bool { return h.app.diffKind == "Unstaged" && h.app.diffState != nil })
	h.app.startLineSelection()
	h.refresh()
	clickDiffLine(t, h, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	if err := h.tester.Click("Stash selected lines"); err != nil {
		t.Fatal(err)
	}
	if !h.tester.HasText("Save only the selected lines to restore them later.") {
		t.Fatalf("form lost the selected-line scope: %q", h.texts())
	}
	if err := h.tester.Click("Stash message"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("one line")
	if err := h.tester.Click("Stash changes"); err != nil {
		t.Fatal(err)
	}
	h.expectNoConfirmForTest(t)
	h.waitFor(t, "stash action", func() bool { return findCall(calls, "stash-") != "" })
	if got := findCall(calls, "stash-"); got != "stash-patch:one line:"+diff {
		t.Fatalf("stash action = %q", got)
	}
	h.settle(t)
}
