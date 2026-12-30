package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/datadir"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The commands with which a script, or an agent in one terminal, uses the
// others: `agent`, `pane` and `notification`. Their words, their answers, the
// codes of their errors and what they wait for are those of herdr 0.9.5
// (src/cli, src/app/api and src/api/wait.rs), rewritten in Go. They go to the
// background process, so they need no window, and know only its terminals: not
// those of SSH, nor any while the terminals are not kept.

const (
	// cliPoll is the time between two looks at a terminal, and cliScan between
	// two looks for the agent in it, which reads the process table.
	cliPoll = 100 * time.Millisecond
	cliScan = time.Second
	cliAsk  = 10 * time.Second
	// promptEnter is the time between a prompt and its Enter.
	promptEnter = 300 * time.Millisecond
	// promptEffect is how long an agent has to start on a prompt.
	promptEffect = 5 * time.Second
	// recentLines are read when no number is given.
	recentLines = 80
)

var readOptions = []string{"source", "lines", "format"}

var terminalCommands = []cliCommand{
	{name: "agent list", help: "the agents in the background terminals, and what each is doing"},
	{name: "agent get", operands: []string{"target"}, help: "one of them"},
	{name: "agent read", operands: []string{"target"}, values: readOptions, flags: []string{"ansi"}, help: "the text of its terminal"},
	{name: "agent wait", operands: []string{"target"}, values: []string{"until", "timeout"}, help: "wait until it is idle, done or blocked, or for the states given"},
	{name: "agent prompt", operands: []string{"target", "text"}, values: []string{"until", "timeout"}, flags: []string{"wait"}, help: "send it a prompt; with --wait, wait for its end as well"},
	{name: "agent send-keys", operands: []string{"target", "key"}, more: true, help: "press keys, such as enter, esc, up, ctrl+c or y"},
	{name: "agent rename", operands: []string{"target", "name"}, help: "give it a name to use as a target"},
	{name: "agent start", operands: []string{"name"}, values: []string{"kind", "pane", "timeout"}, rest: true, help: "start an agent, such as claude or codex, in a terminal at its prompt, and wait until it is ready"},
	{name: "pane list", help: "the background terminals"},
	{name: "pane get", operands: []string{"pane_id"}, help: "one of them"},
	{name: "pane current", help: "the terminal this command runs in"},
	{name: "pane read", operands: []string{"pane_id"}, values: readOptions, flags: []string{"ansi", "raw"}, help: "its text"},
	{name: "pane run", operands: []string{"pane_id", "command"}, more: true, help: "type a command into it, and Enter"},
	{name: "pane send-text", operands: []string{"pane_id", "text"}, help: "type a text into it, without Enter"},
	{name: "pane send-keys", operands: []string{"pane_id", "key"}, more: true, help: "press keys in it"},
	{name: "pane wait-output", operands: []string{"pane_id"}, values: []string{"match", "regex", "source", "lines", "timeout"}, flags: []string{"raw"}, help: "wait until a line of its text has a match"},
	{name: "integration status", help: "the agents that can say which conversation runs in a terminal, and whether they do"},
	{name: "integration install", operands: []string{"agent"}, help: "have an agent say so, by a hook in its settings; \"guide\" teaches agents these commands"},
	{name: "integration uninstall", operands: []string{"agent"}, help: "take that out again"},
	{name: "notification show", operands: []string{"title"}, values: []string{"body", "position", "sound"}, help: "show a notification through the open window"},
}

const terminalCommandNotes = `
A target is an agent's name, its pane_id, or its kind, such as claude or codex, while only one of them runs.
A pane_id is in "agent list" and "pane list", and in $` + termhost.PaneVariable + ` inside a terminal.
A pane that may be left out is the one the command runs in. $LAZYGITGO_WORKSPACE_ID has its workspace.
The commands of "tab", "workspace" and those that arrange panes need the open window, and leave what it shows as it is without --focus.
--source is visible, recent (the default, with the lines scrolled away) or detection; --format is text or ansi.
--timeout is in milliseconds; without it a wait has no end.
States: idle, working, blocked, done, unknown.
`

