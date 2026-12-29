// Package agents finds the coding agents that run in terminals. It goes by the
// programs below a shell, so it needs nothing from the agent. On another system,
// which is WSL, a container or an SSH host, Away asks for them there.
package agents

import "slices"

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
	// Birth tells it from another that is given its number later, 0 where the
	// table does not say.
	Birth int64
}

// Held is an agent that was found before.
type Held struct {
	PID   int
	Birth int64
}

// maxDepth and maxProcesses bound the search below one shell. An agent is a
// few wrappers away from it; a build may have hundreds of programs.
const (
	maxDepth     = 10
	maxProcesses = 200
)

// Running is what runs in a shell.
type Running struct {
	// Kind is the agent, empty for any other program.
	Kind
	// PID is the agent's process, or the program's.
	PID int
	// Birth is the process's own, as in Process; 0 when it is not known.
	Birth int64
	// Program is the name of the program in front, "" for a shell at its prompt.
	Program string
	// Conversation and Folder are what the agent itself notes of them.
	Conversation string
	Folder       string
	// Behind says the agent was suspended or put in the background, so that the
	// terminal shows something else.
	Behind bool
	// Away says that PID is a process of another system (Away).
	Away bool
	// child is the last of the processes below the agent that are the same
	// agent, as where a script starts the program proper.
	child int
}

// helpers are programs that shells and consoles keep beside them, which are not
// a command of the user's.
var helpers = map[string]bool{"conhost": true, "openconsole": true, "gitstatusd": true, "winpty-agent": true}

// Find says what runs in each of the shells, by the shell's process. A shell at
// its prompt is not in the result. Where terminals have a foreground, what was
// suspended or put in the background does not count. Elsewhere two agents side
// by side are none, as nothing says which of them has the terminal. An agent
// that another one started is passed over for the one nearest the shell.
func Find(shells []int) map[int]Running { return FindAlso(shells, nil, nil) }

// FindAlso is Find that takes more programs for agents, by their names. held are
// the agents found before, by their shells: one of them that was suspended since
// is still its shell's, until it ends or another takes its place. The result is
// nil when the system does not say what runs.
func FindAlso(shells []int, programs []string, held map[int]Held) map[int]Running {
	if len(shells) == 0 {
		return nil
	}
	processes := Processes()
	if len(processes) == 0 {
		return nil
	}
	found := search{processes: processes, arguments: arguments, startedAfter: startedAfter, marker: terminalMarker, named: namedAgent, bornAt: bornAt, also: alsoAgents(programs), held: held}.find(shells)
	for shell, running := range found {
		if running.ID == "claude" {
			if told, ok := claudeNotes.do(Held{running.PID, running.Birth}, filesWait, func() Running {
				one := running
				describeClaude(&one, claudeFolder())
				return one
			}); ok {
				running.Conversation, running.Folder = told.Conversation, told.Folder
				found[shell] = running
			}
		}
	}
	return found
}

var claudeNotes patient[Held, Running]

// NameVariable names the agent that a program is, or that a wrapper runs where
// this system does not see it, as in a sandbox: "LAZYGITGO_AGENT=codex box codex".
const NameVariable = "LAZYGITGO_AGENT"

// alsoAgents are the programs that the user counts as agents, by their names.
func alsoAgents(programs []string) map[string]Kind {
	also := map[string]Kind{}
	for _, program := range programs {
		// An interpreter runs anything.
		if name := programName(program); name != "" && name != "." && !runsScripts(name) {
			also[name] = Kind{ID: "also:" + name, Name: program}
		}
	}
	return also
}

// MarkerVariable is set, to a value of its own, for a shell whose programs may
// leave its process tree, as those of Git Bash do where one takes the place of
// another. They are told by the value, which they inherit. A shell on another
// system is found there by it (Away).
const MarkerVariable = "LAZYGITGO_TERMINAL_ID"

// answer is what a process was found to be.
type answer struct {
	kind       Kind
	upkeep, ok bool
}

type search struct {
	processes    []Process
	arguments    func(int) []string
	startedAfter func(child, shell int) bool
	// marker is the MarkerVariable of a process, "" for none.
	marker func(int) string
	// named is the NameVariable of a process, "" for none.
	named func(int) string
	// bornAt is the Birth of a process whose table does not say it.
	bornAt func(int) int64
	also   map[string]Kind
	held   map[int]Held
	// away says the processes are those of another system, a Linux.
	away bool
}

