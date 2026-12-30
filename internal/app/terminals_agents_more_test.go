package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func onMac(t *testing.T) {
	t.Helper()
	original := terminalOnMac
	terminalOnMac = true
	t.Cleanup(func() { terminalOnMac = original })
}

func TestOptionIsAltByTheKeyboard(t *testing.T) {
	onMac(t)
	original := keyboardLayout
	t.Cleanup(func() { keyboardLayout = original })
	for _, step := range []struct {
		setting, layout string
		want            bool
	}{
		{optionAuto, "com.apple.keylayout.ABC", true}, {optionAuto, "com.apple.keylayout.US", true},
		{optionAuto, "com.apple.keylayout.German", false}, {optionAuto, "", false},
		{optionAlt, "com.apple.keylayout.German", true}, {optionText, "com.apple.keylayout.US", false},
	} {
		keyboardLayout = func() string { return step.layout }
		if got := optionIsAlt(step.setting); got != step.want {
			t.Errorf("%+v: %v", step, got)
		}
	}
	terminalOnMac = false
	if optionIsAlt(optionAlt) {
		t.Error("it is for macOS")
	}
}

// The keys by which macOS edits a line reach the shell as what it knows.
func TestMacKeysEditTheLine(t *testing.T) {
	onMac(t)
	peers := make(chan monitoredTerminalPeer, 1)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	h.refresh()
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell", func() bool { return h.app.activeTerminal() != nil && h.app.activeTerminal().pane != nil })
	peer := <-peers
	h.waitFor(t, "the keyboard", h.app.terminalFocused)
	for key, want := range macLineKeys {
		h.tester.Key(key.mods, key.key)
		_ = peer.SetReadDeadline(time.Now().Add(5 * time.Second))
		got := make([]byte, 16)
		n, err := peer.Read(got)
		if err != nil || string(got[:n]) != want {
			t.Errorf("%+v sent %q (%v), want %q", key, got[:n], err, want)
		}
	}
}

func TestAddressIn(t *testing.T) {
	id := "59e6b99916ba1e73"
	for _, step := range []struct {
		line string
		at   int
		ok   bool
	}{
		{id, 0, true}, {`"` + id + `",`, 16, true}, {"in " + id + ".", 3, true}, {"in " + id, 2, false},
		{id + "a", 3, false}, {"x" + id, 3, false}, {"59E6b99916ba1e73", 3, false}, {id, -1, false}, {id, 16, false},
	} {
		from, to, ok := addressIn([]rune(step.line), step.at)
		if ok != step.ok || ok && string([]rune(step.line)[from:to]) != id {
			t.Errorf("%q at %d: %d to %d, %v", step.line, step.at, from, to, ok)
		}
	}
}

func agentsInShells(t *testing.T, st *terminalsState, refs []termhost.Ref) {
	t.Helper()
	found := map[int]agents.Running{}
	st.running = slices.Clone(st.running)
	for i := range st.running {
		if at := slices.Index(refs, st.running[i].Ref); at >= 0 {
			found[st.running[i].PID] = agents.Running{Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: 9000 + at, Birth: 1}
		}
	}
	original := agentRuns
	agentRuns = func(agents.Running) bool { return true }
	t.Cleanup(func() { agentRuns = original })
	st.setAgents(found)
	st.followTerminals(time.Now())
}

// A click on the ID of a terminal, in the text of another, shows it over the page.
func TestClickOnATerminalsID(t *testing.T) {
	st, a, tt, updated, refs := shellsReadOnce(t, 2)
	pane := a.term.sessions[0].pane
	pane.Send([]byte("printf '%s\\n' " + refs[1].ID + "\r"))
	terminalsWait(t, tt, updated, "the ID", func() bool { return strings.Contains(pane.Text(), "\n"+refs[1].ID) })
	tt.Frame()
	_, mods := ui.Shift, ui.Ctrl
	if terminalOnMac {
		mods = ui.Super
	}
	tt.HoldModifiers(mods)
	var at ui.Point
	link := ""
search:
	for y := float32(40); y < 800; y += 8 {
		for x := float32(200); x < 1000; x += 60 {
			tt.MoveTo(ui.Point{X: x, Y: y})
			if link, _, _ = pane.HoveredLink(); link == refs[1].ID {
				at = ui.Point{X: x, Y: y}
				break search
			}
		}
	}
	if link != refs[1].ID {
		t.Fatal("the ID is no link")
	}
	cardShot(t, tt, "address-link")
	tt.Press(at, mods)
	tt.Release(at)
	tt.HoldModifiers(0)
	terminalsWait(t, tt, updated, "the terminal over the page", st.peeking)
	if st.peek.id != a.term.sessions[1].id {
		t.Fatalf("it shows %d", st.peek.id)
	}
	cardShot(t, tt, "address-peek")
	if st.shell.terminalAddress("0123456789abcdef", true) || a.terminalAddress("0123456789abcdef", false) {
		t.Fatal("no terminal has that ID")
	}
}