// cliFailure is an error with the code it is told by.
type cliFailure struct{ code, message string }

func (f *cliFailure) Error() string { return f.message }

func cliFail(code, format string, args ...any) error {
	return &cliFailure{code, fmt.Sprintf(format, args...)}
}

// errCLIUsage is a command that is not said right.
type errCLIUsage struct{ error }

// terminalCLI carries out one command.
type terminalCLI struct {
	store termhost.Store
	data  string
	ctx   context.Context
	away  *awayNow
}

// cliText is an answer that is printed as it is.
type cliText string

// runTerminalCommand carries out a command for the terminals: 0 for done, 1 for
// a failure and 2 for one that is not said right. One word alone is a folder to
// open.
func runTerminalCommand(args []string, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) < 2 || !slices.Contains([]string{"agent", "pane", "tab", "workspace", "integration", "notification"}, args[0]) {
		return 0, false
	}
	stdout, stderr, done := commandOutput(stdout, stderr)
	defer done()
	group, name := args[0], args[0]+" "+args[1]
	if args[1] == "help" || args[1] == "--help" || args[1] == "-h" {
		fmt.Fprint(stdout, terminalUsage(group))
		return 0, true
	}
	for _, command := range slices.Concat(terminalCommands, windowCommands) {
		if command.name != name {
			continue
		}
		if len(args) == 3 && (args[2] == "--help" || args[2] == "-h" || args[2] == "help") {
			fmt.Fprintf(stdout, "usage: %s\n  %s\n%s", command.usage(), command.help, terminalCommandNotes)
			return 0, true
		}
		words, err := command.read(args[2:])
		var answer any
		if err != nil {
			err = errCLIUsage{err}
		} else {
			var data string
			if data, err = datadir.ResolveDataDir(""); err == nil {
				cli := terminalCLI{store: termhost.Store{Dir: filepath.Join(data, "terminals")}, data: data, ctx: context.Background(), away: &awayNow{}}
				answer, err = cli.run(name, words)
			}
		}
		return tellTerminalAnswer(command, answer, err, stdout, stderr), true
	}
	fmt.Fprint(stderr, terminalUsage(group))
	return 2, true
}

func terminalUsage(group string) string {
	var out strings.Builder
	out.WriteString("usage:\n")
	for _, command := range slices.Concat(terminalCommands, windowCommands) {
		if strings.HasPrefix(command.name, group+" ") {
			fmt.Fprintf(&out, "  %s\n      %s\n", command.usage(), command.help)
		}
	}
	if group != "notification" {
		out.WriteString(terminalCommandNotes)
	}
	return out.String()
}

func tellTerminalAnswer(command cliCommand, answer any, err error, stdout, stderr io.Writer) int {
	var usage errCLIUsage
	if errors.As(err, &usage) {
		fmt.Fprintf(stderr, "%s\nusage: %s\n", usage.Error(), command.usage())
		return 2
	}
	id := "cli:" + strings.ReplaceAll(command.name, " ", ":")
	print := func(to io.Writer, field string, value any) bool {
		out := json.NewEncoder(to)
		out.SetEscapeHTML(false)
		return out.Encode(map[string]any{"id": id, field: value}) == nil
	}
	if err != nil {
		failure := &cliFailure{"internal_error", err.Error()}
		_ = errors.As(err, &failure)
		print(stderr, "error", map[string]string{"code": failure.code, "message": failure.message})
		return 1
	}
	switch answer := answer.(type) {
	case nil:
	case cliText:
		if _, err := io.WriteString(stdout, string(answer)); err != nil {
			return 1
		}
	default:
		if !print(stdout, "result", answer) {
			return 1
		}
	}
	return 0
}

