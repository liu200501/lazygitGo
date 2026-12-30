package agents

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestMain also stands in for an agent, which waits until its input ends.
func TestMain(m *testing.M) {
	if os.Getenv("AGENTS_TEST_WAIT") != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

func TestIdentify(t *testing.T) {
	for _, test := range []struct {
		name      string
		arguments []string
		want      string
	}{
		{"claude.exe", nil, "claude"},
		{"Codex.EXE", nil, "codex"},
		{"2.1.332", []string{"claude", "--resume"}, "claude"}, // a versioned file, as on macOS
		{"node", []string{"node", "/usr/lib/node_modules/@anthropic-ai/claude-code/cli.js"}, "claude"},
		{"node.exe", []string{`C:\n\node.exe`, "--no-warnings", `C:\n\node_modules\@google\gemini-cli\dist\index.js`}, "gemini"},
		{"python3.12", []string{"/usr/bin/python3", "/home/u/.local/bin/aider", "--model", "x"}, "aider"},
		{"python.exe", []string{"python", "-m", "aider"}, "aider"},
		{"bun", []string{"bun", "/x/bin/opencode"}, "opencode"},
		{"node", []string{"node", "/home/u/claude-app/server.js"}, ""},
		{"node", []string{"node", "build.js", "/x/@openai/codex/cli.js"}, ""},
		{"node.exe", []string{"node", `C:\n\node_modules\@earendil-works\pi-coding-agent\dist\bundle\cli.js`}, "pi"},
		{"node", []string{"node", "/usr/bin/pi"}, "pi"},
		{"opencode.exe", nil, "opencode"},
		{"mine.exe", nil, "also:mine"},
		{"node", []string{"node", "/x/bin/mine"}, "also:mine"},
		{"cmd.exe", []string{"cmd.exe", "/D", "/S", "/C", `C:\n\codex.cmd --model gpt-5`}, "codex"},
		{"cmd.exe", []string{"cmd.exe", "/c", `echo codex`}, ""},
		{"pwsh.exe", []string{"pwsh.exe", "-NoLogo", "-File", `C:\n\claude.ps1`}, "claude"},
		{"powershell.exe", []string{"powershell.exe", "-ExecutionPolicy", "Bypass", "-Command", `& 'C:\n m\gemini.ps1' -m x`}, "gemini"},
		{"pwsh.exe", []string{"pwsh.exe", "-NoExit", "-Command", "Import-Module claude"}, ""},
		{"bash", []string{"bash", "/usr/bin/copilot"}, "copilot"},
		{"bash", []string{"bash", "-c", "claude"}, ""},
		{"node", []string{"node", "-e", "codex"}, ""},
		{"node", []string{"node", "-r", "claude", "server.js"}, ""},
		{"muse-bin-0.1.0-R708.1", nil, "muse"},
		{"muse-binary", nil, ""},
		{"node.exe", []string{`C:\c\cursor-agent\versions\1\node.exe`, `C:\c\cursor-agent\versions\1\index.js`}, "cursor"},
		{"node", []string{"node", "/x/node_modules/@oh-my-pi/pi-coding-agent/dist/cli.js"}, "omp"},
		{"node", []string{"node", "/x/node_modules/@moonshot-ai/kimi-code/dist/main.mjs"}, "kimi"},
		{"node", []string{"node", "/x/node_modules/@earendil-works/pi-coding-agent/scripts/build.js"}, ""},
		{"vim", []string{"vim", "claude"}, ""},
		{"git", []string{"git", "commit", "-m", "codex"}, ""},
		{"claude-notes", nil, ""},
		{"node", []string{"node"}, ""},
		{"", nil, ""},
	} {
		if kind, _, ok := (finder{also: map[string]Kind{"mine": {"also:mine", "mine"}}}).identify(test.name, test.arguments); kind.ID != test.want || ok != (test.want != "") {
			t.Errorf("%s %q = %q, want %q", test.name, test.arguments, kind.ID, test.want)
		}
	}
}

// What only looks after an agent is none, however it was started.
func TestUpkeepIsNoAgent(t *testing.T) {
	script := `C:\n\node_modules\@earendil-works\pi-coding-agent\dist\cli.js`
	for _, test := range []struct {
		name      string
		arguments []string
		upkeep    bool
	}{
		{"node.exe", []string{"node", script, "update"}, true},
		{"node.exe", []string{"node", script, "update", "--extensions"}, true},
		{"node.exe", []string{"node", script, "--version"}, true},
		{"node.exe", []string{"node", script}, false},
		{"node.exe", []string{"node", script, "please update the docs"}, false},
		{"node.exe", []string{"node", script, "--continue"}, false},
		{"cmd.exe", []string{"cmd.exe", "/c", `C:\n\pi.cmd update`}, true},
		{"cmd.exe", []string{"cmd.exe", "/c", `C:\n\pi.cmd`, "update"}, true},
		{"claude.exe", []string{"claude", "update"}, true},
		{"claude.exe", []string{"claude", "--resume"}, false},
		{"claude", nil, false},
		{"codex", []string{"codex", "login"}, true},
		{"codex", []string{"codex", "exec", "x"}, false},
		{"aider", []string{"aider", "-v"}, false},
		{"letta", []string{"letta", "-p", "x"}, true},
		{"letta", []string{"letta", "--backend", "local", "--continue"}, false},
	} {
		if _, upkeep, ok := (finder{}).identify(test.name, test.arguments); !ok || upkeep != test.upkeep {
			t.Errorf("%q: upkeep %v, %v", test.arguments, upkeep, ok)
		}
	}
	// pwsh runs cmd, which runs node; only the last says what it was asked.
	table := []Process{{PID: 1, Name: "pwsh.exe"}, {PID: 2, Parent: 1, Name: "cmd.exe"}, {PID: 3, Parent: 2, Name: "node.exe"}, {PID: 4, Parent: 3, Name: "claude.exe"}}
	words := map[int][]string{2: {"cmd", "/c", "pi.cmd"}, 3: {"node", script, "update"}}
	read := func(pid int) []string { return words[pid] }
	yes := func(int, int) bool { return true }
	if got := findIn([]int{1}, table, read, yes, nil); got[1].ID != "" || got[1].Program != "cmd" {
		t.Fatalf("found %+v", got)
	}
	words[3] = []string{"node", script}
	if got := findIn([]int{1}, table, read, yes, nil); got[1].ID != "pi" || got[1].PID != 2 || got[1].child != 3 {
		t.Fatalf("found %+v", got)
	}
	// Two side by side, where nothing says which has the terminal.
	table = append(table, Process{PID: 5, Parent: 1, Name: "codex.exe"})
	if got := findIn([]int{1}, table, read, yes, nil); got[1].ID != "" {
		t.Fatalf("found %+v", got)
	}
}

func TestFindGoesByTheShell(t *testing.T) {
	table := []Process{
		{PID: 10, Parent: 1, Name: "pwsh.exe"}, {PID: 11, Parent: 10, Name: "node.exe"}, {PID: 12, Parent: 11, Name: "claude.exe"}, {PID: 13, Parent: 12, Name: "codex.exe"},
		{PID: 20, Parent: 1, Name: "bash"}, {PID: 21, Parent: 20, Name: "make"},
		{PID: 30, Parent: 1, Name: "zsh"}, {PID: 31, Parent: 30, Name: "claude"},
		{PID: 40, Parent: 41, Name: "fish"}, {PID: 41, Parent: 40, Name: "fish"}, // a loop, which numbers used again can make
		{PID: 50, Parent: 1, Name: "claude"}, // in no shell of ours
		{PID: 60, Parent: 1, Name: "codex"},  // a shell that became the agent
	}
	none := func(int) []string { return nil }
	got := findIn([]int{10, 20, 30, 40, 60, 99, 0}, table, none, func(child, _ int) bool { return child != 31 }, nil)
	if len(got) != 4 || got[10].ID != "claude" || got[10].PID != 12 || got[60].ID != "codex" || got[20].ID != "" || got[20].Program != "make" {
		t.Fatalf("found %+v", got)
	}
}

func findIn(shells []int, processes []Process, arguments func(int) []string, startedAfter func(child, shell int) bool, also map[string]Kind) map[int]Running {
	return search{processes: processes, arguments: arguments, startedAfter: startedAfter, also: also}.find(shells)
}

// An agent that was in front stays its shell's while it is suspended, and no
// other that runs in the background does.
func TestFindHoldsASuspendedAgent(t *testing.T) {
	look := func(foreground int, held map[int]Held, more ...Process) Running {
		table := append([]Process{{PID: 1, Name: "bash", Group: 1, Foreground: foreground}, {PID: 2, Parent: 1, Name: "claude", Group: 2}}, more...)
		return search{processes: table, arguments: func(int) []string { return nil }, startedAfter: func(int, int) bool { return true }, held: held}.find([]int{1})[1]
	}
	held := map[int]Held{1: {PID: 2}}
	if got := look(2, held); got.ID != "claude" || got.Behind {
		t.Errorf("in front: %+v", got)
	}
	if got := look(1, held); got.ID != "claude" || !got.Behind || got.PID != 2 {
		t.Errorf("suspended: %+v", got)
	}
	if got := look(3, held, Process{PID: 3, Parent: 1, Name: "vim", Group: 3}); got.ID != "claude" || !got.Behind {
		t.Errorf("suspended behind an editor: %+v", got)
	}
	if got := look(3, held, Process{PID: 3, Parent: 1, Name: "codex", Group: 3}); got.ID != "codex" || got.Behind {
		t.Errorf("suspended behind another agent: %+v", got)
	}
	if got := look(1, nil); got.ID != "" {
		t.Errorf("never in front: %+v", got)
	}
}

// Git Bash's agents may be in no tree of the shell: the mark they inherit tells.
func TestFindGoesByTheMarker(t *testing.T) {
	table := []Process{{PID: 1, Name: "bash.exe"}, {PID: 2, Name: "bash.exe"}, {PID: 3, Name: "pwsh.exe"},
		{PID: 10, Parent: 900, Name: "claude.exe"}, {PID: 11, Parent: 10, Name: "cmd.exe"}, {PID: 12, Parent: 11, Name: "codex.exe"},
		{PID: 20, Parent: 901, Name: "gemini.exe"}}
	marks := map[int]string{1: "a", 2: "b", 3: "c", 10: "a", 11: "a", 12: "a", 20: "c"}
	found := search{processes: table, arguments: func(int) []string { return nil }, startedAfter: func(int, int) bool { return true },
		marker: func(pid int) string { return marks[pid] }}.find([]int{1, 2, 3})
	if len(found) != 1 || found[1].ID != "claude" || found[1].PID != 10 {
		t.Fatalf("found %+v", found)
	}
}

func TestFindGoesByTheForeground(t *testing.T) {
	shell := Process{PID: 1, Name: "bash", Group: 1, Foreground: 3}
	suspended := Process{PID: 2, Parent: 1, Name: "claude", Group: 2, Foreground: 3}
	front := Process{PID: 3, Parent: 1, Name: "node", Group: 3, Foreground: 3}
	read := func(pid int) []string {
		if pid == 1 {
			return nil
		}
		if pid == 4 {
			t.Error("the arguments of a process that has ended were read")
		}
		return []string{"node", "/x/bin/gemini"}
	}
	yes := func(int, int) bool { return true }
	if got := findIn([]int{1}, []Process{shell, suspended, front}, read, yes, nil); got[1].ID != "gemini" {
		t.Fatalf("found %+v", got)
	}
	shell.Foreground = 1
	if got := findIn([]int{1}, []Process{shell, suspended}, func(int) []string { return nil }, yes, nil); len(got) != 0 {
		t.Fatalf("a suspended agent counts: %+v", got)
	}
	shell.Foreground = 4
	if got := findIn([]int{1}, []Process{shell, {PID: 4, Parent: 1, Name: "x", Group: 4, Exiting: true}}, read, yes, nil); len(got) != 0 {
		t.Fatalf("found %+v", got)
	}
}

// A real program with an agent's name is found below this process, with its
// arguments as the system tells them.
func TestFindRealProcess(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "codex")
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, data, 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(file, "an argument", "last")
	command.Env = append(os.Environ(), "AGENTS_TEST_WAIT=1")
	in, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer command.Wait()
	defer in.Close()
	var found map[int]Running
	for end := time.Now().Add(10 * time.Second); found[os.Getpid()].ID == "" && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		found = Find([]int{os.Getpid()})
	}
	if found[os.Getpid()].ID != "codex" {
		t.Fatalf("found %+v", found)
	}
	if started, ok := startTime(command.Process.Pid); !ok || time.Since(started).Abs() > time.Minute {
		t.Fatalf("started at %v", started)
	}
	if got := arguments(command.Process.Pid); len(got) != 3 || got[1] != "an argument" || got[2] != "last" {
		t.Fatalf("arguments = %q", got)
	}
}

