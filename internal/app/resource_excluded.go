package app

import "sync"

// excludedProcesses are child processes the app starts for the user's benefit
// (language servers) whose memory and CPU are not the app's own. The status bar
// and the overload guard skip them and everything below them; the memory panel
// lists them separately.
var excludedProcesses = struct {
	sync.Mutex
	pids map[int]struct{}
}{pids: map[int]struct{}{}}

func excludeProcess(pid int) {
	if pid <= 0 {
		return
	}
	excludedProcesses.Lock()
	excludedProcesses.pids[pid] = struct{}{}
	excludedProcesses.Unlock()
}

func includeProcess(pid int) {
	excludedProcesses.Lock()
	delete(excludedProcesses.pids, pid)
	excludedProcesses.Unlock()
}

func excludedProcessSet() map[int]bool {
	excludedProcesses.Lock()
	defer excludedProcesses.Unlock()
	set := make(map[int]bool, len(excludedProcesses.pids))
	for pid := range excludedProcesses.pids {
		set[pid] = true
	}
	return set
}
