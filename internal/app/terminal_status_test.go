package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/ui"
)

func TestAgentStatusOverReads(t *testing.T) {
	const u, w, a, i = agents.Unknown, agents.Working, agents.Waiting, agents.Idle
	for _, test := range []struct {
		name  string
		reads []agents.State
		seen  bool
		mark  agentMark
		news  []agentNews
	}{
		{"works and finishes", []agents.State{w, w, i, i}, false, markDone, []agentNews{newsDone}},
		{"pauses between two steps", []agents.State{w, i, w}, false, markWorking, nil},
		{"finishes in view", []agents.State{w, i, i}, true, markIdle, nil},
		{"asks once", []agents.State{w, a, a}, false, markWaiting, []agentNews{newsWaiting}},
		{"asks, is answered, finishes", []agents.State{a, w, i, i}, false, markDone, []agentNews{newsWaiting, newsDone}},
		{"idle from the start", []agents.State{i, i, i}, false, markIdle, nil},
		{"cannot be read for a moment", []agents.State{w, u, u}, false, markWorking, nil},
		{"cannot be read any more", []agents.State{w, u, u, u, u, u}, false, markRunning, nil},
	} {
		var st agentStatus
		var news []agentNews
		for _, read := range test.reads {
			if n := st.take(read, test.seen); n != newsNone {
				news = append(news, n)
			}
		}
		same := len(news) == len(test.news)
		for k := range min(len(news), len(test.news)) {
			same = same && news[k] == test.news[k]
		}
		if st.mark() != test.mark || !same {
			t.Errorf("%s: mark %v, news %v", test.name, st.mark(), news)
		}
	}
}

// A closed repository's kept agent and command, told of by the notifications.
func TestTerminalsNotify(t *testing.T) {
	s, _, updated, notifier := noticeShell(t)
	st := &s.terminals
	ref := termhost.Ref{Host: "h.sock", ID: "1"}
	st.running = []termhost.Info{{Ref: ref, Root: "/work/other", Title: "", PID: 7}, {Ref: termhost.Ref{Host: "h.sock", ID: "2"}, Root: "/work/other", PID: 8}}
	now := time.Now()
	read := func(state agents.State, program string) []string {
		t.Helper()
		st.found = map[int]agents.Running{7: {Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: 70, State: state}}
		if program != "" {
			st.found[8] = agents.Running{PID: 80, Program: program}
		}
		st.followTerminals(now)
		settleNotices(t, s, updated)
		return notifier.take()
	}
	if got := read(agents.Working, "make"); len(got) != 0 {
		t.Fatalf("told of the first read: %q", got)
	}
	if got := read(agents.Waiting, "make"); len(got) != 1 || !strings.HasPrefix(got[0], "Claude Code needs you | other") {
		t.Fatalf("waiting: %q", got)
	}
	if got := s.terminals.markOf(func(agentEntry) bool { return true }); got != markWaiting {
		t.Fatalf("mark = %v", got)
	}
	now = now.Add(longOperation)
	if got := read(agents.Waiting, ""); len(got) != 1 || !strings.HasPrefix(got[0], "Command finished | make · other") {
		t.Fatalf("the long command: %q", got)
	}
	// A short one is not worth it, nor what was turned off.
	read(agents.Working, "ls")
	if got := read(agents.Working, ""); len(got) != 0 {
		t.Fatalf("a short command: %q", got)
	}
	s.currentSettings().NotifyAgentDoneOff = true
	read(agents.Idle, "")
	if got := read(agents.Idle, ""); len(got) != 0 || st.status[7].mark() != markDone {
		t.Fatalf("done, turned off: %q", got)
	}
}

func TestPaletteListsTerminals(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Branch: "main"})
	st := &s.terminals
	st.running = []termhost.Info{
		{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/one", Title: "logs", PID: 7},
		{Ref: termhost.Ref{Host: "h.sock", ID: "2"}, Root: "/work/two", PID: 8}}
	st.found = map[int]agents.Running{8: {Kind: agents.Kind{ID: "codex", Name: "Codex"}, PID: 80, State: agents.Waiting}}
	st.followTerminals(time.Now())
	s.openCommandPaletteWithQuery("$")
	redraw()
	tt.Frame()
	finishFrames(tt)
	if !tt.HasText("Codex · two") || !tt.HasText("Needs you") || !tt.HasText("one · logs") {
		t.Fatalf("the palette does not list the terminals: %v", s.terminalSpecs())
	}
	for i := range st.running {
		st.running[i].Dir = filepath.Join("elsewhere", st.running[i].Title)
	}
	if place := s.terminalSpecs()[0].Detail; !strings.Contains(place, "elsewhere") {
		t.Fatalf("nothing tells the shell apart: %q", place)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-palette", tt)
	}
	// On Home it stays with the terminals.
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("one")
	redraw()
	tt.Frame()
	if s.palette.query != "$one" || tt.HasText("Codex · two") {
		t.Fatalf("query %q", s.palette.query)
	}
	s.closeCommandPalette(false)
	for _, spec := range s.terminalSpecs() {
		if spec.Prefix != '$' {
			t.Fatalf("%+v", spec)
		}
	}
}
