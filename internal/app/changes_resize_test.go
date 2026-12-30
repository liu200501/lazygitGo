package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui/editor"
)

func TestStagedSectionHeightFollowsItsFiles(t *testing.T) {
	file := func(path string, staged bool) repository.File {
		if staged {
			return repository.File{Path: path, Status: "M ", Staged: true, Tracked: true}
		}
		return repository.File{Path: path, Status: " M", Unstaged: true, Tracked: true}
	}
	h, _ := changesTestApp(t, []repository.File{file("s1.txt", true), file("c.txt", false)})
	show := func(files ...repository.File) float32 {
		h.app.snapshot.Files = files
		h.refresh()
		h.tester.Frame()
		return h.app.changesTopHeight
	}
	one := show(file("s1.txt", true), file("c.txt", false))
	four := show(file("s1.txt", true), file("s2.txt", true), file("s3.txt", true), file("s4.txt", true), file("c.txt", false))
	if want := one + 3*(defaultListRowHeight+changeRowGap); four != want {
		t.Fatalf("height with four staged files = %v, want %v", four, want)
	}
	if again := show(file("s1.txt", true), file("c.txt", false)); again != one {
		t.Fatalf("height back at one staged file = %v, want %v", again, one)
	}
}

func TestSummaryKeepsTheKeyboardAfterAType(t *testing.T) {
	h := menuTestApp(t)
	h.app.showCommitForm = true
	h.refresh()
	if err := h.tester.Click("feat"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Type("add files")
	h.refresh()
	if h.app.commitSummary != "feat: add files" {
		t.Fatalf("summary after choosing a type = %q", h.app.commitSummary)
	}
}

// A right click on a folder must not offer the actions of the chosen file.
func TestFolderHasItsOwnMenu(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{{Path: "dir/a.txt", Status: " M", Unstaged: true, Tracked: true}})
	h.app.fileTreeMode = true
	h.refresh()
	if err := h.tester.RightClick("Collapse directory dir"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	menu := h.texts()
	if slices.Contains(menu, "Discard changes") || !slices.Contains(menu, "Discard folder") || !slices.Contains(menu, "Copy relative path") {
		t.Fatalf("menu of a folder: %q", menu)
	}
}

func TestDiscardingOneLineIsAskedInTheSingular(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil && h.app.diffPatch != "" })
	h.app.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1}, true)
	h.refresh()
	h.app.confirmDiscardSelectedLines()
	h.refresh()
	if !h.tester.HasText("Discard the selected line in changed.txt?") {
		t.Fatalf("question for one line: %q", h.texts())
	}
}

func TestLongErrorLeavesTheStatusButtonsInTheWindow(t *testing.T) {
	h, _ := changesTestAppIn(t, unstagedTrackedFile(), 720, 520)
	h.app.actionError = "apply patch: fatal: Dirty index: cannot apply patches (dirty: a/rather/long/path/to/some/file.txt)"
	h.refresh()
	button, ok := h.tester.Find("Command log")
	if !ok || button.X+button.W > 720 {
		t.Fatalf("command log button at %+v, found %v", button, ok)
	}
}

func TestShortPanelKeepsTheEmptyStagedLineUnderConflicts(t *testing.T) {
	files := []repository.File{
		{Path: "a.txt", Status: "UU", HasMergeConflicts: true, Tracked: true, Unstaged: true},
		{Path: "b.txt", Status: "UU", HasMergeConflicts: true, Tracked: true, Unstaged: true},
		{Path: "c.txt", Status: "UU", HasMergeConflicts: true, Tracked: true, Unstaged: true},
	}
	for height := float32(520); height <= 700; height += 20 {
		h, _ := changesTestAppIn(t, files, 1040, int(height))
		h.refresh()
		staged, _ := h.tester.Find("Staged Changes")
		empty, ok := h.tester.Find("No files here")
		changes, found := h.tester.Find("Changes sections")
		if !ok || !found {
			continue
		}
		// The staged section ends where the merge sections do, above Changes.
		end := changes.Y + h.app.changesTopHeight
		if h.app.changesTopHeight >= 140 && staged.Y < end && empty.Y+empty.H > end+0.5 {
			t.Errorf("height %v: the empty line ends at %v, below its section's %v", height, empty.Y+empty.H, end)
		}
	}
}

func TestMergeMessageLeavesWithTheMerge(t *testing.T) {
	a := &app{}
	merge := &repository.OperationState{Type: repository.OperationTypeMerge, IncomingSHA: "abc", MergeMessage: "Merge branch 'side'\n"}
	a.snapshot.OperationState = merge
	a.seedMergeMessage()
	a.snapshot.OperationState = nil
	a.seedMergeMessage()
	if a.commitSummary != "" {
		t.Fatalf("summary left after the merge: %q", a.commitSummary)
	}
	a.snapshot.OperationState = merge
	a.seedMergeMessage()
	a.commitSummary = "my own words"
	a.snapshot.OperationState = nil
	a.seedMergeMessage()
	if a.commitSummary != "my own words" {
		t.Fatalf("an edited message was dropped: %q", a.commitSummary)
	}
}
