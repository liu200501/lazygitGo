package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// widgetTester builds view in a tester as the app's root would, with the state
// bridge attached.
func widgetTester(t *testing.T, a *app, view func(), width, height float32) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		a.attachUI()
		ui.Column().Style(mediaPaneStyle).Children(view)
	}, width, height)
	t.Cleanup(tt.Close)
	tt.Frame()
	return tt
}

func TestSharedButtonsFollowStateAndRedraw(t *testing.T) {
	a := newApp(fakeOpener{})
	blocked, runs := true, 0
	tt := widgetTester(t, a, func() {
		iconButton("Run it", "Runs it", closeIcon, func() bool { return blocked }, func() { runs++ })
		ui.Text(live(func() string {
			if runs > 0 {
				return "ran"
			}
			return "waiting"
		}))
	}, 300, 200)

	info, found := tt.AccessNamed("Run it")
	if !found || !info.Disabled {
		t.Fatalf("blocked button = %+v, found %v", info, found)
	}
	blocked = false
	a.changed()
	tt.Frame()
	if info, _ := tt.AccessNamed("Run it"); info.Disabled {
		t.Fatal("the button stayed disabled after its condition cleared")
	}
	if err := tt.Click("Run it"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if runs != 1 || !tt.HasText("ran") {
		t.Fatalf("runs = %d, texts = %q", runs, tt.Texts())
	}
	requireClean(t, tt)
}

func TestSharedModalOverlayAndSwitch(t *testing.T) {
	a := newApp(fakeOpener{})
	open, on := false, false
	tt := widgetTester(t, a, func() {
		modalOverlay(func() bool { return open }, func() {
			modalBackdrop().Children(func() { ui.Text("inside the dialog") })
		})
		settingsSwitch("Wrap lines", "", bind(&on))
	}, 400, 300)

	if tt.HasText("inside the dialog") {
		t.Fatal("a closed overlay shows its content")
	}
	if err := tt.Click("Wrap lines"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !on {
		t.Fatal("the switch did not write its value")
	}
	open = true
	a.changed()
	tt.Frame()
	if !tt.HasText("inside the dialog") {
		t.Fatalf("the overlay did not open: %q", tt.Texts())
	}
	requireClean(t, tt)
}

func TestSharedPaneSplitCollapses(t *testing.T) {
	a := newApp(fakeOpener{})
	size, collapsed := float32(200), false
	tt := widgetTester(t, a, func() {
		collapsiblePaneSplit(&size, &collapsed, "Show the list",
			func() { ui.Text("the list") }, func() { ui.Text("the detail") })
	}, 800, 400)

	if !tt.HasExactText("the list") || !tt.HasText("the detail") {
		t.Fatalf("split panes = %q", tt.Texts())
	}
	before, _ := tt.Find("the detail")
	grip, found := tt.Find("Drag to resize")
	if !found {
		t.Fatal("the divider has no grip")
	}
	from := ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2}
	tt.Drag(from, ui.Point{X: from.X + 60, Y: from.Y})
	tt.Frame()
	after, _ := tt.Find("the detail")
	if size <= 200 || after.X <= before.X {
		t.Fatalf("dragging the grip left size %v, detail %v then %v", size, before.X, after.X)
	}

	collapsed = true
	a.changed()
	tt.Frame()
	if tt.HasExactText("the list") || !tt.HasText("the detail") {
		t.Fatalf("collapsed split = %q", tt.Texts())
	}
	if err := tt.Click("Show the list"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if collapsed || !tt.HasExactText("the list") {
		t.Fatalf("the rail did not restore the pane: %q", tt.Texts())
	}
	requireClean(t, tt)
}

func TestSharedPillsBadgesAndStats(t *testing.T) {
	a := newApp(fakeOpener{})
	loading := false
	tt := widgetTester(t, a, func() {
		pill("Open", a.requestStateColor(""), nil)
		labelPill("kind::bug")
		a.branchBadge("main", false)
		a.noGitBadge()
		a.commitRefBadges(repository.Commit{Marks: &repository.CommitMarks{Refs: []repository.CommitRef{
			{Name: "main", Kind: repository.CommitRefBranch, Head: true},
		}}}, nil)
		commitDiffStatBlocksSized("abc1234", 3, 1, 8, nil)
		pendingDiffStatBlocks("def5678", 8)
		a.delayedSpinner("test", func() bool { return loading }, "Reading")
	}, 600, 300)

	for _, text := range []string{"Open", "kind", "bug", "main", "HEAD · main"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in %q", text, tt.Texts())
		}
	}
	if _, found := tt.AccessNamed("Diff statistics for abc1234: 3 additions, 1 deletions"); !found {
		t.Error("diff statistics have no accessible name")
	}
	tt.Advance(time.Second)
	requireClean(t, tt)
}

func TestSharedListFilterModalApplies(t *testing.T) {
	a := newApp(fakeOpener{})
	state := &listFilterState{}
	spec := listFilterSpec{tooltip: "Filter things", title: "Filter things", subtitle: "Narrow the list", fields: []listFilterField{
		{kind: listFilterText, key: "name", label: "Name contains", placeholder: "any"},
		{kind: listFilterChoice, key: "kind", label: "Kind", options: func() []string { return []string{"bug"} }, count: func(string) int { return 2 }, raw: true},
	}}
	tt := widgetTester(t, a, func() {
		a.listFilterButton(state, spec)
		a.listFilterChip(state, spec)
		a.listFilterModal(state, func() listFilterSpec { return spec })
	}, 800, 600)

	if err := tt.Click("Filter commits"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Narrow the list") {
		t.Fatalf("the filter dialog did not open: %q", tt.Texts())
	}
	if err := tt.Click("bug (2)"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Name contains"); err != nil {
		t.Fatal(err)
	}
	tt.Type("fix")
	tt.Frame()
	if err := tt.Click("Apply filter"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if state.open || state.applied.Texts["name"] != "fix" || !state.applied.Choices["kind"]["bug"] {
		t.Fatalf("applied filter = %+v, open %v", state.applied, state.open)
	}
	if tt.HasText("Narrow the list") {
		t.Fatal("applying left the dialog open")
	}
	requireClean(t, tt)
}

func TestSharedListFollowsItemsAndSelection(t *testing.T) {
	a := newApp(fakeOpener{})
	names := []string{"alpha", "beta", "gamma"}
	chosen := 0
	state := &listState{Selected: &chosen}
	tt := widgetTester(t, a, func() {
		appList(state, func() []string { return names }, func(name string) string { return name },
			func(name string, _ ui.ListRow) { ui.Text(name) }).Style(mediaPaneStyle)
		ui.Text(live(func() string { return "chosen " + names[chosen] }))
	}, 300, 300)

	if err := tt.Click("beta"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if chosen != 1 || !tt.HasText("chosen beta") {
		t.Fatalf("a click chose %d: %q", chosen, tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if chosen != 2 {
		t.Fatalf("Down chose %d", chosen)
	}
	names = []string{"alpha", "beta", "gamma", "delta"}
	chosen = 0
	a.changed()
	tt.Frame()
	if !tt.HasText("delta") || !tt.HasText("chosen alpha") {
		t.Fatalf("the list did not follow its items: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if chosen != 1 {
		t.Fatalf("after the app chose row 0, Down chose %d", chosen)
	}
	requireClean(t, tt)
}

func TestSharedDelayedSpinnerAppearsAfterItsDelay(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	previous := spinnerClock
	spinnerClock = func() time.Time { return now }
	t.Cleanup(func() { spinnerClock = previous })

	a := newApp(fakeOpener{})
	tt := widgetTester(t, a, func() {
		a.delayedSpinner("test", func() bool { return true }, "Reading")
	}, 200, 100)

	if _, found := tt.AccessNamed("Reading"); found {
		t.Fatal("the spinner showed before its delay")
	}
	now = now.Add(spinnerDelay)
	a.changed()
	tt.Frame()
	if _, found := tt.AccessNamed("Reading"); !found {
		t.Fatalf("the spinner did not show after its delay: %q", tt.Texts())
	}
	requireClean(t, tt)
}
