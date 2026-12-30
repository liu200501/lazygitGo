package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/plugins/terminal"
)

func followedShell(t *testing.T) (*terminalsState, *fakeNotifier, func() []string) {
	s, _, updated, notifier := noticeShell(t)
	st := &s.terminals
	st.running = []termhost.Info{{Ref: termhost.Ref{Host: "h.sock", ID: "1"}, Root: "/work/other", PID: 7}}
	return st, notifier, func() []string {
		settleNotices(t, s, updated)
		return notifier.take()
	}
}

// An agent that a scan misses while its process goes on is not over.
func TestAMissedScanEndsNoAgent(t *testing.T) {
	st, _, news := followedShell(t)
	alive := true
	original := agentRuns
	agentRuns = func(agents.Running) bool { return alive }
	t.Cleanup(func() { agentRuns = original })
	run := agents.Running{Kind: agents.Kind{ID: "qwen", Name: "Qwen"}, PID: 70, Birth: 5}
	st.running[0].Progress = "4;3"
	now := time.Now()
	read := func(found map[int]agents.Running) agentMark {
		st.setAgents(found)
		now = now.Add(agentStartup)
		st.followTerminals(now)
		if st.status[7] == nil {
			return markNone
		}
		return st.status[7].mark()
	}
	read(map[int]agents.Running{7: run})
	if got := read(map[int]agents.Running{7: run}); got != markWorking {
		t.Fatalf("at work: %v", got)
	}
	for i := 1; i < agentMisses; i++ {
		if got := read(nil); got != markWorking || len(news()) != 0 {
			t.Fatalf("missed %d times: %v", i, got)
		}
	}
	if got := read(map[int]agents.Running{7: run}); got != markWorking || len(st.missed) != 0 {
		t.Fatalf("seen again: %v, %v", got, st.missed)
	}
	for range agentMisses {
		read(nil)
	}
	if got := news(); st.status[7] != nil || len(got) != 1 {
		t.Fatalf("not seen for long: %v", got)
	}
	st.left = nil // what the one before left would not count
	read(map[int]agents.Running{7: run})
	read(map[int]agents.Running{7: run})
	if alive = false; read(nil) != markNone || len(news()) != 1 {
		t.Fatal("one whose process is over is still there")
	}
	// The same number is not the same process.
	alive = true
	read(map[int]agents.Running{7: run})
	first := st.status[7]
	run.Birth++
	if read(map[int]agents.Running{7: run}); st.status[7] == first {
		t.Fatal("another process with its number is taken for it")
	}
}

// A system that does not answer says nothing of the agents on it.
func TestASilentSystemIsNoNews(t *testing.T) {
	st, _, news := followedShell(t)
	run := agents.Running{Kind: agents.Kind{ID: "qwen", Name: "Qwen"}, PID: 70, Away: true}
	st.running[0].Progress = "4;3"
	now := time.Now()
	for _, found := range []map[int]agents.Running{{7: run}, {7: run}, {}} {
		st.setAgents(found)
		now = now.Add(agentStartup)
		st.followTerminals(now)
	}
	if got := news(); len(got) != 0 {
		t.Fatalf("told %q", got)
	}
}

// What an agent says itself goes before its screen, also in a shell that no page
// shows, and a title it sets is its own even where the one before had the same.
func TestAgentsTellTheirState(t *testing.T) {
	st, _, _ := followedShell(t)
	now := time.Now()
	read := func(run agents.Running) agentMark {
		st.setAgents(map[int]agents.Running{7: run})
		for range 2 {
			now = now.Add(agentStartup)
			st.followTerminals(now)
		}
		return st.status[7].mark()
	}
	pi := agents.Running{Kind: agents.Kind{ID: "omp", Name: "Oh My Pi"}, PID: 70}
	st.says = map[int]agents.State{7: agents.Working}
	if got := read(pi); got != markWorking {
		t.Errorf("by its hook: %v", got)
	}
	st.running[0].Programs = []termhost.ProgramReport{{State: int(terminal.ProgramBlocked), App: "omp"}}
	if got := read(pi); got != markWaiting {
		t.Errorf("by the terminal: %v", got)
	}
	st.running[0].Programs = []termhost.ProgramReport{{State: int(terminal.ProgramWorking), App: "Mine"}}
	if got := read(agents.Running{PID: 80, Program: "mine"}); got != markWorking || st.found[7].Name != "Mine" {
		t.Errorf("one known by its reports: %v, %+v", got, st.found[7])
	}
	st.running[0].Programs, st.says = nil, nil
	claude := func(pid int) agents.Running {
		return agents.Running{Kind: agents.Kind{ID: "claude", Name: "Claude Code"}, PID: pid}
	}
	title, screen := shows(agents.Working)
	if title == "" {
		t.Fatal("the test needs a title")
	}
	st.running[0].Title, st.running[0].Screen, st.running[0].Titles = title, screen, 3
	read(claude(90))
	st.running[0].Screen = ""
	left := read(claude(91))
	st.running[0].Titles++
	if own := read(claude(91)); left == markWorking || own != markWorking {
		t.Errorf("left behind: %v, its own: %v", left, own)
	}
}

func TestResumeLines(t *testing.T) {
	note := agentNote{Agent: "pi", Command: "pi\x00--session\x00/home/me/it's $HOME.jsonl"}
	for shell, want := range map[string]string{
		"zsh": `pi --session '/home/me/it'\''s $HOME.jsonl'`, "pwsh": `pi --session '/home/me/it''s $HOME.jsonl'`, "cmd": `pi --session "/home/me/it's $HOME.jsonl"`,
	} {
		if got := typedResume(note.resume(), shell); got != want {
			t.Errorf("%s: %s", shell, got)
		}
	}
	if got := typedResume("\x00C:\\my tools\\pi.exe\x00x", "pwsh"); got != `& 'C:\my tools\pi.exe' x` {
		t.Errorf("a path: %s", got)
	}
	if got := typedResume("\x00pi\x00a\nrm -rf ~", "bash"); got != "" {
		t.Errorf("a line end: %q", got)
	}
	if got := typedResume("claude --resume x", "cmd"); got != "claude --resume x" {
		t.Errorf("a known agent: %s", got)
	}
}

func TestAgentRulesAreKept(t *testing.T) {
	rules := `{"agents":[{"id":"codex","version":"2099.1","rules":[{"id":"x","state":"working","priority":9999,"region":"whole_recent","contains":["brand new words"]}]}]}`
	shipped, err := os.ReadFile("../agents/herdr/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = agents.TakeRules(shipped) })
	asked, answer := 0, rules
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Header.Get("If-None-Match") == `"one"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"one"`)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	original := agentRulesAddress
	agentRulesAddress = server.URL
	t.Cleanup(func() { agentRulesAddress = original })
	dir := t.TempDir()
	for range 2 {
		if err := updateAgentRules(dir); err != nil {
			t.Fatal(err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, agentRulesFile)); string(data) != rules || asked != 2 {
		t.Fatalf("kept %q after %d questions", data, asked)
	}
	if got := agents.ReadScreen("codex", agents.Shown{Screen: "brand new words"}); got.State != agents.Working {
		t.Errorf("the rules do not count: %+v", got)
	}
	answer = "<html>sign in</html>"
	other := t.TempDir()
	if err := updateAgentRules(other); err == nil {
		t.Error("a page of something else was taken")
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Errorf("and kept: %v", entries)
	}
}
