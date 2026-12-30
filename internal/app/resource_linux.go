package app

import (
	"bytes"
	"os"
	"strconv"
	"strings"
)

// clockTicks is how many ticks of CPU time a second holds in /proc/<pid>/stat.
// Linux fixes it at 100 for every architecture it runs on.
const clockTicks = 100

func systemMemoryBytes() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, _ := strconv.ParseUint(fields[0], 10, 64)
				return kb * 1024
			}
		}
	}
	return 0
}

type procStat struct {
	ppid         int
	cpuTicks     uint64 // user + system, this process
	childTicks   uint64 // user + system of children it has waited for
	residentPage uint64
}

// parseProcStat reads one /proc/<pid>/stat. The command name sits in
// parentheses and may hold spaces or parentheses, so the rest is read from the
// last closing one.
func parseProcStat(data []byte) (procStat, bool) {
	end := bytes.LastIndexByte(data, ')')
	if end < 0 || end+2 > len(data) {
		return procStat{}, false
	}
	fields := strings.Fields(string(data[end+2:]))
	// After pid and comm: state is field 0, ppid 1, utime 11, stime 12,
	// cutime 13, cstime 14, rss 21.
	if len(fields) < 22 {
		return procStat{}, false
	}
	number := func(i int) uint64 {
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		return v
	}
	ppid, _ := strconv.Atoi(fields[1])
	return procStat{
		ppid: ppid, cpuTicks: number(11) + number(12),
		childTicks: number(13) + number(14), residentPage: number(21),
	}, true
}

// scanProcesses reads every process's stat once.
func scanProcesses() (procs map[int]procStat, children map[int][]int) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, nil
	}
	procs = make(map[int]procStat, 256)
	children = make(map[int][]int)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}
		if stat, ok := parseProcStat(data); ok {
			procs[pid] = stat
			children[stat.ppid] = append(children[stat.ppid], pid)
		}
	}
	return procs, children
}

// walkTree calls visit for root and every process below it, skipping the
// processes in skip together with their descendants.
func walkTree(root int, children map[int][]int, skip map[int]bool, visit func(pid int)) {
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if skip[pid] {
			continue
		}
		visit(pid)
		queue = append(queue, children[pid]...)
	}
}

// readProcessTree is the CPU time and resident memory of this process and every
// process below it: the git commands the app starts are the heavy part. Language
// servers and what runs in the terminals are left out; they are the user's, not
// the app's.
func readProcessTree() (cpuSeconds float64, rss uint64, ok bool) {
	procs, children := scanProcesses()
	root, found := procs[os.Getpid()]
	if !found {
		return 0, 0, false
	}
	ticks := root.childTicks // children already gone still count
	skip := notTheApps(excludedProcessSet(), func(pid int) int { return procs[pid].ppid })
	walkTree(os.Getpid(), children, skip, func(pid int) {
		ticks += procs[pid].cpuTicks
		rss += privateMemory(pid)
	})
	return float64(ticks) / clockTicks, rss, true
}

// languageServerMemory is the memory held by the language servers and what they
// started, which the readout does not count.
func languageServerMemory() uint64 {
	_, children := scanProcesses()
	var total uint64
	for pid := range excludedProcessSet() {
		walkTree(pid, children, nil, func(p int) { total += privateMemory(p) })
	}
	return total
}

// privateMemory is the memory a process holds for itself: its anonymous pages
// (the heap, the stacks) and shared memory it created. The resident size counts
// the program and every shared library mapped in as well, which belong to the
// system and are shared with other programs, so it overstates what the app uses.
func privateMemory(pid int) uint64 {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	var total uint64
	for _, line := range strings.Split(string(data), "\n") {
		for _, key := range []string{"RssAnon:", "RssShmem:"} {
			if rest, ok := strings.CutPrefix(line, key); ok {
				fields := strings.Fields(rest)
				if len(fields) > 0 {
					kb, _ := strconv.ParseUint(fields[0], 10, 64)
					total += kb * 1024
				}
			}
		}
	}
	return total
}

func privateMemoryOfSelf() uint64 { return privateMemory(os.Getpid()) }

func readProcessUse(pid int) (processUse, bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return processUse{}, false
	}
	stat, ok := parseProcStat(data)
	return processUse{cpuSeconds: float64(stat.cpuTicks) / clockTicks, memory: privateMemory(pid)}, ok
}
