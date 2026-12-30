package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

type cliRun struct {
	code      int
	out, errs string
}

func runCLI(t *testing.T, args ...string) cliRun {
	t.Helper()
	var out, errs bytes.Buffer
	code, handled := runTerminalCommand(args, &out, &errs)
	if !handled {
		t.Fatalf("%q was not taken", args)
	}
	return cliRun{code, out.String(), errs.String()}
}

// failure is the code of the error a command ended with.
func (r cliRun) failure(t *testing.T) string {
	t.Helper()
	var told struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal([]byte(r.errs), &told); err != nil || r.code != 1 || r.out != "" || told.Error.Message == "" {
		t.Fatalf("not a failure: %+v", r)
	}
	return told.Error.Code
}

type cliResult struct {
	Type    string
	Agent   cliPaneInfo
	Pane    cliPaneInfo
	Agents  []cliPaneInfo
	Panes   []cliPaneInfo
	Matched string `json:"matched_line"`
	Shown   bool
	Reason  string
}

func (r cliRun) result(t *testing.T) cliResult {
	t.Helper()
	var told struct {
		ID     string
		Result cliResult
	}
	if err := json.Unmarshal([]byte(r.out), &told); err != nil || r.code != 0 || r.errs != "" || !strings.HasPrefix(told.ID, "cli:") || strings.Count(r.out, "\n") != 1 {
		t.Fatalf("not a result: %+v", r)
	}
	return told.Result
}

func TestTerminalCommandsAreSaidRight(t *testing.T) {
	t.Setenv(datadir.DataDirEnvironment, t.TempDir())
	t.Setenv(termhost.PaneVariable, "")
	for _, args := range [][]string{nil, {"agent"}, {"pane"}, {"notification"}, {"."}, {"server", "stop"}} {
		if _, handled := runTerminalCommand(args, nil, nil); handled {
			t.Errorf("%q is no command", args)
		}
	}
	for _, args := range [][]string{{"agent", "nothing"}, {"agent", "get"}, {"agent", "read", "x", "--lines", "many"}, {"agent", "read", "x", "--source", "all"},
		{"agent", "wait", "x", "--until", "asleep"}, {"agent", "wait", "x", "--timeout"}, {"agent", "prompt", "x"}, {"agent", "prompt", "x", "hi", "--timeout", "5"},
		{"agent", "list", "x"}, {"pane", "run", "x"}, {"pane", "wait-output", "x"}, {"pane", "wait-output", "x", "--match", "a", "--regex", "b"},
		{"notification", "show"}, {"notification", "show", "x", "--sound", "loud"}, {"notification", "show", "x", "--position", "middle"}} {
		if ran := runCLI(t, args...); ran.code != 2 || !strings.Contains(ran.errs, "usage:") || ran.out != "" {
			t.Errorf("%q: %+v", args, ran)
		}
	}
	for _, args := range [][]string{{"agent", "--help"}, {"pane", "help"}, {"agent", "wait", "--help"}, {"notification", "show", "help"}} {
		if ran := runCLI(t, args...); ran.code != 0 || !strings.Contains(ran.out, "usage:") {
			t.Errorf("%q: %+v", args, ran)
		}
	}
	for code, args := range map[string][]string{"agent_not_found": {"agent", "get", "claude"}, "pane_not_found": {"pane", "current"}, "empty_agent_prompt": {"agent", "prompt", "claude", ""},
		"invalid_params": {"notification", "show", " "}} {
		if got := runCLI(t, args...).failure(t); got != code {
			t.Errorf("%q: %s", args, got)
		}
	}
	if told := runCLI(t, "agent", "list"); !strings.Contains(told.out, `"agents":[]`) || told.result(t).Type != "agent_list" {
		t.Errorf("no agents: %+v", told)
	}
	if told := runCLI(t, "notification", "show", "x").result(t); told.Shown || told.Reason != "no_foreground_client" {
		t.Errorf("without a window: %+v", told)
	}
}

func TestCommandWordsAreReadApart(t *testing.T) {
	prompt, run := terminalCommands[4], terminalCommands[12]
	for _, test := range []struct {
		command  cliCommand
		words    string
		operands string
	}{{prompt, "a|--wait|--force it", "a|--force it"}, {prompt, "a|--|--wait", "a|--wait"}, {prompt, "--until=done|a|b|--wait", "a|b"},
		{run, "p|git|log|--oneline|--|x", "p|git|log|--oneline|--|x"}, {run, "p|--version", "p|--version"}} {
		args, err := test.command.read(strings.Split(test.words, "|"))
		if got := strings.Join(args.operands, "|"); err != nil || got != test.operands {
			t.Errorf("%s: %q, %v", test.words, got, err)
		}
	}
}