func (c terminalCLI) run(name string, args cliArgs) (any, error) {
	target := ""
	if len(args.operands) > 0 {
		target = args.operands[0]
	}
	if isWindowCommand(name) {
		return c.window(name, args)
	}
	switch name {
	case "agent start":
		return c.start(args)
	case "agent list", "pane list":
		return c.list(name == "agent list"), nil
	case "agent get", "agent rename", "agent read", "agent wait", "agent prompt", "agent send-keys":
		// What is said wrong is told before anything is looked for.
		until, deadline, err := agentWaitOptions(name, args)
		if err != nil {
			return nil, errCLIUsage{err}
		}
		read, err := readOptionsOf(args)
		if err != nil {
			return nil, errCLIUsage{err}
		}
		if name == "agent prompt" && args.operands[1] == "" {
			return nil, cliFail("empty_agent_prompt", "agent prompt must not be empty")
		}
		pane, err := c.agent(target)
		if err != nil {
			return nil, err
		}
		switch name {
		case "agent read":
			return c.read(pane.info, read)
		case "agent wait":
			return c.waitForAgent(target, pane, c.watch(pane), until, deadline)
		case "agent prompt":
			return c.prompt(target, pane, args.operands[1], args.flags["wait"], until, deadline)
		case "agent send-keys":
			return map[string]string{"type": "ok"}, c.keys(pane.info, args.operands[1:])
		case "agent rename":
			if err := c.rename(&pane, args.operands[1]); err != nil {
				return nil, err
			}
		}
		return map[string]any{"type": "agent_info", "agent": pane.tell()}, nil
	case "integration status":
		return integrations(), nil
	case "integration install", "integration uninstall":
		return c.integrate(target, name == "integration install")
	case "notification show":
		return c.notify(args)
	}
	var search outputSearch
	read, err := readOptionsOf(args)
	if err == nil && name == "pane wait-output" {
		search, err = outputSearchOf(args)
	}
	if err != nil {
		return nil, errCLIUsage{err}
	}
	if name == "pane current" {
		if target = os.Getenv(termhost.PaneVariable); target == "" {
			return nil, cliFail("pane_not_found", "this is not a background terminal of lazygitGo: $%s is not set", termhost.PaneVariable)
		}
	}
	pane, err := c.pane(target)
	if err != nil {
		return nil, err
	}
	switch name {
	case "pane read":
		return c.read(pane.info, read)
	case "pane run":
		// One wish, so that nothing comes between the command and its Enter.
		return nil, c.send(pane.info, termhost.Input{Text: strings.Join(args.operands[1:], " "), Keys: []string{"enter"}})
	case "pane send-text":
		return nil, c.send(pane.info, termhost.Input{Text: args.operands[1], Raw: true})
	case "pane send-keys":
		return nil, c.keys(pane.info, args.operands[1:])
	case "pane wait-output":
		return c.waitForOutput(pane, read, search)
	}
	return map[string]any{"type": "pane_info", "pane": pane.tell()}, nil
}

// cliPane is a terminal, what runs in it, and what that is doing.
type cliPane struct {
	info  termhost.Info
	run   agents.Running
	state string
}

// cliPaneInfo is what is told of one. It has herdr's names for what both have.
type cliPaneInfo struct {
	Pane         string    `json:"pane_id"`
	Terminal     string    `json:"terminal_id"`
	Workspace    string    `json:"workspace_id"`
	Name         string    `json:"name,omitempty"`
	Parent       string    `json:"parent_pane_id,omitempty"`
	Agent        string    `json:"agent,omitempty"`
	DisplayAgent string    `json:"display_agent,omitempty"`
	Status       string    `json:"agent_status"`
	Title        string    `json:"terminal_title,omitempty"`
	Folder       string    `json:"cwd,omitempty"`
	Program      string    `json:"foreground_program,omitempty"`
	PID          int       `json:"shell_pid,omitempty"`
	Started      time.Time `json:"started"`
}

