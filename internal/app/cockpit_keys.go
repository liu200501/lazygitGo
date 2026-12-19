package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// cockpitCardSection is the page a card leads to when the user presses Enter on
// it; a card with no page of its own stays out.
var cockpitCardSection = map[string]int{
	"contributors": sectionHistory, "heatmap": sectionHistory, "commit-history": sectionHistory,
	"recent": sectionHistory, "branch-health": sectionBranches, "working-tree": sectionChanges,
	"collaboration": sectionPullRequests,
}

// cockpitCardKeys makes an Overview card a stop of its own for the keyboard: the
// arrows move between the cards by where they sit on the page, Left from the
// leftmost card returns to the sidebar, and Enter opens the page the card is
// about. The card draws the same focus ring the other panes do.
func (a *app) cockpitCardKeys(id string, card ui.Element) ui.Element {
	pane := "overview-" + id
	e := a.keyboardPane(pane, card.Focusable())
	a.keyboardPanelTabs(pane, e)
	// A card is a region: the arrows go to the region that way, a card, a row
	// of buttons or, Left from the leftmost card, the sidebar.
	for _, move := range regionArrows {
		a.onKeyShortcut(e, 0, move.key, shortcut("overview/card-"+strings.ToLower(move.name), move.name, tr("Move between Overview cards")),
			func() bool { a.layoutKeys(); return a.canRegionMove(pane, move.dx, move.dy) },
			func() { a.regionMove(pane, move.dx, move.dy, -1) })
	}
	if section, ok := cockpitCardSection[id]; ok {
		a.onKeyShortcut(e, 0, ui.KeyEnter, shortcut("overview/open-"+id, "Enter", tr("Open the page this card is about")),
			func() bool { return !a.settings.DisableShortcuts && e.Focused() },
			func() {
				a.setWorkspaceTab(section)
				a.layoutKeys()
				a.keyboardGo("", a.primaryKeyboardPane())
			})
	}
	return e
}