// A stand-in for Claude Code: it says in its title that it works, as that does.
const fakeAgentScript = `printf '\033]0;* ready\007agent is up\n'
while read -r line; do
  case "$line" in
  ignore) continue ;;
  leave) exit ;;
  ask) printf '\033[2J\033[H\n%s\nEnter to confirm - Esc to cancel\n' '--------'; read -r line ;;
  esac
  printf '\033]0;\342\240\213 busy\007'; sleep 0.6
  echo "answer to $line"; printf '\033]0;* ready\007'
done
`

func TestTerminalCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in agent is a script for sh")
	}
	data, root := keptTerminalFolders(t)
	original := findTerminalAgents
	t.Cleanup(func() { findTerminalAgents = original })
	findTerminalAgents = func(shells []int, _ []string, _ map[int]agents.Held) map[int]agents.Running {
		found := map[int]agents.Running{}
		for shell, run := range original(shells, nil, nil) {
			if run.Program != "" {
				run.Kind = agents.Kind{ID: "claude", Name: "Claude Code"}
				found[shell] = run
			}
		}
		return found
	}
	if err := os.WriteFile(filepath.Join(root, "agent.sh"), []byte(fakeAgentScript), 0o600); err != nil {
		t.Fatal(err)
	}
	testTerminalCommands(t, data, root, []string{"/bin/sh"}, "sh agent.sh")
}

// testTerminalCommands uses a shell in root, where start starts the stand-in,
// which is found as Claude Code.
func testTerminalCommands(t *testing.T, data, root string, shell []string, start string) {
	t.Setenv(datadir.DataDirEnvironment, data)
	store := termhost.Store{Dir: filepath.Join(data, "terminals")}
	conn, err := store.Open(context.Background(), root, root, shell)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go func() { // what the window that shows it reads
		buffer := make([]byte, 4096)
		for {
			if _, err := conn.Read(buffer); err != nil {
				return
			}
		}
	}()
	pane := conn.ID
	if ran := runCLI(t, "pane", "run", pane, "echo", "in", "$LAZYGITGO_PANE_ID"); ran != (cliRun{}) {
		t.Fatalf("run: %+v", ran)
	}
	if told := runCLI(t, "pane", "wait-output", pane, "--regex", "in "+pane+"$", "--timeout", "10000").result(t); told.Type != "output_matched" || !strings.HasSuffix(told.Matched, "in "+pane) {
		t.Fatalf("output: %+v", told)
	}
	if got := runCLI(t, "pane", "wait-output", pane, "--match", "never there", "--timeout", "150").failure(t); got != "timeout" {
		t.Errorf("no output: %s", got)
	}
	if got := runCLI(t, "pane", "wait-output", pane, "--regex", "(").failure(t); got != "invalid_regex" {
		t.Errorf("a wrong pattern: %s", got)
	}
	if ran := runCLI(t, "pane", "read", pane, "--lines", "5"); ran.code != 0 || !strings.Contains(ran.out, "in "+pane) {
		t.Errorf("read: %+v", ran)
	}
	t.Setenv(termhost.PaneVariable, pane)
	if told := runCLI(t, "pane", "current").result(t); told.Pane.Pane != pane || told.Pane.Workspace != root || told.Pane.Status != "unknown" {
		t.Errorf("current: %+v", told)
	}
	if got := runCLI(t, "agent", "get", pane).failure(t); got != "agent_not_found" {
		t.Errorf("a shell is no agent: %s", got)
	}
	if got := runCLI(t, "pane", "send-keys", pane, "hyper+x").failure(t); got != "invalid_key" {
		t.Errorf("a wrong key: %s", got)
	}

	runCLI(t, "pane", "run", pane, start)
	runCLI(t, "pane", "wait-output", pane, "--match", "agent is up", "--timeout", "10000").result(t)
	if told := runCLI(t, "agent", "list").result(t); len(told.Agents) != 1 || told.Agents[0].Agent != "claude" || told.Agents[0].Status != "idle" || told.Agents[0].Pane != pane {
		t.Fatalf("agents: %+v", told)
	}
	if told := runCLI(t, "agent", "wait", "claude", "--timeout", "5000").result(t); told.Agent.Status != "idle" {
		t.Errorf("one at rest: %+v", told)
	}
	if got := runCLI(t, "agent", "wait", "claude", "--until", "working", "--timeout", "200").failure(t); got != "timeout" {
		t.Errorf("one that does not work: %s", got)
	}
	if got := runCLI(t, "agent", "rename", "claude", "Big Name").failure(t); got != "invalid_agent_name" {
		t.Errorf("a wrong name: %s", got)
	}
	if told := runCLI(t, "agent", "rename", "claude", "helper").result(t); told.Agent.Name != "helper" {
		t.Errorf("renamed: %+v", told)
	}
	told := runCLI(t, "agent", "prompt", "helper", "first", "--wait", "--timeout", "15000").result(t)
	if told.Type != "agent_prompted" || told.Agent.Status != "done" || told.Agent.Name != "helper" {
		t.Errorf("prompted: %+v", told)
	}
	if ran := runCLI(t, "agent", "read", "helper"); !strings.Contains(ran.out, "answer to first") {
		t.Errorf("its answer: %+v", ran)
	}
	if told := runCLI(t, "agent", "prompt", "helper", "second", "--wait", "--until", "working").result(t); told.Agent.Status != "working" {
		t.Errorf("until it works: %+v", told)
	}
	runCLI(t, "agent", "wait", "helper", "--timeout", "15000").result(t)
	if got := runCLI(t, "agent", "prompt", "helper", "ignore", "--wait", "--timeout", "900").failure(t); got != "timeout" {
		t.Errorf("a prompt without an effect: %s", got)
	}
	if told := runCLI(t, "agent", "prompt", "helper", "ask", "--wait", "--timeout", "15000").result(t); told.Agent.Status != "blocked" {
		t.Errorf("one that asks: %+v", told)
	}
	if got := runCLI(t, "agent", "prompt", "helper", "more").failure(t); got != "agent_blocked" {
		t.Errorf("a prompt to one that asks: %s", got)
	}
	runCLI(t, "agent", "send-keys", "helper", "y", "enter").result(t)
	runCLI(t, "pane", "wait-output", pane, "--match", "answer to y", "--timeout", "10000").result(t)
	ended := make(chan cliRun, 1)
	go func() {
		var out, errs bytes.Buffer
		code, _ := runTerminalCommand([]string{"agent", "wait", "helper", "--until", "unknown", "--timeout", "15000"}, &out, &errs)
		ended <- cliRun{code, out.String(), errs.String()}
	}()
	time.Sleep(300 * time.Millisecond)
	runCLI(t, "pane", "run", pane, "leave")
	if got := (<-ended).failure(t); got != "agent_not_running" {
		t.Errorf("one that ends: %s", got)
	}

	if !strings.HasSuffix(start, "/cli/claude") {
		return // it is not found by its name there
	}
	if got := runCLI(t, "agent", "start", "starter", "--kind", "nobody", "--pane", pane).failure(t); got != "unsupported_agent_kind" {
		t.Errorf("an unknown agent: %s", got)
	}
	runCLI(t, "pane", "run", pane, `clear; PATH="$PWD/cli:$PATH"; echo pa''th`)
	runCLI(t, "pane", "wait-output", pane, "--match", "path", "--timeout", "10000").result(t)
	if told := runCLI(t, "agent", "start", "starter", "--kind", "claude", "--pane", pane).result(t); told.Type != "agent_started" || told.Agent.Name != "starter" || told.Agent.Status != "idle" {
		t.Errorf("started: %+v", told)
	}
	if got := runCLI(t, "agent", "start", "other", "--kind", "claude", "--pane", pane).failure(t); got != "pane_not_available" {
		t.Errorf("where one runs: %s", got)
	}
	if told := runCLI(t, "agent", "prompt", "starter", "again", "--wait", "--timeout", "15000").result(t); told.Agent.Status != "done" {
		t.Errorf("the started one: %+v", told)
	}
}

