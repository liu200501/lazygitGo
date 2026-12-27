package agents

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// AwayShell is a shell on another system: in WSL, in a container or on an SSH
// host.
type AwayShell struct {
	// Mark is what MarkerVariable was set to for the shell.
	Mark string
	// Held is the agent found before, as for FindAlso.
	Held int
}

// Away finds the agents of another Linux system, by its /proc. It keeps what it
// has read, so that most looks take one short command there. It is not safe for
// use by more than one at a time.
type Away struct {
	// Run runs a script of sh on the system, and returns what it prints.
	Run func(ctx context.Context, script string) (string, error)

	roots map[string]awayID
	words map[awayID][]string
}

// awayID tells a process from another that is given its number later, and from
// itself before it became another program.
type awayID struct {
	pid   int
	start string
	name  string
}

type awayProcess struct {
	Process
	session int
	id      awayID
}

// maxAwayWords is how many processes are asked for their arguments at a time.
const maxAwayWords = 64

// awayTable prints /proc/<pid>/stat of what has a terminal, up to the start time.
const awayTable = `cat /proc/[0-9]*/stat 2>/dev/null | sed -n 's/^\([0-9]* (.*) [A-Za-z] [0-9]* [0-9]* [0-9]* [1-9][0-9]*\( [-0-9]*\)\{15\}\).*/\1/p'`

func parseAwayTable(text string) []awayProcess {
	var all []awayProcess
	for line := range strings.Lines(text) {
		first, last := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
		if first < 0 || last < first {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(line[:first]))
		fields := strings.Fields(line[last+1:])
		if err != nil || len(fields) < 20 {
			continue
		}
		number := func(at int) int { n, _ := strconv.Atoi(fields[at]); return n }
		name := line[first+1 : last]
		all = append(all, awayProcess{
			Process: Process{PID: pid, Parent: number(1), Name: name, Group: number(2), Foreground: max(number(5), 0), Exiting: strings.Contains("ZXx", fields[0])},
			session: number(3), id: awayID{pid, fields[19], name},
		})
	}
	return all
}

// Find says what runs in the shells, by their marks. A shell at its prompt is in
// the result, without a program. One that was not found is not.
func (a *Away) Find(ctx context.Context, shells []AwayShell, programs []string) (map[string]Running, error) {
	text, err := a.Run(ctx, awayTable)
	if err != nil {
		return nil, err
	}
	table := parseAwayTable(text)
	byPID := make(map[int]awayProcess, len(table))
	for _, p := range table {
		byPID[p.PID] = p
	}
	if err := a.findRoots(ctx, shells, table, byPID); err != nil {
		return nil, err
	}
	search := search{startedAfter: func(int, int) bool { return true }, also: alsoAgents(programs), held: map[int]int{}, away: true}
	var pids []int
	sessions := map[int]bool{}
	for _, shell := range shells {
		if root, ok := a.roots[shell.Mark]; ok {
			pids = append(pids, root.pid)
			sessions[byPID[root.pid].session] = true
			if shell.Held != 0 {
				search.held[root.pid] = shell.Held
			}
		}
	}
	held := map[int]bool{}
	for _, pid := range search.held {
		held[pid] = true
	}
	var asked []awayProcess
	for _, p := range table {
		search.processes = append(search.processes, p.Process)
		if sessions[p.session] && !p.Exiting && (p.Group == p.Foreground || held[p.PID]) {
			asked = append(asked, p)
		}
	}
	if err := a.readWords(ctx, asked, table); err != nil {
		return nil, err
	}
	search.arguments = func(pid int) []string { return a.words[byPID[pid].id] }
	running := search.find(pids)
	found := map[string]Running{}
	for _, shell := range shells {
		root, ok := a.roots[shell.Mark]
		if !ok {
			continue
		}
		run := running[root.pid]
		if name := programName(root.name); run.PID == 0 && !isAnyShell(name) {
			// Started as "wsl make", with no shell around it.
			run.PID, run.Program = root.pid, name
		}
		run.Away = true
		found[shell.Mark] = run
	}
	return found, nil
}

func isAnyShell(name string) bool {
	switch name {
	case "dash", "ash", "busybox", "ksh", "mksh", "csh", "tcsh", "nu", "xonsh", "elvish", "login", "su", "sudo", "init":
		return true
	}
	return isShell(name)
}

// findRoots finds the shells that are new by the mark in their environment. A
// shell is the first process of its terminal's session.
func (a *Away) findRoots(ctx context.Context, shells []AwayShell, table []awayProcess, byPID map[int]awayProcess) error {
	known, missing := map[string]awayID{}, map[string]bool{}
	for _, shell := range shells {
		// A shell may take the place of another in its process.
		if root, ok := a.roots[shell.Mark]; ok && byPID[root.pid].id.start == root.start {
			known[shell.Mark] = byPID[root.pid].id
		} else if shell.Mark != "" {
			missing[shell.Mark] = true
		}
	}
	a.roots = known
	if len(missing) == 0 {
		return nil
	}
	var script strings.Builder
	script.WriteString("for p in")
	any := false
	for _, p := range table {
		if parent, ok := byPID[p.Parent]; p.Foreground > 0 && !p.Exiting && (!ok || parent.session != p.session) &&
			!slices.ContainsFunc(shells, func(shell AwayShell) bool { return known[shell.Mark].pid == p.PID }) {
			fmt.Fprintf(&script, " %d", p.PID)
			any = true
		}
	}
	if !any {
		return nil
	}
	script.WriteString(`; do echo "p $p"; tr '\0' '\n' 2>/dev/null </proc/$p/environ | grep '^` + MarkerVariable + `='; done 2>/dev/null; :`)
	text, err := a.Run(ctx, script.String())
	if err != nil {
		return err
	}
	pid := 0
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if rest, ok := strings.CutPrefix(line, "p "); ok {
			pid, _ = strconv.Atoi(rest)
		} else if mark, ok := strings.CutPrefix(line, MarkerVariable+"="); ok && missing[mark] && pid != 0 {
			if _, taken := known[mark]; !taken {
				known[mark] = byPID[pid].id
			}
		}
	}
	return nil
}

// readWords reads the arguments of the processes that are new, and forgets those
// of the ones that have ended.
func (a *Away) readWords(ctx context.Context, asked, table []awayProcess) error {
	words := map[awayID][]string{}
	for _, p := range table {
		if all, ok := a.words[p.id]; ok {
			words[p.id] = all
		}
	}
	a.words = words
	ids := map[int]awayID{}
	var script strings.Builder
	script.WriteString("for p in")
	for _, p := range asked {
		if _, ok := words[p.id]; !ok && len(ids) < maxAwayWords {
			ids[p.PID] = p.id
			fmt.Fprintf(&script, " %d", p.PID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// The arguments may have line ends in them, and hardly these bytes.
	script.WriteString(`; do printf '\001%s\002' $p; head -c 8192 /proc/$p/cmdline | tr '\0' '\002'; done 2>/dev/null; :`)
	text, err := a.Run(ctx, script.String())
	if err != nil {
		return err
	}
	for part := range strings.SplitSeq(text, "\x01") {
		number, rest, _ := strings.Cut(part, "\x02")
		pid, _ := strconv.Atoi(number)
		if id, ok := ids[pid]; ok && rest != "" {
			all := strings.Split(strings.TrimRight(rest, "\x02"), "\x02")
			words[id] = all[:min(len(all), maxAwayArguments)]
		}
	}
	return nil
}

// maxAwayArguments is enough to pass an interpreter's flags and see its script.
const maxAwayArguments = 32
