// Package agents finds the coding agents that run in terminals. It goes by the
// programs below a shell, so it needs nothing from the agent, and cannot see
// into another machine: SSH, WSL or a container.
package agents

import (
	"path"
	"strings"
)

// Kind is an agent the package knows.
type Kind struct{ ID, Name string }

// Process is an entry of the system's process table.
type Process struct {
	PID, Parent int
	// Name is the program's file name, which some systems cut short.
	Name string
	// Group is the process's group, and Foreground the group that has its
	// terminal, 0 where a system has no such thing.
	Group, Foreground int
	// Exiting is set for one that has ended, or is about to. Its arguments are
	// not read, which can wait without end for it.
	Exiting bool
}

// known is by program name. A name that is also a common word or another
// well-known tool's is left out: a wrong agent is worse than none.
var known = map[string]Kind{
	"claude":       {"claude", "Claude Code"},
	"codex":        {"codex", "Codex"},
	"gemini":       {"gemini", "Gemini CLI"},
	"opencode":     {"opencode", "OpenCode"},
	"aider":        {"aider", "Aider"},
	"cursor-agent": {"cursor-agent", "Cursor Agent"},
	"copilot":      {"copilot", "GitHub Copilot"},
	"amp":          {"amp", "Amp"},
	"crush":        {"crush", "Crush"},
	"qwen":         {"qwen", "Qwen Code"},
	"droid":        {"droid", "Droid"},
	"cline":        {"cline", "Cline"},
	"devin":        {"devin", "Devin"},
	"grok":         {"grok", "Grok"},
	"kilo":         {"kilo", "Kilo Code"},
	"kimi":         {"kimi", "Kimi"},
	"kiro-cli":     {"kiro-cli", "Kiro"},
	"qodercli":     {"qodercli", "Qoder"},
	"agy":          {"agy", "Antigravity"},
	"pi":           {"pi", "Pi"},
}

// packages are the folders of agents whose script has a name of no use.
var packages = []struct{ folder, name string }{
	{"/@anthropic-ai/claude-code/", "claude"},
	{"/@openai/codex/", "codex"},
	{"/@google/gemini-cli/", "gemini"},
	{"/@github/copilot/", "copilot"},
	{"/@sourcegraph/amp/", "amp"},
	{"/@qwen-code/qwen-code/", "qwen"},
	{"/opencode-ai/", "opencode"},
	{"/pi-coding-agent/", "pi"}, // of @earendil-works, and @mariozechner before
	{"/cursor-agent/versions/", "cursor-agent"},
}

// maxDepth and maxProcesses bound the search below one shell. An agent is a
// wrapper or two away from it; a build may have hundreds of programs.
const (
	maxDepth     = 5
	maxProcesses = 200
)

func programName(file string) string {
	name := strings.ToLower(path.Base(strings.ReplaceAll(file, `\`, "/")))
	name = strings.TrimPrefix(name, "-")
	return strings.TrimSuffix(name, ".exe")
}

func runsScripts(name string) bool {
	return name == "node" || name == "bun" || name == "deno" || strings.HasPrefix(name, "python")
}

// identify names the agent a process is, by its program or the script that
// its interpreter runs. A path that only mentions an agent does not count. also
// are agents by program name that the package does not know.
func identify(name string, arguments []string, also map[string]Kind) (Kind, bool) {
	known := func(name string) (Kind, bool) {
		kind, ok := known[name]
		if !ok {
			kind, ok = also[name]
		}
		return kind, ok
	}
	names := []string{programName(name)}
	if len(arguments) > 0 {
		names = append(names, programName(arguments[0]))
	}
	script := false
	for _, name := range names {
		if kind, ok := known(name); ok {
			return kind, true
		}
		script = script || runsScripts(name)
	}
	if !script {
		return Kind{}, false
	}
	for _, argument := range arguments[min(1, len(arguments)):] {
		if strings.HasPrefix(argument, "-") {
			continue
		}
		file := strings.ToLower(strings.ReplaceAll(argument, `\`, "/"))
		for _, p := range packages {
			if strings.Contains(file, p.folder) {
				return known(p.name)
			}
		}
		base := path.Base(file)
		return known(strings.TrimSuffix(base, path.Ext(base)))
	}
	return Kind{}, false
}

// Running is what runs in a shell.
type Running struct {
	// Kind is the agent, empty for any other program.
	Kind
	// PID is the agent's process, or the program's.
	PID int
	// Program is the name of the program in front, "" for a shell at its prompt.
	Program string
	// State, Conversation and Folder are what the agent itself notes of them.
	State        State
	Conversation string
	Folder       string
	// child is the first process below the agent that is the same agent, as
	// where a script starts the program proper.
	child int
}

// helpers are programs that shells and consoles keep beside them, which are not
// a command of the user's.
var helpers = map[string]bool{"conhost": true, "openconsole": true, "gitstatusd": true, "winpty-agent": true}

// Find says what runs in each of the shells, by the shell's process. A shell at
// its prompt is not in the result. Where terminals have a foreground, what was
// suspended or put in the background does not count. An agent that another one
// started is passed over for the one nearest the shell.
func Find(shells []int) map[int]Running { return FindAlso(shells, nil) }

// FindAlso is Find that takes more programs for agents, by their names.
func FindAlso(shells []int, programs []string) map[int]Running {
	if len(shells) == 0 {
		return nil
	}
	also := map[string]Kind{}
	for _, program := range programs {
		// An interpreter runs anything.
		if name := programName(program); name != "" && name != "." && !runsScripts(name) {
			also[name] = Kind{ID: "also:" + name, Name: program}
		}
	}
	found := find(shells, Processes(), arguments, startedAfter, also)
	for shell, running := range found {
		if running.ID == "claude" {
			describeClaude(&running, claudeFolder())
			found[shell] = running
		}
	}
	return found
}

func find(shells []int, processes []Process, arguments func(int) []string, startedAfter func(child, shell int) bool, also map[string]Kind) map[int]Running {
	byPID, children := make(map[int]Process, len(processes)), map[int][]int{}
	for _, p := range processes {
		byPID[p.PID] = p
		if p.Parent != p.PID {
			children[p.Parent] = append(children[p.Parent], p.PID)
		}
	}
	agent := func(pid int) (Kind, bool) {
		name := byPID[pid].Name
		kind, ok := identify(name, nil, also)
		if !ok && (cutsNames || runsScripts(programName(name))) {
			kind, ok = identify(name, arguments(pid), also)
		}
		return kind, ok
	}
	found := map[int]Running{}
	for _, shell := range shells {
		root, ok := byPID[shell]
		if !ok || shell <= 0 {
			continue
		}
		seen := map[int]bool{shell: true}
		level := []int{shell}
	search:
		for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
			var next []int
			for _, pid := range level {
				process := byPID[pid]
				front := !process.Exiting && (root.Foreground <= 0 || process.Group == root.Foreground) && (pid == shell || startedAfter(pid, shell))
				if front {
					name := programName(process.Name)
					if kind, ok := agent(pid); ok {
						running := Running{Kind: kind, PID: pid, Program: name}
						for _, child := range children[pid] {
							if other, ok := agent(child); ok && other == kind {
								running.child = child
								break
							}
						}
						found[shell] = running
						break search
					}
					if _, busy := found[shell]; !busy && pid != shell && !helpers[name] {
						found[shell] = Running{PID: pid, Program: name}
					}
				}
				for _, child := range children[pid] {
					if !seen[child] && len(seen) < maxProcesses {
						seen[child] = true
						next = append(next, child)
					}
				}
			}
			level = next
		}
	}
	return found
}
