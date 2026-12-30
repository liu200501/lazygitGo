//go:build !linux

package app

import "github.com/FleetingEcho/lazygitGo/internal/agents"

// languageServerMemory is the memory held by the language servers and what they
// started, which the readout does not count. It is zero where the system is not
// asked about other processes.
func languageServerMemory() uint64 {
	servers := excludedProcessSet()
	if len(servers) == 0 {
		return 0
	}
	return memoryBelow(servers, agents.Processes(), readProcessUse)
}

// memoryBelow adds up the processes in roots and all below them, each once.
func memoryBelow(roots map[int]bool, processes []agents.Process, read func(int) (processUse, bool)) uint64 {
	children := map[int][]int{}
	for _, process := range processes {
		children[process.Parent] = append(children[process.Parent], process.PID)
	}
	type step struct {
		pid     int
		created int64
	}
	var queue []step
	for pid := range roots {
		queue = append(queue, step{pid: pid})
	}
	var total uint64
	seen := map[int]bool{0: true}
	for ; len(queue) > 0; queue = queue[1:] {
		next := queue[0]
		if seen[next.pid] {
			continue
		}
		use, ok := read(next.pid)
		if ok && use.created != 0 && use.created < next.created {
			// Its parent ended, and the number went to one of ours.
			continue
		}
		seen[next.pid] = true
		if ok {
			total += use.memory
		}
		for _, child := range children[next.pid] {
			queue = append(queue, step{child, use.created})
		}
	}
	return total
}
