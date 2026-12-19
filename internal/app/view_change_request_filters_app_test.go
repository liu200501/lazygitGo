package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

func TestChangeRequestFilterDialogHeightDoesNotJumpWhenFacetsLoad(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.filterOpen = true
	a.changeRequests.facetsLoading = true
	tester := ui.NewTester(a.changeRequestFilterModal, 900, 760)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	loading := changeRequestFilterDialogBounds(t, tester)

	a.changeRequests.facetsLoading = false
	a.changeRequests.facetsLoaded = true
	a.changeRequests.facets = forge.Facets{
		People: []string{"alice", "bob"}, Labels: []string{"bug", "feature"},
	}
	redraw()
	tester.Frame()
	loaded := changeRequestFilterDialogBounds(t, tester)
	if loading.H != loaded.H {
		t.Fatalf("filter dialog height changed after facets loaded: loading=%+v loaded=%+v", loading, loaded)
	}
}
