package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func graphDragCommits() []repository.Commit {
	marks := func(refs ...repository.CommitRef) *repository.CommitMarks { return &repository.CommitMarks{Refs: refs} }
	return []repository.Commit{
		{Hash: "ccc", ShortHash: "ccc", Subject: "On the topic", Parents: []string{"aaa"}, Marks: marks(repository.CommitRef{Kind: repository.CommitRefBranch, Name: "topic"})},
		{Hash: "bbb", ShortHash: "bbb", Subject: "On main", Parents: []string{"aaa"}, Marks: marks(repository.CommitRef{Kind: repository.CommitRefBranch, Name: "main"})},
		{Hash: "ddd", ShortHash: "ddd", Subject: "On a remote", Parents: []string{"aaa"}, Marks: marks(repository.CommitRef{Kind: repository.CommitRefRemote, Name: "origin/other"})},
		{Hash: "aaa", ShortHash: "aaa", Subject: "The root"},
	}
}

func graphDragApp(t *testing.T) (*harness, *callRecorder, func(from, to string)) {
	t.Helper()
	h := menuTestApp(t)
	calls := &callRecorder{}
	snapshot := repository.Snapshot{Branch: "main", Commits: graphDragCommits(),
		Branches: []repository.Branch{{Name: "main", Head: true}, {Name: "topic"}}}
	h.app.session = fakeSession{snapshot: snapshot, calls: calls}
	h.app.snapshot = snapshot
	h.app.snapshotSeq++
	h.app.state = stateReady
	h.openSection(t, sectionGraph)
	// Every branch, not only the checked-out one.
	h.waitFor(t, "the graph", func() bool { return !h.app.graphFilter.loading })
	h.app.graphFilter = commitQuery{all: true, matches: graphDragCommits()}
	h.refresh()
	return h, calls, func(from, to string) {
		t.Helper()
		center := func(label string) ui.Point {
			r, ok := h.tester.Find(label)
			if label == "main" {
				// The header says it too: the label is on the commit's row.
				row, _ := h.tester.Find("On main")
				for _, node := range h.tester.AccessAll() {
					if node.Name == label && node.Bounds.X > row.X-200 && node.Bounds.Y > row.Y-30 && node.Bounds.Y < row.Y+30 {
						r = node.Bounds
					}
				}
			}
			if !ok {
				t.Fatalf("%q is not drawn: %q", label, h.texts())
			}
			return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		}
		h.tester.Drag(center(from), center(to))
		h.refresh()
	}
}

func TestDraggingABranchOntoTheCheckedOutOneMerges(t *testing.T) {
	h, calls, drag := graphDragApp(t)
	drag("topic", "On main")
	if h.app.confirm == nil || h.app.confirm.alternativeLabel != "Rebase instead" {
		t.Fatalf("confirmation = %+v", h.app.confirm)
	}
	hostedShot(t, "graph-drag-merge", h.tester)
	if calls.hasPrefix("merge:") {
		t.Fatalf("it did not ask first: %v", calls.all())
	}
	h.app.confirm.run()
	h.waitFor(t, "the merge", func() bool { return slices.Contains(calls.all(), "merge:topic") })
}

