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
		{"vim", []string{"vim", "claude"}, ""},
		{"git", []string{"git", "commit", "-m", "codex"}, ""},
		{"claude-notes", nil, ""},
		{"node", []string{"node"}, ""},
		{"", nil, ""},
	} {
		if kind, ok := identify(test.name, test.arguments, map[string]Kind{"mine": {"also:mine", "mine"}}); kind.ID != test.want || ok != (test.want != "") {
			t.Errorf("%s %q = %q, want %q", test.name, test.arguments, kind.ID, test.want)
		}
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
	got := find([]int{10, 20, 30, 40, 60, 99, 0}, table, none, func(child, _ int) bool { return child != 31 }, nil)
	if len(got) != 4 || got[10].ID != "claude" || got[10].PID != 12 || got[60].ID != "codex" || got[20].ID != "" || got[20].Program != "make" {
		t.Fatalf("found %+v", got)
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
	if got := find([]int{1}, []Process{shell, suspended, front}, read, yes, nil); got[1].ID != "gemini" {
		t.Fatalf("found %+v", got)
	}
	shell.Foreground = 1
	if got := find([]int{1}, []Process{shell, suspended}, func(int) []string { return nil }, yes, nil); len(got) != 0 {
		t.Fatalf("a suspended agent counts: %+v", got)
	}
	shell.Foreground = 4
	if got := find([]int{1}, []Process{shell, {PID: 4, Parent: 1, Name: "x", Group: 4, Exiting: true}}, read, yes, nil); len(got) != 0 {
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
