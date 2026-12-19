//go:build linux

package app

import "testing"

func TestWalkTreeSkipsExcludedProcessesAndTheirChildren(t *testing.T) {
	children := map[int][]int{1: {2, 3}, 3: {4}, 2: {5}}
	var seen []int
	walkTree(1, children, map[int]bool{3: true}, func(pid int) { seen = append(seen, pid) })
	got := map[int]bool{}
	for _, pid := range seen {
		got[pid] = true
	}
	if !got[1] || !got[2] || !got[5] || got[3] || got[4] {
		t.Fatalf("visited %v, want 1, 2 and 5 only", seen)
	}
}

func TestExcludedProcessRegistry(t *testing.T) {
	excludeProcess(424242)
	if !excludedProcessSet()[424242] {
		t.Fatal("process not excluded")
	}
	includeProcess(424242)
	if excludedProcessSet()[424242] {
		t.Fatal("process still excluded")
	}
}