func (p cliPane) tell() cliPaneInfo {
	folder := p.info.Folder
	if folder == "" {
		folder = p.info.Dir
	}
	return cliPaneInfo{Pane: p.info.ID, Terminal: p.info.ID, Workspace: p.info.Root, Name: p.name(), Parent: p.parent(), Agent: p.run.ID, DisplayAgent: p.run.Name,
		Status: p.state, Title: p.info.Title, Folder: folder, Program: p.run.Program, PID: p.info.PID, Started: p.info.Started}
}

// name is what the agent was called. It goes with the agent, not the terminal.
func (p cliPane) name() string {
	if p.run.ID != "" && p.info.NamePID == p.run.PID {
		return p.info.Name
	}
	return ""
}

// parent is the terminal from which the agent was started, by another agent.
func (p cliPane) parent() string {
	if p.run.ID != "" && p.info.NamePID == p.run.PID {
		return p.info.Parent
	}
	return ""
}

func agentStateName(status agentStatus) string {
	switch {
	case status.done:
		return "done"
	case status.state == agents.Working:
		return "working"
	case status.state == agents.Waiting:
		return "blocked"
	case status.state == agents.Idle:
		return "idle"
	}
	return "unknown"
}

func (c terminalCLI) reading(info termhost.Info, run agents.Running) agents.Reading {
	if run.ID == "" || run.Behind {
		return agents.Reading{}
	}
	read := agents.ReadScreen(run.ID, agents.Shown{Title: info.Title, Progress: info.Progress, Screen: info.Screen})
	return readingOf(read, hostPrograms(info), agents.ReportedState(c.store.Reports(), info.ID, run))
}

// find says what runs in some shells.
func (c terminalCLI) find(shells ...int) map[int]agents.Running {
	also := agentPrograms(loadAppSettings(c.data))
	found := findTerminalAgents(shells, also, nil)
	if found != nil {
		if away := wslShells(found, shells); len(away) > 0 {
			ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
			defer cancel()
			c.away.add(ctx, found, away, also)
		}
	}
	return found
}

func (c terminalCLI) panes() []cliPane {
	ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
	defer cancel()
	shells, _ := c.store.Shows(ctx)
	var pids []int
	for _, info := range shells {
		if info.PID != 0 {
			pids = append(pids, info.PID)
		}
	}
	var found map[int]agents.Running
	if len(pids) > 0 {
		found = c.find(pids...)
	}
	panes := make([]cliPane, 0, len(shells))
	for _, info := range shells {
		run := found[info.PID]
		panes = append(panes, cliPane{info, run, agentStateName(agentStatus{state: c.reading(info, run).State})})
	}
	return panes
}

func (c terminalCLI) list(agentsOnly bool) any {
	told := []cliPaneInfo{}
	for _, pane := range c.panes() {
		if !agentsOnly || pane.run.ID != "" {
			told = append(told, pane.tell())
		}
	}
	if agentsOnly {
		return map[string]any{"type": "agent_list", "agents": told}
	}
	return map[string]any{"type": "pane_list", "panes": told}
}

func (c terminalCLI) pane(id string) (cliPane, error) {
	for _, pane := range c.panes() {
		if pane.info.ID == id {
			return pane, nil
		}
	}
	return cliPane{}, cliFail("pane_not_found", "pane %s not found", id)
}

// agent finds the agent that target means: by name, by terminal, or by kind.
func (c terminalCLI) agent(target string) (cliPane, error) {
	var kinds []cliPane
	panes := c.panes()
	for _, by := range []func(cliPane) bool{
		func(p cliPane) bool { return p.name() == target },
		func(p cliPane) bool { return p.info.ID == target },
		func(p cliPane) bool { return p.run.ID == target },
	} {
		for _, pane := range panes {
			if target != "" && pane.run.ID != "" && by(pane) {
				kinds = append(kinds, pane)
			}
		}
		if len(kinds) > 0 {
			break
		}
	}
	switch len(kinds) {
	case 0:
		return cliPane{}, cliFail("agent_not_found", "agent target %s not found", target)
	case 1:
		return kinds[0], nil
	}
	var candidates []string
	for _, pane := range kinds {
		info := pane.tell()
		candidates = append(candidates, fmt.Sprintf("pane_id=%s cwd=%s status=%s", info.Pane, info.Folder, info.Status))
	}
	return cliPane{}, cliFail("agent_target_ambiguous", "agent target %s is ambiguous; candidates: %s", target, strings.Join(candidates, "; "))
}

var agentNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func (c terminalCLI) rename(pane *cliPane, name string) error { return c.name(pane, name, "") }

// name names an agent, and notes the terminal it was started from, if any.
func (c terminalCLI) name(pane *cliPane, name, parent string) error {
	if !agentNamePattern.MatchString(name) {
		return cliFail("invalid_agent_name", "agent name must start with a lowercase letter and contain only lowercase letters, digits, '-' or '_' (1-32 characters)")
	}
	for _, other := range c.panes() {
		if other.name() == name && other.info.Ref != pane.info.Ref {
			return cliFail("agent_name_taken", "agent name %s is already used; candidates: pane_id=%s", name, other.info.ID)
		}
	}
	ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
	defer cancel()
	if err := c.store.NameStarted(ctx, pane.info.Ref, name, pane.run.PID, parent); err != nil {
		return paneFailure(pane.info, err)
	}
	if parent != "" || pane.info.NamePID != pane.run.PID {
		pane.info.Parent = parent
	}
	pane.info.Name, pane.info.NamePID = name, pane.run.PID
	return nil
}

func paneFailure(info termhost.Info, err error) error {
	switch {
	case errors.Is(err, termhost.ErrGone):
		return cliFail("pane_not_found", "pane %s not found", info.ID)
	case errors.Is(err, termhost.ErrOldHost):
		return cliFail("terminal_too_old", "%s", err.Error())
	}
	return cliFail("pane_request_failed", "%s", err.Error())
}

func (c terminalCLI) send(info termhost.Info, in termhost.Input) error {
	ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
	defer cancel()
	if err := c.store.Type(ctx, info.Ref, in); err != nil {
		return paneFailure(info, err)
	}
	return nil
}

func (c terminalCLI) keys(info termhost.Info, keys []string) error {
	for _, key := range keys {
		if !termhost.KnownKey(key) {
			return cliFail("invalid_key", "unsupported key %s", key)
		}
	}
	return c.send(info, termhost.Input{Keys: keys})
}

// textWanted is which text of a terminal to read.
type textWanted struct {
	source string
	lines  int // -1 for as many as there are, or as is usual
	ansi   bool
}

func readOptionsOf(args cliArgs) (want textWanted, err error) {
	if want.source, err = args.choice("source", "recent", "visible", "recent-unwrapped", "detection"); err != nil {
		return want, err
	}
	format, err := args.choice("format", "text", "ansi")
	if err != nil {
		return want, err
	}
	want.ansi = format == "ansi" || args.flags["ansi"] || args.flags["raw"]
	want.lines, err = args.number("lines")
	return want, err
}

// text reads a terminal. The lines it wrapped are always joined, which herdr
// does only for recent-unwrapped.
func (c terminalCLI) text(info termhost.Info, want textWanted) (string, bool, error) {
	ctx, cancel := context.WithTimeout(c.ctx, cliAsk)
	defer cancel()
	lines, onScreen := want.lines, want.source == "visible" || want.source == "detection"
	switch {
	case onScreen:
		lines = 0
	case lines < 0:
		lines = recentLines
	case lines == 0:
		return "", true, nil
	}
	text, more, err := c.store.ReadText(ctx, info.Ref, lines, want.ansi)
	if err != nil {
		return "", false, paneFailure(info, err)
	}
	if onScreen && want.lines >= 0 {
		text, more = termhost.LastLines(text, want.lines)
	}
	return text, more, nil
}

func (c terminalCLI) read(info termhost.Info, want textWanted) (any, error) {
	text, _, err := c.text(info, want)
	if err != nil {
		return nil, err
	}
	return cliText(text), nil
}
