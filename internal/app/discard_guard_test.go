package app

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func essentialLevel(t *testing.T) {
	t.Helper()
	previous := repository.CurrentSafetyLevel()
	t.Cleanup(func() { repository.SetSafetyLevel(previous) })
	repository.SetSafetyLevel(repository.SafetyEssential)
}

func askedDetail(t *testing.T, h *harness) string {
	t.Helper()
	h.refresh()
	if h.app.confirm == nil {
		t.Fatal("nothing was asked")
	}
	return h.app.confirm.detail
}

// Text another program wrote while the question was open was never shown, so
// the confirmed discard leaves everything and names the file.
func TestDiscardStopsWhenAFileChangedWhileAsking(t *testing.T) {
	h, calls := changesTestApp(t, sectionedFiles())
	var looks atomic.Int32
	calls.stamps = func() repository.FileStamps {
		if looks.Add(1) == 1 {
			return repository.FileStamps{"work.txt": "as asked", "both.txt": "same"}
		}
		return repository.FileStamps{"work.txt": "newer", "both.txt": "same"}
	}
	if err := h.tester.Click("Discard all changes"); err != nil {
		t.Fatal(err)
	}
	askedDetail(t, h)
	h.waitFor(t, "the files to be looked at", func() bool { return looks.Load() == 1 })
	if err := h.tester.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the refusal", func() bool {
		return slices.ContainsFunc(h.texts(), func(text string) bool {
			return strings.Contains(text, "work.txt changed after you were asked")
		})
	})
	if sent := findCall(calls, "discard"); sent != "" {
		t.Fatalf("discarded anyway: %s", sent)
	}
}

// Discarding from a row of the unstaged list keeps what is staged; the staged
// row's own question still covers both.
func TestDiscardOnAnUnstagedRowKeepsTheStagedPart(t *testing.T) {
	essentialLevel(t)
	h, calls := changesTestApp(t, sectionedFiles())
	both := sectionedFiles()[0]
	h.app.confirmDiscardChange(changeRow{file: both})
	detail := askedDetail(t, h)
	if !strings.Contains(detail, "What is staged stays") || !strings.Contains(detail, "keeps a copy for 7 days") {
		t.Fatalf("detail: %q", detail)
	}
	if err := h.tester.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the discard", func() bool { return calls.has("discard-unstaged:both.txt") })
	h.settle(t)
	if calls.has("discard:both.txt") {
		t.Fatal("the staged part was discarded too")
	}
	h.app.confirmDiscardChange(changeRow{file: both, staged: true})
	if detail := askedDetail(t, h); strings.Contains(detail, "What is staged stays") {
		t.Fatalf("the staged row promises to keep the staged part: %q", detail)
	}
}

// With a search in the box, Discard all takes the files shown and says how
// many others stay.
func TestDiscardAllTakesOnlyTheFilesASearchShows(t *testing.T) {
	h, calls := changesTestApp(t, sectionedFiles())
	h.app.fileSearch = "work"
	h.app.changed()
	h.refresh()
	h.app.confirmDiscardAllChanges()
	if detail := askedDetail(t, h); !strings.Contains(detail, "Files the list does not show stay as they are: 3") {
		t.Fatalf("detail: %q", detail)
	}
	if err := h.tester.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the discard", func() bool { return calls.has("discard:work.txt") })
	h.settle(t)
	for _, path := range []string{"both.txt", "staged.txt", "untracked.txt"} {
		if calls.has("discard:"+path) || calls.has("discard-unstaged:"+path) {
			t.Errorf("%s is hidden and was discarded", path)
		}
	}
}

func TestDiscardAllMentionsUnsavedTextAndHiddenUntrackedFiles(t *testing.T) {
	h, calls := changesTestApp(t, sectionedFiles())
	h.app.code.documents = map[string]*codeDocument{}
	h.app.code.documents["work.txt"] = &codeDocument{path: "work.txt", state: &editor.State{Buffer: editor.NewBuffer("saved")}}
	h.app.code.documents["work.txt"].state.Buffer.Edit(editor.Edit{Text: "typed "})
	if !codeDocumentModified(h.app.code.documents["work.txt"]) {
		t.Fatal("the fixture has no unsaved text")
	}
	h.app.ignoreUntracked = true
	h.app.confirmDiscardAllChanges()
	detail := askedDetail(t, h)
	if !strings.Contains(detail, "Your unsaved edits are discarded too") {
		t.Fatalf("no word of the unsaved text: %q", detail)
	}
	if !strings.Contains(detail, "Files the list does not show stay as they are: 2") {
		t.Fatalf("detail: %q", detail)
	}
	if err := h.tester.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the discard", func() bool { return calls.has("discard-unstaged:work.txt") })
	h.settle(t)
	if calls.has("discard:untracked.txt") || calls.has("discard-unstaged:untracked.txt") {
		t.Fatal("a hidden untracked file was deleted")
	}
}

func TestDiscardTextsFollowTheJournalLevel(t *testing.T) {
	essentialLevel(t)
	for level, want := range map[repository.SafetyLevel]string{
		repository.SafetyOff: "the Safety Journal is off", repository.SafetyEssential: "Safety Journal keeps a copy for 7 days", repository.SafetyFull: "kept for 7 days",
	} {
		repository.SetSafetyLevel(level)
		if got := discardCopyDetail(discardFileKept, discardCopied, discardFileLost); !strings.Contains(got, want) {
			t.Errorf("level %d: %q", level, got)
		}
	}
}
