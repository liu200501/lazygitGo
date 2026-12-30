package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestPaletteHistoryPersistsSearchesCommandsAndPause(t *testing.T) {
	s, tt, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	s.openCommandPaletteWithQuery(">open history")
	if result := s.invokeCommand("workspace/history"); !result.Accepted() {
		t.Fatalf("open History: %+v", result)
	}
	s.rememberShellLine("git status")
	a.recordHistorySearch(repository.HistoryChangeQuery{Text: "timeout", Path: "config.go"})

	reopened := newShell(nil)
	reopened.loadPaletteHistory(a)
	entries := reopened.palette.history.Entries
	if len(entries) != 4 || entries[0].Kind != paletteHistorySearch || entries[1].Command != "workspace/history" ||
		entries[2].Text != "git status" || entries[3].CodeQuery == nil || entries[3].CodeQuery.Path != "config.go" {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	s.openCommandPalette()
	redraw()
	tt.Frame()
	if err := tt.Click("All"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Record history"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !s.palette.history.Paused {
		t.Fatal("pause did not take effect")
	}
	s.rememberShellLine("git log")
	s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: "while paused"})
	again := newShell(nil)
	again.loadPaletteHistory(a)
	if !again.palette.history.Paused || len(again.palette.history.Entries) != 4 {
		t.Fatalf("pause was not persisted or accepted new records: %+v", again.palette.history.paletteHistoryStore)
	}
}

func TestPaletteHistoryDeletesSelectedAndClears(t *testing.T) {
	s, tt, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	s.rememberShellLine("git log")
	s.rememberShellLine("git status")
	s.rememberShellLine("git branch")
	s.openCommandPalette()
	s.togglePaletteHistory(true)
	redraw()
	tt.Frame()
	if _, found := tt.Find("Select history entries git log"); found {
		t.Fatal("multi-select checkbox was visible by default")
	}
	if err := tt.Click("Select history entries"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	for _, label := range []string{"Select history entries git log", "Select history entries git status"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	}
	if len(s.palette.history.selected) != 2 {
		t.Fatalf("expected two selected history rows: %+v", s.palette.history.selected)
	}
	if err := tt.Click("Delete selected"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if rows := s.palette.history.Entries; len(rows) != 1 || rows[0].Text != "git branch" {
		t.Fatalf("expected only git branch after deleting the selected rows: %+v", rows)
	}
	if len(s.palette.shellHistory) != 1 || s.palette.shellHistory[0] != "git branch" {
		t.Fatalf("shell recall kept deleted rows: %v", s.palette.shellHistory)
	}
	if err := tt.Click("Clear history"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if a.confirm == nil || len(s.palette.history.Entries) != 1 {
		t.Fatal("clearing should ask for confirmation")
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	reopened := newShell(nil)
	reopened.loadPaletteHistory(a)
	if len(reopened.palette.history.Entries) != 0 || len(loadAppSettings(a.pathUserData).ShellHistory) != 0 {
		t.Fatal("cleared entries reappeared after reopening")
	}
}

func TestPaletteHistoryRerunsTheClickedAndKeyboardSelectedEntry(t *testing.T) {
	s, tt, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryCommand, Text: "Open History", Command: "workspace/history"})
	s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: "#branch:main"})
	s.openCommandPalette()
	s.togglePaletteHistory(true)
	redraw()
	tt.Frame()
	if err := tt.Click("#branch:main"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if s.palette.history.open || s.palette.query != "#branch:main" {
		t.Fatalf("clicking did not run the search: query=%q", s.palette.query)
	}
	s.palette.history.lastQuery = s.palette.query
	s.togglePaletteHistory(true)
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	redraw()
	tt.Frame()
	if s.palette.open || a.workspaceTab != sectionHistory {
		t.Fatalf("Enter did not run the selected command: cursor=%d workspace=%d", s.palette.history.cursor, a.workspaceTab)
	}
}

func TestPaletteHistoryKeepsOnlyTheNewestEntriesWithinItsLimit(t *testing.T) {
	s, _, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	s.loadPaletteHistory(a)
	s.palette.history.Limit = 100
	for i := range 130 {
		s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistorySearch, Text: fmt.Sprintf("query %d", i)})
	}
	entries := s.palette.history.Entries
	if len(entries) != 100 || entries[0].Text != "query 30" || entries[99].Text != "query 129" {
		t.Fatalf("kept %d entries, first %q", len(entries), entries[0].Text)
	}
	again := newShell(nil)
	again.loadPaletteHistory(a)
	if len(again.palette.history.Entries) != 100 || again.palette.history.Limit != 100 {
		t.Fatalf("limit was not persisted: %d entries, limit %d", len(again.palette.history.Entries), again.palette.history.Limit)
	}
}

