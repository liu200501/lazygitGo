package app

import (
	"os"
	"testing"
	"time"
)

func TestHeaderActionsShownKeepsTheLowestRanks(t *testing.T) {
	on := false
	actions := []headerAction{{rank: 2}, {rank: 3, keep: func() bool { return on }}, {rank: 1}, {show: func() bool { return false }}}
	for _, test := range []struct {
		room     int
		more, on bool
		shown    uint32
		overflow bool
	}{
		{room: -1, shown: 0b111},
		{room: 3, shown: 0b111},
		{room: 3, more: true, shown: 0b101, overflow: true},
		{room: 4, more: true, shown: 0b111, overflow: true},
		{room: 2, shown: 0b100, overflow: true},
		{room: 2, on: true, shown: 0b010, overflow: true},
		{room: 0, shown: 0, overflow: true},
	} {
		on = test.on
		if shown, overflow := headerActionsShown(actions, test.room, test.more); shown != test.shown || overflow != test.overflow {
			t.Errorf("room %d more %v on %v: shown %b overflow %v, want %b %v", test.room, test.more, test.on, shown, overflow, test.shown, test.overflow)
		}
	}
}

func TestANarrowListKeepsItsButtonsInTheMoreMenu(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.workspaceTab = sectionTags
	shots := os.Getenv("LAZYGITGO_SHOTS")
	layout := func(width float32, shot string) {
		a.filePaneWidth = width
		h.settle(t)
		// What leaves the row is still found while it fades out.
		h.tester.Advance(time.Second)
		h.settle(t)
		if shots != "" {
			saveScreenshot(t, shots, shot, h.tester)
		}
	}
	shown := func(label string) bool {
		r, ok := h.tester.Find(tr(label))
		return ok && r.W > 0
	}
	all := []string{"Refresh tags", "Create tag", "Fetch tags", "Select multiple tags", "Filter commits", "Collapse list pane"}
	layout(450, "tags-wide")
	for _, label := range all {
		if !shown(label) {
			t.Errorf("wide: %q is not on the row", label)
		}
	}
	if shown("More actions") {
		t.Error("wide: there is a More button with nothing to hold")
	}

	layout(260, "tags-narrow")
	if !shown("More actions") || !shown("Collapse list pane") || shown("Select multiple tags") {
		t.Fatal("narrow: want the More and collapse buttons, with the selection button put away")
	}
	if err := h.tester.Click(tr("More actions")); err != nil {
		t.Fatal(err)
	}
	h.tester.Frame()
	if shots != "" {
		saveScreenshot(t, shots, "tags-menu", h.tester)
	}
	h.chooseMenuItem(t, tr("Select multiple tags"))
	if !a.tagSelectionMode {
		t.Fatal("the menu entry did not start selecting tags")
	}
	layout(260, "tags-selecting")
	if !shown("Select multiple tags") {
		t.Error("the way out of selecting is not on the row")
	}
}
