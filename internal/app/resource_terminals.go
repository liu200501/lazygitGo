package app

import (
	"cmp"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// What runs in the terminals is the user's, not the app's: the readout and the
// overload guard leave it out, and the memory panel lists it by itself.

// terminalShell is a terminal to measure.
type terminalShell struct {
	key, name string
	// roots are its shell, and the agent in it, which on Windows may not be
	// below the shell.
	roots []int
	// kept says the background process has it, which then is its parent.
	kept bool
}

// processUse is what the system says of one process.
type processUse struct {
	cpuSeconds float64
	memory     uint64
	// created orders processes by their start where a parent's number may
	// belong to another process by now, and is 0 elsewhere.
	created int64
}

// terminalLoad is a row of the panel.
type terminalLoad struct {
	Key, Name string
	Memory    uint64
	// CPUPercent is the share of the whole machine.
	CPUPercent float64
	HaveCPU    bool
}

func (u terminalLoad) text() string {
	memory := formatBytes(int64(u.Memory))
	if !u.HaveCPU {
		return memory
	}
	return cpuPercentText(u.CPUPercent) + " · " + memory
}

// terminalsLoad is what all terminals use, by the most memory first, with the
// process that keeps them at the end.
type terminalsLoad struct {
	Rows  []terminalLoad
	Total terminalLoad
	at    time.Time
	// spent is the CPU time of each process, for the next measurement.
	spent map[int]float64
}

const (
	// terminalsUseStale is how old a measurement may be to tell the CPU use
	// since then.
	terminalsUseStale = 5 * time.Second
	// terminalsUseStep is how much more memory moves a terminal up the list, so
	// that rows do not change places all the time.
	terminalsUseStep = 32 << 20
	terminalsHostKey = "host"
)

// shellsToMeasure are the terminals of every repository that run here.
func (st *terminalsState) shellsToMeasure() []terminalShell {
	var shells []terminalShell
	for _, entry := range st.shellEntries() {
		if entry.pid <= 0 {
			continue
		}
		shell := terminalShell{key: entry.key, name: entry.where, roots: []int{entry.pid}, kept: entry.ref.ID != ""}
		if entry.run.PID != 0 && !entry.run.Away {
			shell.roots = append(shell.roots, entry.run.PID)
		}
		program := entry.run.Name
		if program == "" {
			program = entry.run.Program
		}
		if program != "" && !strings.Contains(entry.where, program) {
			shell.name = program + " · " + entry.where
		}
		shells = append(shells, shell)
	}
	return shells
}

// measureTerminals reads what the shells and all that runs below them use. The
// CPU use is that since before, which may be nil.
func measureTerminals(shells []terminalShell, before *terminalsLoad, now time.Time) *terminalsLoad {
	if len(shells) == 0 {
		return nil
	}
	return addTerminals(shells, agents.Processes(), readProcessUse, before, now)
}

func addTerminals(shells []terminalShell, processes []agents.Process, read func(int) (processUse, bool), before *terminalsLoad, now time.Time) *terminalsLoad {
	children, parents := map[int][]int{}, map[int]int{}
	for _, process := range processes {
		children[process.Parent] = append(children[process.Parent], process.PID)
		parents[process.PID] = process.Parent
	}
	use := &terminalsLoad{at: now, spent: map[int]float64{}}
	elapsed := 0.0
	if before != nil {
		if since := now.Sub(before.at); since > 0 && since <= terminalsUseStale {
			elapsed = since.Seconds()
		}
	}
	// The app itself may have been started in one of its terminals.
	seen := map[int]bool{0: true, os.Getpid(): true}
	measure := func(row terminalLoad, roots []int, deep bool) {
		type step struct {
			pid     int
			created int64
		}
		known := false
		if elapsed > 0 {
			_, known = before.spent[roots[0]]
		}
		var queue []step
		for _, root := range roots {
			queue = append(queue, step{pid: root})
		}
		found := false
		for ; len(queue) > 0; queue = queue[1:] {
			next := queue[0]
			if seen[next.pid] {
				continue
			}
			process, ok := read(next.pid)
			if ok && process.created != 0 && process.created < next.created {
				// Its parent ended, and the number went to one of ours.
				continue
			}
			seen[next.pid] = true
			if ok {
				found = true
				row.Memory += process.memory
				use.spent[next.pid] = process.cpuSeconds
				if known {
					// One that is new since the last time spent all of it since.
					row.CPUPercent += max(process.cpuSeconds-before.spent[next.pid], 0) / elapsed / float64(runtime.NumCPU()) * 100
				}
			}
			if deep {
				for _, child := range children[next.pid] {
					queue = append(queue, step{child, process.created})
				}
			}
		}
		if !found {
			return
		}
		row.HaveCPU, row.CPUPercent = known, min(row.CPUPercent, 100)
		use.Rows = append(use.Rows, row)
		use.Total.Memory += row.Memory
		use.Total.CPUPercent = min(use.Total.CPUPercent+row.CPUPercent, 100)
		use.Total.HaveCPU = use.Total.HaveCPU || known
	}
	for _, shell := range shells {
		measure(terminalLoad{Key: shell.key, Name: shell.name}, shell.roots, true)
	}
	slices.SortStableFunc(use.Rows, func(a, b terminalLoad) int {
		return cmp.Compare(b.Memory/terminalsUseStep, a.Memory/terminalsUseStep)
	})
	var hosts []int
	for _, shell := range shells {
		// A shell whose host is gone belongs to the system's first process.
		if parent := parents[shell.roots[0]]; shell.kept && parent > 1 && !seen[parent] && !slices.Contains(hosts, parent) {
			hosts = append(hosts, parent)
		}
	}
	if len(hosts) > 0 {
		measure(terminalLoad{Key: terminalsHostKey, Name: tr("Background process")}, hosts, false)
	}
	if len(use.Rows) == 0 {
		return nil
	}
	return use
}

// terminalShellPIDs are the shells as last read, for a readout that counts the
// processes below the app.
var terminalShellPIDs atomic.Pointer[[]int]

func (st *terminalsState) noteShellPIDs() {
	pids := st.ownShells()
	for _, info := range st.running {
		if info.PID != 0 {
			pids = append(pids, info.PID)
		}
	}
	terminalShellPIDs.Store(&pids)
	for _, entry := range st.shellEntries() {
		if entry.tab != nil && entry.ref.ID != "" {
			if _, session := entry.tab.app.terminalSessionByID(entry.session); session != nil {
				session.keptPID = entry.pid
			}
		}
	}
}

// notTheApps adds to skip the shells and the process that keeps them.
func notTheApps(skip map[int]bool, parentOf func(int) int) map[int]bool {
	pids := terminalShellPIDs.Load()
	if pids == nil {
		return skip
	}
	for _, pid := range *pids {
		skip[pid] = true
		if parent := parentOf(pid); parent > 1 && parent != os.Getpid() {
			skip[parent] = true
		}
	}
	return skip
}