func TestPinnedAgentsAreAtTheTop(t *testing.T) {
	st, a, tt, updated, refs := shellsReadOnce(t, 3)
	agentsInShells(t, st, refs)
	for i := range st.running { // the third is a sub-agent of the first
		if st.running[i].Ref == refs[2] {
			st.running[i].Name, st.running[i].NamePID, st.running[i].Parent = "docs", 9002, refs[0].ID
		}
	}
	keys := map[termhost.Ref]string{}
	for _, entry := range st.agentEntries() {
		keys[entry.ref] = entry.key
	}
	first, second, third := keys[refs[0]], keys[refs[1]], keys[refs[2]]
	rows := func() (all []string) {
		for _, group := range st.agentGroups() {
			all = append(all, group.rows...)
		}
		return all
	}
	if got := rows(); !slices.Equal(got, []string{first, third, second}) {
		t.Fatalf("at first %v", got)
	}
	st.togglePin(second)
	st.togglePin(third)
	for _, byState := range []bool{true, false} {
		st.agentsByState = byState
		groups := st.agentGroups()
		if groups[0].title != tr("Pinned") || !slices.Contains(groups[0].rows, second) || !slices.Contains(groups[0].rows, third) || len(rows()) != 3 {
			t.Fatalf("by state %v: %+v", byState, groups)
		}
	}
	if st.agentDepth(third) != 0 || st.helpersBelow(st.agentTree(), first) != 0 {
		t.Fatalf("depth %d, %d below", st.agentDepth(third), st.helpersBelow(st.agentTree(), first))
	}
	for range 4 {
		updated.flushPending()
		redraw()
		tt.Frame()
	}
	cardShot(t, tt, "agents-pinned")
	// The process that keeps the terminal knows it, for the next window.
	store := a.terminalStore()
	terminalsWait(t, tt, updated, "the pin to be kept", func() bool {
		return slices.ContainsFunc(store.List(context.Background()), func(info termhost.Info) bool { return info.Ref == refs[1] && info.PinnedPID == 9001 })
	})
	st.togglePin(second)
	st.togglePin(third)
	if got := rows(); !slices.Equal(got, []string{first, third, second}) {
		t.Fatalf("after letting go %v", got)
	}
}

// The menu beside the button for another tab starts a program in one.
func TestStartAnAgentInANewTab(t *testing.T) {
	original := agentProgram
	agentProgram = func(name string) (string, error) {
		if name == "true" {
			return "/usr/bin/true", nil
		}
		return "", errors.New("not here")
	}
	startable.Lock()
	startable.read, startable.list = false, nil
	startable.Unlock()
	t.Cleanup(func() {
		startable.Lock()
		defer startable.Unlock()
		agentProgram, startable.read, startable.reading, startable.list = original, false, false, nil
	})
	s, tt, updated, repo := cardShell(t)
	a := repo.app
	if err := tt.Click(tr("Start an agent")); err != nil || !tt.HasText(tr("No coding agents were found on this computer.")) {
		t.Fatalf("no note that there are none: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	s.settings.AgentPrograms, s.activeApp().settings.AgentPrograms, a.settings.AgentPrograms = "true, missing", "true, missing", "true, missing"
	if got := a.agentsToStart(); len(got) != 1 || got[0].command != "true" {
		t.Fatalf("to start: %+v", got)
	}
	if err := tt.Click(tr("Start an agent")); err != nil {
		t.Fatal(err)
	}
	cardShot(t, tt, "start-agent")
	if err := tt.Click("true"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "the program in another tab", func() bool {
		return len(a.term.sessions) == 2 && a.term.active == 1 && a.term.sessions[1].pane != nil && strings.Contains(a.term.sessions[1].pane.Text(), "true")
	})
	startable.Lock()
	for _, id := range []string{"claude", "codex", "opencode", "gemini", "aider"} {
		startable.list = append(startable.list, startableAgent{agents.Kind{ID: id, Name: id}, id})
	}
	startable.reading = true // these stay
	startable.Unlock()
	if err := tt.Click(tr("Start an agent")); err != nil {
		t.Fatal(err)
	}
	cardShot(t, tt, "start-agent-menu")
}
