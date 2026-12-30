package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangesHeaderTitleTogglesFileList(t *testing.T) {
	a := newApp(nil)
	tt := ui.NewTester(func() {
		ui.DynamicOn(live(func() bool { return a.changesExpanded }), func(open bool) {
			a.changeHeaderRow("Changes", nil, func() int { return 66 }, open, changeSectionChanges)
		})
	}, 330, 100)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	title, ok := tt.Find("Changes")
	if !ok {
		t.Fatal("the Changes header is missing")
	}
	tt.ClickAt(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
	redraw()
	tt.Frame()
	if a.changesExpanded {
		t.Fatal("clicking the Changes title did not hide the file list")
	}
	if err := tt.Click("Expand Changes"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !a.changesExpanded {
		t.Fatal("the header did not restore the file list")
	}
}

// With several conflicts and one staged file, a folded Changes section is
// only a footer header. Merge, not an empty bottom pane, receives its height.
func TestMergeReclaimsHeightWhenChangesIsFolded(t *testing.T) {
	withoutFolderFolding(t)
	files := []repository.File{{Path: "auto-merge.txt", Status: "M ", Staged: true, Tracked: true}}
	for _, path := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "f.txt", "g.txt"} {
		files = append(files, repository.File{
			Path: "conflict-lab/text/" + path, Status: "UU", Unstaged: true, HasMergeConflicts: true,
		})
	}
	h, _ := changesTestApp(t, files)
	h.app.fileTreeMode = true
	h.app.changesExpanded = false
	h.app.mergeExpanded = true
	h.app.stagedExpanded = true
	for range 3 {
		h.refresh()
	}

	body, ok := h.tester.Find("Changes sections")
	if !ok {
		t.Fatalf("the sections have no body: %q", h.texts())
	}
	mergeHeader, _ := h.tester.Find("Merge Changes")
	stagedHeader, _ := h.tester.Find("Staged Changes")
	mergeSpan := stagedHeader.Y - mergeHeader.Y
	if mergeSpan <= body.H*0.55 {
		t.Errorf("Merge occupies only %.1f of %.1f DIPs while Changes is folded", mergeSpan, body.H)
	}
}

// A merge line left where the user dragged it in a taller window still leaves
// the staged section its first row when the window shrinks under it.
func TestADraggedMergeLineKeepsTheStagedRowVisible(t *testing.T) {
	h, _ := changesTestAppIn(t, []repository.File{
		{Path: "conflict-a.txt", Status: "UU", Unstaged: true, HasMergeConflicts: true},
		{Path: "conflict-b.txt", Status: "UU", Unstaged: true, HasMergeConflicts: true},
		{Path: "staged.txt", Status: "M ", Staged: true, Tracked: true},
	}, 1040, 700)
	for range 3 {
		h.refresh()
	}
	// The line was dragged to the bottom of a window that no longer exists.
	h.app.mergeAuto = false
	h.app.mergeHeight = 1000
	for range 2 {
		h.refresh()
	}

	body, ok := h.tester.Find("Changes sections")
	if !ok {
		t.Fatalf("the sections have no split: %q", h.texts())
	}
	staged, ok := h.tester.Find("staged.txt")
	if !ok {
		t.Fatalf("the staged row is not drawn: %q", h.texts())
	}
	// The row keeps its own height rather than the sliver the pane has left.
	if staged.H < defaultListRowHeight/2 {
		t.Fatalf("the staged row is %v DIPs tall: the drag squeezed it out", staged.H)
	}
	if top := body.Y + h.app.changesTopHeight; staged.Y+staged.H > top+0.5 {
		t.Fatalf("the staged row ends at %v, past the line at %v: the drag squeezed it out",
			staged.Y+staged.H, top)
	}
}

// A conflict list and the staged files under it are separated by a line that
// drags, also while Changes is folded, and a short conflict list leaves the
// rest of the room to the staged files rather than a blank band.
func TestMergeAndStagedHaveADividerWhileChangesIsFolded(t *testing.T) {
	files := []repository.File{
		{Path: "one.txt", Status: "A ", Staged: true, Tracked: true},
		{Path: "two.txt", Status: "M ", Staged: true, Tracked: true},
		{Path: "three.txt", Status: "M ", Staged: true, Tracked: true},
		{Path: "conflict.txt", Status: "UU", Unstaged: true, HasMergeConflicts: true},
	}
	h, _ := changesTestApp(t, files)
	h.app.changesExpanded = false
	h.app.mergeExpanded = true
	h.app.stagedExpanded = true
	for range 3 {
		h.refresh()
	}
	count := func(texts []string) int {
		n := 0
		for _, text := range texts {
			if text == "Drag to resize" {
				n++
			}
		}
		return n
	}
	// The same panel without a conflict is the baseline of other dividers.
	base, _ := changesTestApp(t, files[:3])
	base.app.changesExpanded = false
	base.app.stagedExpanded = true
	for range 3 {
		base.refresh()
	}
	if count(h.texts()) <= count(base.texts()) {
		t.Fatalf("no divider between Merge Changes and Staged Changes (%d vs %d without the conflict)", count(h.texts()), count(base.texts()))
	}
	body, _ := h.tester.Find("Changes sections")
	mergeHeader, _ := h.tester.Find("Merge Changes")
	stagedHeader, _ := h.tester.Find("Staged Changes")
	if span := stagedHeader.Y - mergeHeader.Y; span > body.H*0.5 {
		t.Fatalf("a single conflict takes %.1f of %.1f DIPs and leaves the staged files a sliver", span, body.H)
	}
}
