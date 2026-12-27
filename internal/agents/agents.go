// Package agents finds the coding agents that run in terminals. It goes by the
// programs below a shell, so it needs nothing from the agent, and cannot see
// into another machine: SSH, WSL or a container.
package agents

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
	// Program is the name of the program in front, "" for a shell at its prompt.
	Program string
	// Conversation and Folder are what the agent itself notes of them.
	Conversation string
	Folder       string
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
	names := finder{also}
	type answer struct {
		kind       Kind
		upkeep, ok bool
	}
	asked := map[int]answer{}
	agent := func(pid int) answer {
		if got, ok := asked[pid]; ok {
			return got
		}
		name := byPID[pid].Name
		var got answer
		got.kind, got.upkeep, got.ok = names.identify(name, nil)
		if got.ok || cutsNames || runsScripts(programName(name)) {
			if all := arguments(pid); len(all) > 0 {
				got.kind, got.upkeep, got.ok = names.identify(name, all)
			}
		}
		asked[pid] = got
		return got
	}
	found := map[int]Running{}
	for _, shell := range shells {
		root, ok := byPID[shell]
		if !ok || shell <= 0 {
			continue
		}
		front := func(pid int) bool {
			process := byPID[pid]
			return !process.Exiting && (root.Foreground <= 0 || process.Group == root.Foreground) && (pid == shell || startedAfter(pid, shell))
		}
		seen := map[int]bool{shell: true}
		level := []int{shell}
		var inFront []Running
	search:
		for depth := 0; depth <= maxDepth && len(level) > 0; depth++ {
			var next []int
			for _, pid := range level {
				if front(pid) {
					name := programName(byPID[pid].Name)
					if is := agent(pid); is.ok {
						running := Running{Kind: is.kind, PID: pid, Program: name}
						// A wrapper's own words may not say what the program gets.
						upkeep := is.upkeep
						for at, steps := pid, 0; at != 0 && steps < maxDepth; steps++ {
							below := 0
							for _, child := range children[at] {
								if other := agent(child); other.ok && other.kind == is.kind && !byPID[child].Exiting {
									running.child, below, upkeep = child, child, upkeep || other.upkeep
									break
								}
							}
							at = below
						}
						if !upkeep {
							inFront = append(inFront, running)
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
		if len(inFront) == 1 {
			found[shell] = inFront[0]
		}
	}
	return found
}