// What was run in another repository is not offered in this one.
func TestPaletteHistoryIsKeptPerRepository(t *testing.T) {
	s, _, a := readyPaletteShell(t)
	here := paletteHistoryWorkspace(a)
	s.palette.history.Entries = []paletteHistoryEntry{
		{ID: 1, Kind: paletteHistorySearch, Text: "here", Workspace: here},
		{ID: 2, Kind: paletteHistorySearch, Text: "elsewhere", Workspace: "/some/other/repo"},
		{ID: 3, Kind: paletteHistorySearch, Text: "old"},
	}
	var got []string
	for _, entry := range s.visibleHistory() {
		got = append(got, entry.Text)
	}
	// An entry that names no repository was made with none open; it is not
	// offered in every repository.
	if len(got) != 1 || got[0] != "here" {
		t.Fatalf("history of this repository = %v, want only [here]", got)
	}
}

// The suggestions, the ! recall list and the ranking by use follow the active
// repository too, not just the Recent list.
func TestPaletteSuggestionsAreKeptPerRepository(t *testing.T) {
	s, _, a := readyPaletteShell(t)
	here := paletteHistoryWorkspace(a)
	s.palette.history.Entries = []paletteHistoryEntry{
		{ID: 1, Kind: paletteHistoryCommand, Text: "Here", Command: "git/here", Workspace: here},
		{ID: 2, Kind: paletteHistoryCommand, Text: "There", Command: "git/there", Workspace: "/some/other/repo"},
		{ID: 3, Kind: paletteHistoryCommand, Text: "There", Command: "git/there", Workspace: "/some/other/repo"},
		{ID: 4, Kind: paletteHistoryShell, Text: "make here", Workspace: here},
		{ID: 5, Kind: paletteHistoryShell, Text: "make there", Workspace: "/some/other/repo"},
		{ID: 6, Kind: paletteHistoryShell, Text: "make home"},
	}
	s.syncPaletteHistoryRecents()
	if len(s.palette.recent) != 1 || s.palette.recent[0] != "git/here" {
		t.Fatalf("recent commands = %v, want only git/here", s.palette.recent)
	}
	if s.palette.uses["git/there"] != 0 || s.palette.uses["git/here"] != 1 {
		t.Fatalf("command uses = %v", s.palette.uses)
	}
	if len(s.palette.shellHistory) != 1 || s.palette.shellHistory[0] != "make here" {
		t.Fatalf("shell history = %v, want only make here", s.palette.shellHistory)
	}
}

// Clearing the history empties this repository's, not every repository's.
func TestClearingPaletteHistoryKeepsOtherRepositories(t *testing.T) {
	s, _, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	here := paletteHistoryWorkspace(a)
	s.palette.history.Entries = []paletteHistoryEntry{
		{ID: 1, Kind: paletteHistorySearch, Text: "here", Workspace: here},
		{ID: 2, Kind: paletteHistorySearch, Text: "elsewhere", Workspace: "/some/other/repo"},
	}
	s.palette.history.path = filepath.Join(a.pathUserData, "history.json")
	s.deletePaletteHistory(true)
	if got := s.palette.history.Entries; len(got) != 1 || got[0].Text != "elsewhere" {
		t.Fatalf("after clearing, entries = %+v", got)
	}
}

// Clearing from the Recent preview asks in a dialog over the palette, and the
// palette stays open behind it, before and after the answer.
func TestPaletteRecentPreviewClearsWithoutClosingThePalette(t *testing.T) {
	s, tt, a := readyPaletteShell(t)
	a.pathUserData = t.TempDir()
	s.rememberShellLine("git log")
	s.openCommandPalette()
	redraw()
	tt.Frame()
	if err := tt.Click("Clear history"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if a.confirm == nil || !s.palette.open {
		t.Fatalf("expected a dialog over an open palette: confirm=%v open=%v", a.confirm != nil, s.palette.open)
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !s.palette.open {
		t.Fatal("clearing the history closed the palette")
	}
	if len(s.palette.history.Entries) != 0 {
		t.Fatalf("history was not cleared: %+v", s.palette.history.Entries)
	}
}

// With nothing recorded the Recent bar has no All button, and says so when open.
func TestPaletteRecentBarSaysWhenEmpty(t *testing.T) {
	s, tt, _ := readyPaletteShell(t)
	s.openCommandPalette()
	s.palette.recentOpen = true
	for range 3 {
		redraw()
		tt.Frame()
	}
	if _, found := tt.Find("All"); found || !tt.HasText("No recent history") {
		t.Fatalf("empty Recent bar: texts=%v", tt.Texts())
	}
}