// Neither branch has to be checked out: the one that changes is, after a yes.
func TestDraggingBetweenAnyTwoBranches(t *testing.T) {
	h, calls, drag := graphDragApp(t)
	drag("main", "On the topic")
	if h.app.confirm == nil || h.app.confirm.message != "Merge main into topic?" || !strings.Contains(h.app.confirm.detail, "checks out topic first") {
		t.Fatalf("confirmation = %+v", h.app.confirm)
	}
	if calls.hasPrefix("checkout:") {
		t.Fatalf("it did not ask first: %v", calls.all())
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the merge", func() bool { return slices.Contains(calls.all(), "merge:main") })
	all := calls.all()
	if at := slices.Index(all, "checkout:topic"); at < 0 || at > slices.Index(all, "merge:main") {
		t.Fatalf("merged without checking topic out: %v", all)
	}

	h, calls, drag = graphDragApp(t)
	h.app.snapshot.Branch = "elsewhere"
	drag("On the topic", "On main")
	if err := h.tester.Click("Rebase instead"); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
	if h.app.confirm == nil || h.app.confirm.message != "Rebase topic onto main?" {
		t.Fatalf("the alternative asked %+v", h.app.confirm)
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the rebase", func() bool { return slices.Contains(calls.all(), "rebase-onto:main") })
	if !slices.Contains(calls.all(), "checkout:topic") {
		t.Fatalf("rebased without checking topic out: %v", calls.all())
	}
}

func TestDropsThatMeanNothing(t *testing.T) {
	h, calls, drag := graphDragApp(t)
	drag("topic", "The root")
	if !h.toldOf("Drop a branch on another branch", "") {
		t.Fatal("a drop on a commit without a branch says nothing")
	}
	drag("topic", "On the topic")
	if h.app.confirm != nil {
		t.Fatalf("a commit without another branch took a drop: %+v", h.app.confirm)
	}
	drag("topic", "On a remote")
	if h.app.confirm == nil || h.app.confirm.title != "Rebase Branch" || h.app.confirm.alternativeLabel != "" {
		t.Fatalf("a drop on a remote branch: %+v", h.app.confirm)
	}
	h.app.cancelConfirm()
	h.refresh()
	h.app.snapshot.Operation = "merge"
	drag("topic", "On main")
	if h.app.confirm != nil || calls.hasPrefix("merge:") {
		t.Fatalf("asked during a merge: %+v %v", h.app.confirm, calls.all())
	}
}

// Any part of the row drags its branch, and the row under it says what a drop
// would ask.
func TestDraggingTheWholeRow(t *testing.T) {
	h, calls, drag := graphDragApp(t)
	drag("On the topic", "On main")
	if h.app.confirm == nil || h.app.confirm.title != "Merge Branch" || calls.hasPrefix("merge:") {
		t.Fatalf("confirmation = %+v, calls %v", h.app.confirm, calls.all())
	}
	h.app.cancelConfirm()
	h.refresh()
	drag("On main", "On the topic")
	if h.app.confirm == nil || h.app.confirm.message != "Merge main into topic?" {
		t.Fatalf("confirmation = %+v", h.app.confirm)
	}
	h.app.cancelConfirm()
	h.refresh()
	topic, main := graphDragCommits()[0], graphDragCommits()[1]
	for _, test := range []struct {
		from, to repository.Commit
		want     string
	}{{topic, main, "Merge topic into main?"}, {main, topic, "Merge main into topic?"}, {topic, graphDragCommits()[2], "Rebase topic onto origin/other?"}, {topic, topic, ""}} {
		ref, _ := h.app.graphBranchOf(test.from)
		if got := h.app.graphDropHint(graphBranchDrag{ref: ref, commit: test.from.Hash}, test.to); got != test.want {
			t.Errorf("hint %q, want %q", got, test.want)
		}
	}
	// A plain click still chooses the row.
	if err := h.tester.Click("On a remote"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.selectedCommit != 2 || h.app.confirm != nil {
		t.Errorf("a click chose row %d", h.app.selectedCommit)
	}
	// Held over a row, for the picture.
	from, _ := h.tester.Find("On the topic")
	to, _ := h.tester.Find("On main")
	h.tester.PressButton(ui.Point{X: from.X + 5, Y: from.Y + 5}, 0, 1)
	h.tester.MoveTo(ui.Point{X: to.X + 5, Y: to.Y + 5})
	h.refresh()
	if !h.tester.HasText("Merge topic into main?") {
		t.Errorf("no hint under the pointer: %q", h.texts())
	}
	hostedShot(t, "graph-drag-hint", h.tester)
	// Past the last row there is nothing to merge into, and nothing is said.
	h.tester.MoveTo(ui.Point{X: to.X + 5, Y: to.Y + 400})
	h.refresh()
	if h.tester.HasText("Merge topic into main?") {
		t.Error("the hint stays after the row is left")
	}
	h.tester.MoveTo(ui.Point{X: to.X + 5, Y: to.Y + 5})
	h.refresh()
	h.tester.ReleaseButton(ui.Point{X: to.X + 5, Y: to.Y + 5}, 0)
}

// The copy of a chosen row that follows the pointer keeps the ground its text is
// read on, in the Graph and in the Editor's tree.
func TestDraggedRowsAreCards(t *testing.T) {
	held := func(t *testing.T, h *harness, label, shot string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("%v: %q", err, h.texts())
		}
		h.refresh()
		h.finishFrames()
		row, _ := h.tester.Find(label)
		from := ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}
		to := ui.Point{X: from.X + 20, Y: from.Y + 320}
		h.tester.PressButton(from, 0, 1)
		h.tester.MoveTo(to)
		h.refresh()
		hostedShot(t, shot, h.tester)
		image := h.tester.Image()
		scale := float32(image.Bounds().Dx()) / 1280
		// The middle of the row, near its top: its ground and nothing else.
		x, y := int(to.X*scale), int((to.Y-row.H/2+4)*scale)
		r, g, b, _ := image.At(x, y).RGBA()
		if b>>8 < 150 || b <= r {
			t.Errorf("%s: the card has no accent ground: %d %d %d", shot, r>>8, g>>8, b>>8)
		}
		h.tester.ReleaseButton(to, 0)
	}
	t.Run("graph", func(t *testing.T) {
		h, _, _ := graphDragApp(t)
		held(t, h, "On the topic", "graph-drag-card")
	})
	t.Run("editor", func(t *testing.T) {
		h := menuTestApp(t)
		useRealCodeWorkspace(t, h, map[string]string{"source/note.txt": "note\n", "a.txt": "a\n"})
		h.refresh()
		held(t, h, "a.txt", "editor-drag-card")
	})
}