func (s search) find(shells []int) map[int]Running {
	byPID, children := make(map[int]Process, len(s.processes)), map[int][]int{}
	for _, p := range s.processes {
		byPID[p.PID] = p
		if p.Parent != p.PID {
			children[p.Parent] = append(children[p.Parent], p.PID)
		}
	}
	names := finder{s.also, s.away}
	asked := map[int]answer{}
	agent := func(pid int) answer {
		if got, ok := asked[pid]; ok {
			return got
		}
		name := byPID[pid].Name
		var got answer
		got.kind, got.upkeep, got.ok = names.identify(name, nil)
		if got.ok || cutsNames || s.away || runsScripts(programName(name)) {
			if all := s.arguments(pid); len(all) > 0 {
				got.kind, got.upkeep, got.ok = names.identify(name, all)
			}
		}
		asked[pid] = got
		return got
	}
	// told are what the shells themselves have for a name, which everything in
	// them inherits and which so says nothing.
	told := map[string]bool{"": true}
	if s.named != nil {
		for _, shell := range shells {
			told[s.named(shell)] = true
		}
	}
	// called is the agent that a program without a name of use was said to be.
	called := func(pid int) answer {
		program := programName(byPID[pid].Name)
		if s.named == nil || helpers[program] {
			return answer{}
		}
		name := s.named(pid)
		if told[name] {
			return answer{}
		}
		if isShell(program) && len(s.arguments(pid)) < 2 {
			return answer{} // one to type in
		}
		kind, ok := names.byName(programName(name))
		return answer{kind: kind, ok: ok}
	}
	birth := func(pid int) int64 {
		if born := byPID[pid].Birth; born != 0 || s.bornAt == nil {
			return born
		}
		return s.bornAt(pid)
	}
	// running describes the agent of a process, and says whether it is at work
	// and not only looked after. A wrapper's own words may not say what the
	// program below it gets. An agent itself may start another of its kind to
	// serve it, as OpenCode does, which says nothing of the agent.
	running := func(pid int, is answer) (Running, bool) {
		found, upkeep := Running{Kind: is.kind, PID: pid, Program: programName(byPID[pid].Name)}, is.upkeep
		for at, steps := pid, 0; at != 0 && steps < maxDepth; steps++ {
			below := 0
			for _, child := range children[at] {
				if byPID[child].Exiting {
					continue
				}
				if other := agent(child); other.ok && other.kind == is.kind && (!other.upkeep || runsScripts(programName(byPID[at].Name))) {
					found.child, below, upkeep = child, child, upkeep || other.upkeep
					break
				}
			}
			at = below
		}
		return found, !upkeep
	}
	found := map[int]Running{}
	for _, shell := range shells {
		root, ok := byPID[shell]
		if !ok || shell <= 0 {
			continue
		}
		front := func(pid int) bool {
			process := byPID[pid]
			return !process.Exiting && (root.Foreground <= 0 || process.Group == root.Foreground) && (pid == shell || s.startedAfter(pid, shell))
		}
		seen := map[int]bool{shell: true}
		level := []int{shell}
		var inFront []Running
		var behind Running
	search:
		for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
			var next []int
			for _, pid := range level {
				if front(pid) {
					name := programName(byPID[pid].Name)
					is := agent(pid)
					if !is.ok && pid != shell {
						is = called(pid)
					}
					if is.ok {
						if one, works := running(pid, is); works {
							inFront = append(inFront, one)
							if root.Foreground > 0 {
								break search
							}
						} else if _, busy := found[shell]; !busy && pid != shell {
							found[shell] = Running{PID: pid, Program: name}
						}
						// What it started is its own.
						continue
					}
					if _, busy := found[shell]; !busy && pid != shell && !helpers[name] {
						found[shell] = Running{PID: pid, Program: name}
					}
				} else if process := byPID[pid]; pid == s.held[shell].PID && !process.Exiting && process.Group != root.Group &&
					sameBirth(birth(pid), s.held[shell].Birth) {
					// One in the shell's own group is no job that could be suspended.
					is := agent(pid)
					if !is.ok {
						is = called(pid)
					}
					if is.ok {
						behind, _ = running(pid, is)
						behind.Behind = true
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
		if len(inFront) == 0 && s.marker != nil && losesPrograms[programName(root.Name)] {
			if mark := s.marker(shell); mark != "" {
				inFront = s.marked(mark, byPID, agent, running)
			}
		}
		switch {
		case len(inFront) == 1:
			found[shell] = inFront[0]
		case len(inFront) == 0 && behind.PID != 0:
			found[shell] = behind
		}
		if one := found[shell]; one.ID != "" {
			one.Birth = birth(one.PID)
			found[shell] = one
		}
	}
	return found
}

// sameBirth says two births may be of one process: one that is not known is no
// sign that they are not.
func sameBirth(a, b int64) bool { return a == b || a == 0 || b == 0 }

// Has says a process is the agent's own.
func (r Running) Has(pid int) bool { return pid != 0 && (pid == r.PID || pid == r.child) }

// Runs says that an agent found before is still there, whatever a search says:
// false also where that cannot be told.
func Runs(agent Running) bool {
	if agent.PID <= 0 || agent.Birth == 0 || agent.Away {
		return false
	}
	return bornAt(agent.PID) == agent.Birth
}

// losesPrograms are the shells that MarkerVariable is for.
var losesPrograms = map[string]bool{"bash": true, "zsh": true, "fish": true}

// marked are the agents that carry the mark of a shell, without those that
// another of them started.
func (s search) marked(mark string, byPID map[int]Process, agent func(int) answer, running func(int, answer) (Running, bool)) []Running {
	carries := map[int]bool{}
	var all []Running
	for _, process := range s.processes {
		if process.Exiting {
			continue
		}
		if is := agent(process.PID); is.ok && s.marker(process.PID) == mark {
			if one, works := running(process.PID, is); works {
				carries[process.PID] = true
				all = append(all, one)
			}
		}
	}
	return slices.DeleteFunc(all, func(one Running) bool {
		at := one.PID
		for range maxDepth {
			parent := byPID[at].Parent
			if parent == at || parent == 0 {
				return false
			}
			if carries[parent] && s.startedAfter(at, parent) {
				return true
			}
			at = parent
		}
		return false
	})
}