func TestNotificationCommand(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	t.Setenv(datadir.DataDirEnvironment, data)
	t.Setenv(termhost.PaneVariable, "")
	s, _, _, notifier := noticeShell(t)
	// One at a time, and none once the test is over: a timer of the app may still
	// fire then, beside the next test.
	var mu sync.Mutex
	over := false
	s.postMain = func(fn func()) {
		mu.Lock()
		defer mu.Unlock()
		if !over {
			fn()
		}
	}
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		over = true
	})
	s.pathUserData = data
	s.answerNotificationCommands()
	if s.stopNoticeCommands == nil {
		t.Fatal("no commands are taken")
	}
	if told := runCLI(t, "notification", "show", "Built", "--body", "in 3 s").result(t); !told.Shown || told.Reason != "shown" {
		t.Fatalf("shown: %+v", told)
	}
	if told := runCLI(t, "notification", "show", "Again").result(t); told.Shown || told.Reason != "rate_limited" {
		t.Errorf("at once: %+v", told)
	}
	var shown []string
	for end := time.Now().Add(5 * time.Second); len(shown) == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		shown = notifier.take()
	}
	if len(shown) != 1 || !strings.Contains(shown[0], "Built") || !strings.Contains(shown[0], "in 3 s") {
		t.Errorf("the system got %q", shown)
	}
	s.postMain(func() {
		s.settings.DesktopNotificationsOff = true
		if a := s.activeApp(); a != nil {
			a.settings.DesktopNotificationsOff = true
		}
	})
	if told := runCLI(t, "notification", "show", "Off").result(t); told.Reason != "disabled" {
		t.Errorf("turned off: %+v", told)
	}
	s.stopNoticeCommands()
	s.stopNoticeCommands = nil
	if told := runCLI(t, "notification", "show", "Gone").result(t); told.Reason != "no_foreground_client" {
		t.Errorf("without the window: %+v", told)
	}
}
