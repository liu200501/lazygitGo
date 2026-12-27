package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/ui"
)

func TestAgentStatusOverReads(t *testing.T) {
	for _, test := range []struct {
		name  string
		reads string
		seen  bool
		mark  agentMark
		news  []agentNews
	}{
		{"works and finishes", "wii", false, markDone, []agentNews{newsDone}},
		{"finishes for all to see", "wI", false, markDone, []agentNews{newsDone}},
		{"pauses between two steps", "wiw", false, markWorking, nil},
		{"finishes in view", "wii", true, markIdle, []agentNews{newsDoneSeen}},
		{"asks once", "waa", false, markWaiting, []agentNews{newsWaiting}},
		{"asks, is answered, finishes", "waawii", false, markDone, []agentNews{newsWaiting, newsDone}},
		{"asks, and that was all", "aI", false, markDone, []agentNews{newsWaiting, newsDone}},
		{"idle from the start", "iii", false, markIdle, nil},
		{"has a question as it starts", "a", false, markWaiting, []agentNews{newsWaiting}},
		{"asks in view", "wa", true, markWaiting, []agentNews{newsWaiting}},
		{"asks, and hides it for a while", "wassssss", false, markWaiting, []agentNews{newsWaiting}},
		{"finishes once", "wiiiii", false, markDone, []agentNews{newsDone}},
		{"tells nothing any more", "wu", false, markRunning, nil},
	} {
		now := time.Now()
		st := agentStatus{started: now}
		if news := st.take(agents.Reading{State: agents.Waiting}, false, now.Add(agentStartup/2)); news != newsNone || st.mark() != markRunning {
			t.Fatalf("read before it has drawn itself: %v", news)
		}
		now = now.Add(agentStartup)
		var news []agentNews
		for _, letter := range test.reads {
			read := map[rune]agents.Reading{'w': {State: agents.Working}, 'a': {State: agents.Waiting}, 'i': {State: agents.Idle},
				'I': {State: agents.Idle, Visible: true}, 's': {Skip: true}, 'u': {}}[letter]
			if n := st.take(read, test.seen, now); n != newsNone {
				news = append(news, n)
			}
			now = now.Add(time.Second)
		}
		if st.mark() != test.mark || !slices.Equal(news, test.news) {
			t.Errorf("%s: mark %v, news %v", test.name, st.mark(), news)
		}
	}
}

// shows is what Claude Code has for its title and on its screen in a state.
func shows(state agents.State) (title, screen string) {
	switch state {
	case agents.Working:
		return "⠐ work", ""
	case agents.Waiting:
		return "✳ work", "Do you want to proceed?\n❯ 1. Yes\n  2. No\n\nEsc to cancel · Tab to amend"
	}
	return "✳ work", "────\n❯ \n────"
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
		now = now.Add(time.Second)
		st.found = map[int]agents.Running{7: {Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: 70}}
		st.running[0].Title, st.running[0].Screen = shows(state)
		if program != "" {
			st.found[8] = agents.Running{PID: 80, Program: program}
		}
		st.followTerminals(now)
		settleNotices(t, s, updated)
		return notifier.take()
	}
	for range 5 {
		if got := read(agents.Working, "make"); len(got) != 0 {
			t.Fatalf("told of work: %q", got)
		}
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
	// The terminal's own tab says so too, and until when it was not looked at.
	shows := func() agentMark { return st.shellMark(func(entry agentEntry) bool { return entry.pid == 8 }) }
	if got := shows(); got != markDone {
		t.Fatalf("the ended command shows %v", got)
	}
	st.commands[8] = commandRun{ended: true, seen: true}
	if got := shows(); got != markIdle {
		t.Fatalf("one that was looked at shows %v", got)
	}
	// A short one is not worth it, nor what was turned off.
	read(agents.Working, "ls")
	if got := read(agents.Working, ""); len(got) != 0 {
		t.Fatalf("a short command: %q", got)
	}
	if got := shows(); got != markNone {
		t.Fatalf("a short command shows %v", got)
	}
	s.currentSettings().NotifyAgentDoneOff = true
	read(agents.Idle, "")
	if got := read(agents.Idle, ""); len(got) != 0 || st.status[7].mark() != markDone {
		t.Fatalf("done, turned off: %q", got)
	}
}

