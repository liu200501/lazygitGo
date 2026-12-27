package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func openRecoveryForTest(t *testing.T, h *harness) {
	t.Helper()
	h.app.openActivityRecovery()
	h.refresh()
	h.refresh()
	if h.app.workspaceTab != sectionJournal {
		t.Fatalf("the Safety Journal did not open: page %d", h.app.workspaceTab)
	}
}

func TestSavedWorkLeadsToTheSafetyJournalPage(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	h.app.setWorkspaceTab(sectionStash)
	h.refresh()
	if err := h.tester.Click("Open Safety Journal"); err != nil {
		// A narrow list pane keeps the button in its header's More menu.
		if err := h.tester.Click("More actions"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.chooseMenuItem(t, "Open Safety Journal")
	}
	h.refresh()
	if h.app.workspaceTab != sectionJournal || h.app.anyFormOpen() {
		t.Fatalf("page %d, form open %v", h.app.workspaceTab, h.app.anyFormOpen())
	}
	if !h.tester.HasText("Nothing recorded yet") || !h.tester.HasText("Create checkpoint…") {
		t.Fatalf("the empty page offers no checkpoint: %q", h.texts())
	}
	// A page hidden from the sidebar comes back when something leads to it.
	h.app.setSectionVisible(sectionJournal, false)
	h.refresh()
	h.app.openActivityRecovery()
	if h.app.workspaceTab != sectionJournal || !h.app.sectionVisible(sectionJournal) {
		t.Fatal("the hidden page did not come back")
	}
}

// The timeline puts everything that can be brought back in one order, once
// each, and narrows by kind and by name.
func TestJournalTimelineMergesAndFilters(t *testing.T) {
	h, _ := changesTestApp(t, unstagedTrackedFile())
	record := recoverableJournalRecord("operation", "Hard reset")
	record.CreatedAt = 1_700_000_200
	record.Snapshot = &repository.WorkSnapshot{ID: "aa"}
	h.app.snapshot.Operations = []repository.OperationRecord{record}
	h.app.snapshot.WorkSnapshots = []repository.WorkSnapshot{
		{ID: "cc", Kind: repository.CheckpointSnapshotKind, Name: "Before lunch", CreatedAt: 1_700_000_300},
		{ID: "aa", Kind: repository.RecoverySnapshotKind, Name: "Hard reset point", CreatedAt: 1_700_000_200},
		{ID: "bb", Kind: repository.RecoverySnapshotKind, Name: "Older point", CreatedAt: 1_700_000_000},
	}
	h.app.snapshot.FileRecoveries = []repository.FileRecoveryRecord{
		{OperationID: "conflict", Path: "src/a.go", Status: repository.FileRecoveryReady, CreatedAt: 1_700_000_100},
	}
	openRecoveryForTest(t, h)
	titles := func() (titles []string) {
		for _, row := range h.app.journalRows() {
			if row.id != "" {
				titles = append(titles, row.title)
			}
		}
		return titles
	}
	want := func(names ...string) {
		t.Helper()
		if got := titles(); !slices.Equal(got, names) {
			t.Fatalf("timeline = %q, want %q", got, names)
		}
	}
	want("Before lunch", "Hard reset", "src/a.go", "Older point")
	for _, step := range []struct {
		filter string
		names  []string
	}{{"Operations", []string{"Hard reset"}}, {"Files", []string{"src/a.go", "Older point"}}, {"Checkpoints", []string{"Before lunch"}}, {"All", []string{"Before lunch", "Hard reset", "src/a.go", "Older point"}}} {
		choice, found := h.tester.AccessByRole(ui.RoleRadio, step.filter)
		if !found {
			t.Fatalf("no %s choice: %q", step.filter, h.texts())
		}
		h.tester.ClickAt(ui.Point{X: choice.Bounds.X + choice.Bounds.W/2, Y: choice.Bounds.Y + choice.Bounds.H/2})
		h.refresh()
		want(step.names...)
		if entry, ok := h.app.journalEntry(); !ok || !slices.Contains(step.names, entry.title) {
			t.Fatalf("%s: the chosen entry %q is not listed", step.filter, entry.title)
		}
	}
	h.app.journal.search = "RESET"
	h.refresh()
	want("Hard reset")
	h.app.journal.search = "nothing like it"
	h.refresh()
	if !h.tester.HasText("Nothing in the journal matches") {
		t.Fatalf("no word of an empty search: %q", h.texts())
	}
	// Going to an entry clears what hides it.
	h.app.openConflictRecovery()
	h.app.journalReveal = h.app.snapshot.FileRecoveries[0].PreviewID()
	h.refresh()
	if entry, _ := h.app.journalEntry(); entry.title != "src/a.go" {
		t.Fatalf("revealed %q", entry.title)
	}
}

func TestRecoveryAndCheckpointActionsAskBeforeChangingSavedWork(t *testing.T) {
	h, calls := changesTestApp(t, unstagedTrackedFile())
	h.app.snapshot.WorkSnapshots = []repository.WorkSnapshot{{
		ID: "abc123", Hash: "abc123", Kind: repository.RecoverySnapshotKind,
		Name: "Discard changed.txt", CreatedAt: 1_700_000_000,
	}}
	openRecoveryForTest(t, h)
	if !h.tester.HasText("Discard changed.txt") {
		t.Fatalf("recovery row is missing: %q", h.texts())
	}
	if err := h.tester.Click("Restore abc123"); err != nil {
		t.Fatal(err)
	}
	if h.app.confirm == nil || calls.has("restore-snapshot:abc123") {
		t.Fatal("restore did not wait for confirmation")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.refresh()
	if h.app.confirm != nil || h.app.workspaceTab != sectionJournal {
		t.Fatal("cancelling restore also left the page")
	}
	if err := h.tester.Click("Restore abc123"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Restore"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "restored recovery", func() bool { return calls.has("restore-snapshot:abc123") })
	h.settle(t)

	// Action refresh replaces the fixture snapshot, so put the saved row back
	// to exercise its independent destructive delete route.
	h.app.snapshot.WorkSnapshots = []repository.WorkSnapshot{{ID: "abc123", Kind: repository.RecoverySnapshotKind, Name: "Discard changed.txt"}}
	h.refresh()
	// The notification of the restore, which is over the button, goes first.
	h.tester.Advance(time.Minute)
	h.refresh()
	if err := h.tester.Click("Delete abc123"); err != nil {
		t.Fatal(err)
	}
	if h.app.confirm == nil || calls.has("delete-snapshot:abc123") {
		t.Fatal("delete did not wait for confirmation")
	}
	h.refresh()
	if err := h.tester.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "deleted recovery", func() bool { return calls.has("delete-snapshot:abc123") })
	h.settle(t)

	h.app.openCheckpointForm()
	h.refresh()
	if err := h.tester.Click("Checkpoint name"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("Before experiment")
	h.refresh()
	h.clickButton(t, "Create")
	h.waitFor(t, "created checkpoint", func() bool { return calls.has("checkpoint:Before experiment") })
}
