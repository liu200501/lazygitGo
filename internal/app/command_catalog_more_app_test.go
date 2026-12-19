package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Graph opens on the roomy two-line rows with avatars; one-line rows are
// the opt-in, and an old settings file's graphRowsRoomy key changes nothing.
func TestGraphRowsAreRoomyUnlessCompactIsChosen(t *testing.T) {
	var settings appSettings
	if err := json.Unmarshal([]byte(`{"graphRowsRoomy": false}`), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.GraphRowsCompact {
		t.Fatal("an old graphRowsRoomy key made the Graph compact")
	}

	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.refresh()
	h.refresh()
	subject := h.app.visibleCommits()[0].Subject
	rowHeight := func() float32 {
		t.Helper()
		row, ok := h.tester.AccessByRole(ui.RoleListItem, subject)
		if !ok {
			t.Fatalf("no Graph row for %q", subject)
		}
		return row.Bounds.H
	}
	roomy := rowHeight()

	h.app.settings.GraphRowsCompact = true
	h.refresh()
	h.refresh()
	if compact := rowHeight(); compact >= roomy {
		t.Fatalf("compact rows are %v tall, roomy rows %v: compact should be shorter", compact, roomy)
	}
}
