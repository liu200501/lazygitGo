package app

import (
	"encoding/json"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The terminals of every workspace come back with the window, before the
// Terminals page was ever shown.
func TestEveryWorkspaceStartsWithTheWindow(t *testing.T) {
	data, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals, s.settings.RestoreTerminals = data, true, true
	s.pushSettings(s.activeApp())
	store := s.activeApp().terminalStore()
	write := func(path string, value any) {
		t.Helper()
		content, err := json.Marshal(value)
		if err == nil {
			err = replaceKeptFile(path, content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	spaces := []terminalSpace{{Root: freeTerminalsRoot}, {Root: freeTerminalsRoot + ":1", Name: "one"}, {Root: freeTerminalsRoot + ":2", Name: "two"}, {Root: freeTerminalsRoot + ":3", Name: "empty"}}
	write(terminalSpacesFile(store), spaces)
	for _, space := range spaces[:3] {
		write(keptTerminalsFile(store, space.Root), keptTerminals{Root: space.Root, Sessions: []keptTerminal{{Session: 1, Group: 1, Dir: root}}})
	}
	s.startSpaces()
	terminalsWait(t, tt, updated, "a shell in each workspace", func() bool {
		for _, saved := range spaces[:3] {
			space := s.terminals.space(saved.Root)
			if space == nil || space.tab == nil || space.tab.app.terminalSessionCount() != 1 || space.tab.app.term.sessions[0].pane == nil {
				return false
			}
		}
		return true
	})
	if s.activeTab().isTerminals() {
		t.Error("the window went to the Terminals page by itself")
	}
	terminalsWait(t, tt, updated, "the last workspace", func() bool { return s.terminals.space(spaces[3].Root).tab != nil })
	if n := s.terminals.space(spaces[3].Root).tab.app.terminalSessionCount(); n != 0 {
		t.Errorf("a workspace without terminals got %d", n)
	}
}