// What an agent left in the terminal says nothing of the next one, and one that
// is suspended stays as it was, whatever the shell shows.
func TestAgentsAreReadByTheirOwnSignals(t *testing.T) {
	s, _, _, _ := noticeShell(t)
	st := &s.terminals
	st.running = []termhost.Info{{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/other", PID: 7}}
	now := time.Now()
	read := func(run agents.Running, progress string) agentMark {
		st.found = map[int]agents.Running{}
		if run.ID != "" {
			st.found[7] = run
		}
		st.running[0].Progress = progress
		for range 2 {
			now = now.Add(agentStartup)
			st.followTerminals(now)
		}
		return st.status[7].mark()
	}
	qwen := agents.Running{Kind: agents.Kind{ID: "qwen", Name: "Qwen"}, PID: 70}
	if got := read(qwen, "4;3"); got != markWorking {
		t.Fatalf("at work: %v", got)
	}
	behind := qwen
	behind.Behind = true
	if got := read(behind, "4;0;0"); got != markWorking {
		t.Fatalf("suspended: %v", got)
	}
	read(qwen, "4;3")
	read(agents.Running{}, "4;3")
	kiro := agents.Running{Kind: agents.Kind{ID: "kiro", Name: "Kiro"}, PID: 71}
	if got := read(kiro, "4;3"); got != markIdle {
		t.Fatalf("the progress of the one before: %v", got)
	}
	read(kiro, "4;0;0")
	if got := read(kiro, "4;3"); got != markWorking {
		t.Fatalf("its own progress: %v", got)
	}
}

// The processes are left alone while all agents rest.
func TestWhenProcessesAreRead(t *testing.T) {
	s, _, _, _ := noticeShell(t)
	st := &s.terminals
	st.running = []termhost.Info{{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/other", PID: 7, Screen: "one"}}
	now := time.Now()
	due := func(after time.Duration) bool { return st.scanDue(now.Add(after)) }
	st.scanned = now
	if due(agentsReadEvery) || !due(shellsReadEvery) {
		t.Error("a shell without an agent")
	}
	run := agents.Running{Kind: agents.Kind{ID: "codex", Name: "Codex"}, PID: 70}
	st.found = map[int]agents.Running{7: run}
	st.followTerminals(now)
	st.followTerminals(now)
	if due(shellsReadEvery) || !due(processesReadEvery) {
		t.Error("an agent that rests")
	}
	st.running[0].Screen = "two"
	st.followTerminals(now)
	if !due(agentsReadEvery) {
		t.Error("an agent that shows something new")
	}
	st.stirred = false
	run.Behind = true
	st.found = map[int]agents.Running{7: run}
	if !due(shellsReadEvery) {
		t.Error("a suspended agent")
	}
}

func TestPaletteListsTerminals(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Branch: "main"})
	st := &s.terminals
	st.running = []termhost.Info{
		{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/one", Title: "logs", PID: 7},
		{Ref: termhost.Ref{Host: "h.sock", ID: "2"}, Root: "/work/two", PID: 8}}
	st.found = map[int]agents.Running{8: {Kind: agents.Kind{ID: "codex", Name: "Codex"}, PID: 80}}
	st.running[1].Screen = "Go on? [y/n]"
	st.followTerminals(time.Now())
	st.followTerminals(time.Now().Add(agentStartup))
	s.openCommandPaletteWithQuery("$")
	redraw()
	tt.Frame()
	finishFrames(tt)
	if !tt.HasText("Codex · two") || !tt.HasText("Needs you") || !tt.HasText("one · logs") {
		t.Fatalf("the palette does not list the terminals: %v", s.terminalSpecs())
	}
	for i := range st.running {
		st.running[i].Dir = filepath.Join("elsewhere", st.running[i].ID)
	}
	if place := s.terminalSpecs()[0].Detail; !strings.Contains(place, "elsewhere") {
		t.Fatalf("nothing tells the shell apart: %q", place)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-palette", tt)
	}
	// On Home it stays with the terminals.
	tt.Key(ui.Cmd, ui.KeyA)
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

// Only an agent that worked or asks makes a sound, and once: neither its start
// and its end at rest do, nor a command, nor what the user watched.
func TestAgentSoundsOnlyForWork(t *testing.T) {
	s, _, _, _ := noticeShell(t)
	st := &s.terminals
	played := []agentNews{}
	original := playAgentSound
	playAgentSound = func(news agentNews, _ soundChoice) { played = append(played, news) }
	t.Cleanup(func() { playAgentSound = original })
	st.running = []termhost.Info{{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/other", PID: 7}}
	now := time.Now()
	read := func(pid int, states ...agents.State) {
		for _, state := range states {
			st.found = map[int]agents.Running{7: {Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: pid}}
			st.running[0].Title, st.running[0].Screen = shows(state)
			if pid == 0 {
				st.found = map[int]agents.Running{7: {PID: 90, Program: "make"}}
			}
			st.sounded = time.Time{}
			now = now.Add(2 * time.Second)
			st.followTerminals(now)
		}
	}
	const w, a, i = agents.Working, agents.Waiting, agents.Idle
	expect := func(what string, want ...agentNews) {
		t.Helper()
		if !slices.Equal(played, want) {
			t.Fatalf("%s: %v, not %v", what, played, want)
		}
		played = played[:0]
	}
	read(70, i, i, i, i)
	expect("its start")
	read(70, w, w)
	read(71, i, i, i)
	expect("quit at work and started again", newsDone)
	read(0, i, i, i, i, i, i)
	st.found = nil
	st.followTerminals(now)
	expect("one that quit at rest, and a command")
	read(72, i, i, i, w, a, a, a, w, i, i, i, i)
	expect("work", newsWaiting, newsDone)
	// Watched as it came to rest, and left a moment later.
	var status agentStatus
	status.take(agents.Reading{State: w}, true, now)
	status.take(agents.Reading{State: i, Visible: true}, true, now)
	if news := status.take(agents.Reading{State: i}, false, now); news != newsNone {
		t.Fatalf("one that was watched: %v", news)
	}
	// It is heard only when the user asks for that, and not with the sounds off.
	hear := func(what string, want ...agentNews) {
		t.Helper()
		st.sounded = time.Time{}
		s.tellAgentNews(agentEntry{}, newsDoneSeen)
		expect(what, want...)
	}
	hear("watched")
	s.currentSettings().AgentSoundsWatched = true
	hear("watched, turned on", newsDoneSeen)
	s.currentSettings().AgentSoundsOff = true
	hear("watched, all sounds off")
}