func BenchmarkFind(b *testing.B) {
	for b.Loop() {
		Find([]int{os.Getpid()})
	}
}

// OpenCode 2 starts its server below itself, which makes it no less an agent. A
// script that starts the program proper does not say what that gets.
func TestFindSeesAnAgentThatServesItself(t *testing.T) {
	yes := func(int, int) bool { return true }
	shell := Process{PID: 1, Name: "bash", Group: 1, Foreground: 2}
	words := map[int][]string{2: {"opencode"}, 3: {"/x/opencode.exe", "serve", "--service"}}
	read := func(pid int) []string { return words[pid] }
	table := []Process{shell, {PID: 2, Parent: 1, Name: "opencode", Group: 2}, {PID: 3, Parent: 2, Name: "opencode.exe", Group: 3}}
	if got := findIn([]int{1}, table, read, yes, nil)[1]; got.ID != "opencode" || got.PID != 2 {
		t.Errorf("with its server: %+v", got)
	}
	words[2] = []string{"node", "/x/bin/opencode"}
	table[1].Name = "node"
	if got := findIn([]int{1}, table, read, yes, nil)[1]; got.ID != "" {
		t.Errorf("a script that serves: %+v", got)
	}
	words[3] = []string{"/x/opencode.exe"}
	words[4] = []string{"/x/opencode.exe", "serve", "--stdio"}
	table = append(table, Process{PID: 4, Parent: 3, Name: "opencode.exe", Group: 4})
	if got := findIn([]int{1}, table, read, yes, nil)[1]; got.ID != "opencode" || !got.Has(3) {
		t.Errorf("below a script, with its server: %+v", got)
	}
}
