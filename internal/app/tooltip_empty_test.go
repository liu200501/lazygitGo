package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommitTooltipFollowsRapidHoverBetweenActions(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's details", func() bool { return h.app.commitDiffState != nil })
	if err := h.tester.Hover("Copy commit hash"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	if !h.tester.HasText("Copy the full commit hash") {
		t.Fatal("the Copy commit hash tooltip did not appear")
	}
	if err := h.tester.Hover("Toggle moved-line notes"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	if h.tester.HasText("Copy the full commit hash") || !h.tester.HasText("Mark lines that moved within the file (if any)") {
		t.Fatalf("rapid hover left the wrong Commit tooltip: %q", h.tester.Texts())
	}
}

func TestRealCommitTitleTooltipSwitchesToActionTooltip(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's details", func() bool { return h.app.commitDiffState != nil })
	subject := h.app.visibleCommits()[0].Subject
	countSubject := func() int {
		n := 0
		for _, info := range h.tester.AccessAll() {
			if info.Name == subject {
				n++
			}
		}
		return n
	}
	baseline := countSubject()
	var title ui.AccessInfo
	for _, info := range h.tester.AccessAll() {
		// The details' title is the rightmost: the history's row is left of it.
		if info.Name == subject && info.Role == ui.RoleText && info.Bounds.X > title.Bounds.X {
			title = info
		}
	}
	if title.Bounds.W <= 0 {
		t.Fatalf("no title with its own tooltip for %q", subject)
	}
	t.Logf("baseline title text count %d before hover: %+v", baseline, title.Bounds)
	th := h.tester
	th.MoveTo(title.Bounds.Center())
	th.Advance(time.Second)
	if got := countSubject(); got <= baseline {
		t.Fatalf("title text count over the title = %d, want its tooltip on top of %d", got, baseline)
	}
	copyButton, ok := th.Find("Copy commit hash")
	if !ok {
		t.Fatal("the commit hash action is missing")
	}
	th.MoveTo(copyButton.Center())
	th.Advance(time.Second)
	if !th.HasText("Copy the full commit hash") {
		t.Fatal("moving from the title to its Copy action did not show that action's tooltip")
	}
	if got := countSubject(); got != baseline {
		t.Fatalf("title text count after switching to Copy = %d, want baseline %d", got, baseline)
	}
}

func TestCommitActionsRestartHoverDelay(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's details", func() bool { return h.app.commitDiffState != nil })
	if err := h.tester.Hover("Copy commit hash"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	if !h.tester.HasText("Copy the full commit hash") {
		t.Fatal("the Copy commit hash tooltip did not appear")
	}
	if err := h.tester.Hover("Toggle moved-line notes"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(300 * time.Millisecond)
	if h.tester.HasText("Mark lines that moved within the file (if any)") {
		t.Fatal("a new action inherited the previous hover delay")
	}
	h.tester.Advance(300 * time.Millisecond)
	if !h.tester.HasText("Mark lines that moved within the file (if any)") {
		t.Fatal("the new action did not show its tooltip after its own delay")
	}
}

func TestCommitTitleTooltipSwitchesToActionTooltip(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{Subject: "Commit headline", Hash: "1234567890abcdef", ShortHash: "1234567"}
	tt := ui.NewTester(func() {
		a.commitDetailHeader(chosenCommit(&commit), nil, a.historyCommitDetailViewState(), false)
	}, 1200, 600)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	countTitle := func() int {
		n := 0
		for _, info := range tt.AccessAll() {
			if info.Name == commit.Subject && info.Role == ui.RoleText {
				n++
			}
		}
		return n
	}
	// The title is there before the pointer is: its tooltip adds one more.
	resting := countTitle()
	if err := tt.Hover(commit.Subject); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if got := countTitle(); got != resting+1 {
		t.Fatalf("the title's tooltip should add one text occurrence to the %d at rest, got %d", resting, got)
	}
	if err := tt.Hover("Copy commit hash"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Copy the full commit hash") {
		t.Fatal("the button underneath the pointer did not show its tooltip")
	}
	if got := countTitle(); got != resting {
		t.Fatalf("the title tooltip persisted after hovering another button: %d matching texts, %d at rest", got, resting)
	}
}

func TestCommitTitleTooltipCoversOnlyText(t *testing.T) {
	a := newApp(fakeOpener{})
	commit := repository.Commit{Subject: "Commit headline", Hash: "1234567890abcdef", ShortHash: "1234567"}
	tt := ui.NewTester(func() {
		a.commitDetailHeader(chosenCommit(&commit), nil, a.historyCommitDetailViewState(), false)
	}, 1200, 600)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	title, ok := tt.Find(commit.Subject)
	if !ok {
		t.Fatal("the Commit title is missing")
	}
	tt.MoveTo(ui.Point{X: title.X + title.W + 12, Y: title.Y + title.H/2})
	tt.Advance(time.Second)
	if tip, shown := tt.AccessByRole(ui.RoleTooltip, ""); shown {
		t.Fatalf("the empty title area showed the Commit's tooltip: %+v", tip.Bounds)
	}
	tt.MoveTo(ui.Point{X: title.X + title.W/2, Y: title.Y + title.H/2})
	tt.Advance(time.Second)
	if _, shown := tt.AccessByRole(ui.RoleTooltip, ""); !shown {
		t.Fatal("hovering the actual Commit title did not show its tooltip")
	}
}

func TestCommitDetailTooltipDoesNotStickAfterBlankHeaderClick(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's details", func() bool { return h.app.commitDiffState != nil })
	copyButton, ok := h.tester.Find("Copy commit hash")
	if !ok {
		t.Fatal("the commit hash action is missing")
	}
	if err := h.tester.Hover("Copy commit hash"); err != nil {
		t.Fatal(err)
	}
	// Click in the blank space of the Commit detail header, on the same row
	// as the copy action, to focus that panel rather than the diff body.
	h.tester.ClickAt(ui.Point{X: copyButton.X + copyButton.W + 150, Y: copyButton.Y + copyButton.H/2})
	if info, focused := focusedButton(h); !focused || info.Name != "Copy commit hash" {
		t.Fatalf("blank header click did not preserve the keyboard starting point: %+v", info)
	}
	h.tester.MoveTo(ui.Point{X: 1100, Y: 500})
	h.tester.Advance(time.Second)
	if tip, shown := h.tester.AccessByRole(ui.RoleTooltip, ""); shown {
		t.Fatalf("the old tooltip stuck after focusing the detail header and moving away: %+v", tip.Bounds)
	}
}
