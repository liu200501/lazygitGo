package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// What hangs is waited for once, and what it says late is the next answer.
func TestPatientWaitsOnce(t *testing.T) {
	var p patient[string, int]
	open, runs := make(chan struct{}), 0
	work := func() int { runs++; <-open; return 7 }
	if _, ok := p.do("a", 20*time.Millisecond, work); ok {
		t.Fatal("it answered")
	}
	begun := time.Now()
	if _, ok := p.do("a", time.Minute, work); ok || time.Since(begun) > time.Second {
		t.Fatalf("waited again, %v", time.Since(begun))
	}
	if got, ok := p.do("b", time.Second, func() int { return 1 }); !ok || got != 1 {
		t.Fatal("it holds up another")
	}
	close(open)
	for range 100 {
		if got, ok := p.do("a", 0, work); ok {
			if got != 7 || runs != 1 {
				t.Fatalf("%d after %d runs", got, runs)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the late answer is lost")
}

// A program whose name says nothing is the agent its environment names, unless
// the shell has that for everything in it.
func TestNamedAgents(t *testing.T) {
	table := []Process{{PID: 1, Name: "bash"}, {PID: 2, Parent: 1, Name: "box"}, {PID: 3, Parent: 2, Name: "bash"}}
	look := func(names map[int]string, words map[int][]string) Running {
		return search{processes: table, arguments: func(pid int) []string { return words[pid] }, startedAfter: func(int, int) bool { return true },
			named: func(pid int) string { return names[pid] }}.find([]int{1})[1]
	}
	if got := look(map[int]string{2: "codex", 3: "codex"}, nil); got.ID != "codex" || got.PID != 2 {
		t.Errorf("the wrapper is %+v", got)
	}
	if got := look(map[int]string{1: "codex", 2: "codex", 3: "codex"}, nil); got.ID != "" {
		t.Errorf("named for the whole shell: %+v", got)
	}
	if got := look(map[int]string{2: "nothing"}, nil); got.ID != "" || got.Program != "bash" && got.Program != "box" {
		t.Errorf("an unknown name: %+v", got)
	}
	table = []Process{{PID: 1, Name: "bash"}, {PID: 2, Parent: 1, Name: "bash"}}
	if got := look(map[int]string{2: "pi"}, map[int][]string{2: {"bash"}}); got.ID != "" {
		t.Errorf("a shell to type in: %+v", got)
	}
	if got := look(map[int]string{2: "pi"}, map[int][]string{2: {"bash", "run.sh"}}); got.ID != "pi" {
		t.Errorf("a script: %+v", got)
	}
}

func TestHeldAgentIsTheSameProcess(t *testing.T) {
	table := []Process{{PID: 1, Name: "bash", Group: 1, Foreground: 1, Birth: 5}, {PID: 2, Parent: 1, Name: "claude", Group: 2, Foreground: 1, Birth: 9}}
	for born, want := range map[int64]bool{9: true, 0: true, 8: false} {
		got := search{processes: table, arguments: func(int) []string { return nil }, startedAfter: func(int, int) bool { return true },
			held: map[int]Held{1: {2, born}}}.find([]int{1})[1]
		if got.Behind != want || want && got.Birth != 9 {
			t.Errorf("held since %d: %+v", born, got)
		}
	}
	self := Running{Kind: KindOf("claude"), PID: os.Getpid(), Birth: bornAt(os.Getpid())}
	if !Runs(self) {
		t.Error("this process does not run")
	}
	if self.Birth++; Runs(self) {
		t.Error("another one's birth is taken for its own")
	}
}

func TestHermesLauncher(t *testing.T) {
	long := "import os, re, sys\nos.environ.pop('PYTHONHOME', None)\nsys.path.insert(0, '/x')\nimport hermes_bootstrap\nif sys.argv[1:2] == ['--run-module']:\n    sys.exit(0)\n" +
		"from hermes_cli.main import main\nsys.argv[0] = re.sub(r'(-script\\.pyw|\\.exe)?$', '', sys.argv[0])\nsys.exit(main())\n"
	for _, c := range []struct {
		words        []string
		want, upkeep bool
	}{
		{[]string{"python3.11", "-I", "-c", long}, true, false},
		{[]string{"python", "-I", "-c", strings.ReplaceAll(long, "\n", "\r\n"), "chat"}, true, false},
		{[]string{"python", "-I", "-c", long, "update"}, true, true},
		{[]string{"python", "-I", "-c", long, "--run-module", "x"}, false, false},
		{[]string{"python", "-c", long}, false, false},
		{[]string{"python", "-I", "-c", "print('from hermes_cli.main import main')"}, false, false},
	} {
		kind, upkeep, ok := finder{}.identify(c.words[0], c.words)
		if ok != c.want || ok && kind.ID != "hermes" || upkeep != c.upkeep {
			t.Errorf("%q: %v %v %v", c.words[4:], kind, upkeep, ok)
		}
	}
}

func TestReportedStates(t *testing.T) {
	folder := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	kimi := Running{Kind: KindOf("kimi"), PID: os.Getpid()}
	for text, want := range map[string]State{`{"state":"working"}`: Working, `{"state":"blocked"}`: Waiting, `{"state":"idle","pid":` + strconv.Itoa(os.Getpid()) + `}`: Idle,
		`{"state":"idle","pid":1}`: Unknown, `{"sta`: Unknown, ``: Unknown} {
		write("p.kimi.state", text)
		if got := ReportedState(folder, "p", kimi); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
	write("p.claude.state", `{"state":"working"}`)
	if got := ReportedState(folder, "p", Running{Kind: KindOf("claude"), PID: os.Getpid()}); got != Unknown {
		t.Errorf("one that has no hook for it: %v", got)
	}
}

// The script that settings run notes the state it is given beside the conversation.
func TestSessionHookNotesState(t *testing.T) {
	reports := t.TempDir()
	r, _ := reporterOf("kimi")
	script := filepath.Join(t.TempDir(), filepath.Base(r.script()))
	if err := os.WriteFile(script, r.source(), 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sh", script, "kimi", "blocked")
	if runtime.GOOS == "windows" {
		command = exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script, "kimi", "blocked")
	}
	command.Env = append(os.Environ(), "LAZYGITGO_PANE_ID=p", ReportsVariable+"="+reports)
	command.Stdin = strings.NewReader(`{"session_id":"k-1"}`)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	running := Running{Kind: KindOf("kimi"), PID: os.Getpid()}
	if state, id := ReportedState(reports, "p", running), Reported(reports, "p", running); state != Waiting || id != "k-1" {
		t.Errorf("noted %v and %q", state, id)
	}
}

// The plugins run in the agents' own JavaScript, which Node stands in for.
func TestPluginsNoteStates(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node")
	}
	run := func(kind, driver string) string {
		t.Helper()
		dir := t.TempDir()
		r, _ := reporterOf(kind)
		name := "plugin.mjs"
		if strings.HasSuffix(r.script(), ".ts") {
			name = "plugin.mts"
		}
		if err := os.WriteFile(filepath.Join(dir, name), r.source(), 0o600); err != nil {
			t.Fatal(err)
		}
		head := `import * as plugin from "./` + name + `"; import { readFileSync } from "node:fs"; import { join } from "node:path";
const said = []; const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const see = () => { const now = JSON.parse(readFileSync(join(process.env.LAZYGITGO_AGENT_REPORTS, "p.` + kind + `.state"), "utf8")); if (now.pid !== process.pid) throw "pid"; said.push(now.state); };
`
		if err := os.WriteFile(filepath.Join(dir, "driver.mjs"), []byte(head+driver+`
console.log(said.join(" "));`), 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(node, "--no-warnings", filepath.Join(dir, "driver.mjs"))
		command.Env = append(os.Environ(), "LAZYGITGO_PANE_ID=p", ReportsVariable+"="+dir)
		out, err := command.CombinedOutput()
		if err != nil {
			if strings.Contains(string(out), "ERR_UNKNOWN_FILE_EXTENSION") {
				t.Skip("this Node does not run TypeScript")
			}
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	server := `
const hooks = await plugin.LazygitGoSession(); see();
const event = async (type, properties) => { await hooks.event({ event: { type, properties } }); see(); };
await hooks["chat.message"]({ sessionID: "ses_a" }); see();
await event("session.updated", { info: { id: "ses_b", parentID: "ses_a" } });
await event("session.status", { sessionID: "ses_b", status: { type: "busy" } });
await event("permission.asked", { id: "per_1", sessionID: "ses_b" });
await event("permission.replied", { requestID: "per_1", sessionID: "ses_b" });
await event("question.asked", { id: "que_1", sessionID: "ses_a" });
await event("session.idle", { sessionID: "ses_b" });
await event("session.idle", { sessionID: "ses_a" });`
	for _, kind := range []string{"opencode", "kilo"} {
		if got := run(kind, server); got != "idle working working working blocked working blocked blocked idle" {
			t.Errorf("%s: %s", kind, got)
		}
	}
	agent := `
const on = {}; let idle = true;
plugin.default({ on: (name, hear) => { on[name] = hear; } });
const ctx = { hasUI: true, mode: "tui", isIdle: () => idle, sessionManager: { getSessionId: () => "s-1" } };
on.session_start({}, ctx); see();
idle = false; on.agent_start({}, ctx); see();
on.tool_approval_requested({}, ctx); see();
on.tool_approval_resolved({}, ctx); see();
on.agent_end({ messages: [{ role: "assistant", stopReason: "stop" }] }, ctx); await wait(500); see();
idle = true; await wait(1100); see();
on.agent_start({}, ctx); on.agent_end({ messages: [{ role: "assistant", stopReason: "error" }] }, ctx); await wait(500); see();
on.agent_settled({}, ctx); await wait(100); see();`
	for _, kind := range []string{"pi", "omp"} {
		if got := run(kind, agent); got != "idle working blocked working working idle working idle" {
			t.Errorf("%s: %s", kind, got)
		}
	}
}

// A later file of rules counts by agent, and what is not understood is left out.
func TestLaterRules(t *testing.T) {
	t.Cleanup(func() { laterRules.Store(nil) })
	if taken, err := TakeRules(herdrRules); err != nil || taken != 0 {
		t.Fatalf("the rules it has already: %d, %v", taken, err)
	}
	// Every set that comes with the app is one that would be understood.
	if taken, err := TakeRules([]byte(strings.ReplaceAll(string(herdrRules), `"version": "2026.`, `"version": "2099.`))); err != nil || taken != len(shippedRules()) {
		t.Fatalf("took %d of %d, %v", taken, len(shippedRules()), err)
	}
	shown := Shown{Screen: "nothing it knows of\nnew words"}
	set := func(id, version, rest string) string {
		return `{"agents":[{"id":"` + id + `","version":"` + version + `","rules":[{"id":"x","state":"working","priority":9999,"region":"whole_recent","contains":["New words"]` + rest + `}]}]}`
	}
	for _, c := range []struct {
		data  string
		taken int
	}{{set("codex", "2099.1", ""), 1}, {set("codex", "2020.1", ""), 0}, {set("codex", "2099.1", `,"smells":["x"]`), 0}, {set("codex", "2099.1", `,"regex":["("]`), 0},
		{strings.Replace(set("codex", "2099.1", ""), "whole_recent", "left_half", 1), 0}, {set("../x", "2099.1", ""), 0}} {
		taken, err := TakeRules([]byte(c.data))
		if err != nil || taken != c.taken || (ReadScreen("codex", shown).State == Working) != (c.taken == 1) {
			t.Errorf("%s: %d, %v", c.data, taken, err)
		}
	}
	for _, data := range []string{"", "<html>", "{}"} {
		if _, err := TakeRules([]byte(data)); err == nil {
			t.Errorf("%q was taken", data)
		}
	}
	if !laterVersion("2026.10.1", "2026.9.30.2") || laterVersion("2026.1", "2026.1.0") {
		t.Error("versions")
	}
}
