package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
)

func TestGraphFilterCanIncludeInternalRecoveryRefs(t *testing.T) {
	a := newApp(fakeOpener{})
	a.filterTarget = sectionGraph
	draft := repository.CommitFilter{}
	tt := ui.NewTester(func() { a.commitFilterBody(&draft) }, 600, 820)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if !tt.HasText("Include internal recovery refs") {
		t.Fatal("the Graph filter has no internal-ref option")
	}
	info, found := tt.Find("About internal recovery refs")
	if !found {
		t.Fatal("the internal-ref option has no information button")
	}
	tooltip := "Off: show only normal branch, tag, remote and HEAD history. On: also show private refs/lazygitgo recovery and safety commits; the graph becomes denser and may load more slowly."
	tt.MoveTo(ui.Point{X: info.X + info.W/2, Y: info.Y + info.H/2})
	tt.Advance(650 * time.Millisecond)
	redraw()
	tt.Frame()
	if !tt.HasText(tooltip) {
		t.Fatalf("the internal-ref information button did not explain on/off behavior: %q", tt.Texts())
	}
	if err := tt.Click("Include internal recovery refs"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !draft.IncludeInternalRefs || !commitFilterNarrows(draft) {
		t.Fatalf("internal refs did not shape the filter: %+v", draft)
	}
	withoutInternal := draft
	withoutInternal.IncludeInternalRefs = false
	if commitFiltersEqual(draft, withoutInternal) {
		t.Fatal("filter equality ignored internal refs")
	}
	if summary := commitFilterSummary(draft); !strings.Contains(summary, "Internal recovery refs") {
		t.Fatalf("filter summary = %q, want internal refs", summary)
	}

	draft.Branch = "main"
	redraw()
	tt.Frame()
	if draft.IncludeInternalRefs {
		t.Fatal("choosing a branch left internal refs selected")
	}
	if _, found := tt.AccessByRole(ui.RoleCheckBox, "Include internal recovery refs"); found {
		t.Fatal("branch-scoped filter still shows the internal refs checkbox")
	}
	if _, found := tt.Find("About internal recovery refs"); found {
		t.Fatal("branch-scoped filter still shows the internal refs information button")
	}
	if normalized := normalizeCommitFilter(draft); normalized.IncludeInternalRefs {
		t.Fatalf("branch-scoped filter kept internal refs: %+v", normalized)
	}
}

// While the authors are read, the Author selector says so when it opens; the
// dialog has no status line of its own for it.
func TestAuthorSelectorShowsLoadingWhileAuthorsAreRead(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionGraph)
	h.app.openCommitFilter(sectionGraph)
	h.app.authorsLoading, h.app.authors = true, nil
	h.refresh()
	if h.tester.HasText("Reading authors…") {
		t.Fatal("the dialog still has a Reading authors line")
	}
	if err := h.tester.Click("Filter by author"); err != nil {
		t.Fatalf("open the author selector: %v", err)
	}
	h.refresh()
	if !h.tester.HasText("Loading…") {
		t.Fatalf("the author selector shows no loading state: %q", h.texts())
	}
}
