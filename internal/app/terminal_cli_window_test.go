package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// Workspaces, tabs and splits are made, arranged and closed by commands, and what
// is on show stays unless a command says otherwise.
func TestCommandsArrangeTerminals(t *testing.T) {
	data, root := keptTerminalFolders(t)
	t.Setenv(datadir.DataDirEnvironment, data)
	t.Setenv(termhost.PaneVariable, "")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	post := s.postMain
	s.postMain = func(fn func()) { updated.update(fn) }
	defer func() { s.postMain = post }()
	s.answerNotificationCommands()

	// The window works on while a command waits for it.
	run := func(args ...string) cliRun {
		t.Helper()
		ran := make(chan cliRun, 1)
		go func() { ran <- runCLI(t, args...) }()
		for {
			select {
			case got := <-ran:
				return got
			case <-time.After(5 * time.Millisecond):
				updated.flushPending()
				redraw()
				tt.Frame()
			}
		}
	}
	ask := func(args ...string) map[string]any {
		t.Helper()
		ran := run(args...)
		var told struct{ Result map[string]any }
		if err := json.Unmarshal([]byte(ran.out), &told); err != nil || ran.code != 0 {
			t.Fatalf("%q: %+v", args, ran)
		}
		return told.Result
	}
	at := func(from any, path string) string {
		t.Helper()
		for _, key := range strings.Split(path, ".") {
			from = from.(map[string]any)[key]
		}
		return from.(string)
	}
	made := ask("workspace", "create", "--cwd", root, "--label", "api")
	space, tab, pane := at(made, "workspace.workspace_id"), at(made, "tab.tab_id"), at(made, "root_pane.pane_id")
	if at(made, "workspace.label") != "api" || at(made, "root_pane.cwd") != root || s.activeTab().isTerminals() {
		t.Fatalf("made %v", made)
	}
	split := at(ask("pane", "split", pane, "--direction", "down", "--ratio", "0.7"), "pane.pane_id")
	layout := ask("pane", "layout", pane)["layout"].(map[string]any)["panes"].([]any)
	first, second := layout[0].(map[string]any), layout[1].(map[string]any)
	if len(layout) != 2 || first["pane_id"] != pane || second["pane_id"] != split || first["rect"].(map[string]any)["height"].(float64) < 69 || second["rect"].(map[string]any)["y"].(float64) < 69 {
		t.Fatalf("layout %v", layout)
	}
	ask("pane", "resize", pane, "--direction", "up", "--amount", "0.2")
	ask("pane", "swap", pane, "--direction", "down")
	layout = ask("pane", "layout", split)["layout"].(map[string]any)["panes"].([]any)
	if first = layout[0].(map[string]any); first["pane_id"] != split || first["rect"].(map[string]any)["height"].(float64) > 51 {
		t.Fatalf("after the swap %v", layout)
	}
	other := ask("tab", "create", "--workspace", space, "--label", "logs")
	otherTab := at(other, "tab.tab_id")
	if tabs := ask("tab", "list", "--workspace", space)["tabs"].([]any); len(tabs) != 2 || at(tabs[1], "label") != "logs" || at(tabs[0], "tab_id") != tab {
		t.Fatalf("tabs %v", tabs)
	}
	if moved := ask("pane", "move", split, "--tab", otherTab, "--split", "down"); at(moved, "pane.tab_id") != otherTab {
		t.Fatalf("moved %v", moved)
	}
	page := s.terminals.space(space).tab
	if front := page.app.activeTerminal(); front.keptRef.ID != pane {
		t.Fatalf("%s came to the front", front.keptRef.ID)
	}
	if named := ask("pane", "rename", split, "tail"); at(named, "pane.label") != "tail" {
		t.Fatalf("named %v", named)
	}
	focused := ask("pane", "focus", split)
	if focused["pane"].(map[string]any)["focused"] != true || !s.activeTab().isTerminals() || s.terminals.selected != space {
		t.Fatalf("focused %v on %s", focused, s.terminals.selected)
	}
	ask("pane", "close", split)
	ask("tab", "close", otherTab)
	for code, args := range map[string][]string{"pane_not_found": {"pane", "layout", split}, "tab_not_found": {"tab", "get", otherTab}, "pane_not_split": {"pane", "zoom", pane},
		"workspace_not_found": {"workspace", "focus", "nowhere"}, "workspace_is_first": {"workspace", "close", freeTerminalsRoot}, "invalid_cwd": {"tab", "create", "--cwd", filepath.Join(root, "gone")},
		"unsupported_agent_kind": {"agent", "start", "x", "--kind", "nobody", "--pane", pane}} {
		if got := run(args...).failure(t); got != code {
			t.Errorf("%q: %s", args, got)
		}
	}
	ask("workspace", "close", space)
	if s.terminals.space(space) != nil {
		t.Fatal("the workspace stays")
	}
	keptEnding.Wait()
}

func TestArrangingCommandsAreSaidRight(t *testing.T) {
	t.Setenv(datadir.DataDirEnvironment, t.TempDir())
	t.Setenv(termhost.PaneVariable, "")
	for _, args := range [][]string{{"pane", "split", "--direction", "over"}, {"pane", "split", "a", "b"}, {"pane", "split", "a", "--ratio", "3"}, {"tab", "rename", "x"},
		{"workspace", "create", "--focus", "--no-focus"}, {"agent", "start", "x"}, {"agent", "start", "x", "--kind", "claude"}} {
		if ran := runCLI(t, args...); ran.code != 2 || !strings.Contains(ran.errs, "usage:") {
			t.Errorf("%q: %+v", args, ran)
		}
	}
	if got := runCLI(t, "workspace", "list").failure(t); got != "no_foreground_client" {
		t.Errorf("without a window: %s", got)
	}
	if got := runCLI(t, "pane", "split").failure(t); got != "pane_not_found" {
		t.Errorf("outside a terminal: %s", got)
	}
}

func TestTypedWords(t *testing.T) {
	if line, ok := typedWords([]string{"--model", "x-1", "a b", "$HOME"}); !ok || line != "--model x-1 'a b' '$HOME'" {
		t.Errorf("%q, %v", line, ok)
	}
	if _, ok := typedWords([]string{"it's"}); ok {
		t.Error("an apostrophe is taken")
	}
}
