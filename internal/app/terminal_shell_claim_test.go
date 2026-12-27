package app

import "testing"

// The shell of a closed terminal may run on for a moment. A terminal opened
// then must not take it for its own, or an agent shows on the wrong one.
func TestClosedTerminalsShellIsNotTakenForANewOne(t *testing.T) {
	var claims terminalShellClaims
	open := func(before ...int) *terminalShellTracker {
		tracker := &terminalShellTracker{in: &claims, before: before}
		tracker.enqueue()
		return tracker
	}
	closed := open()
	if pid := closed.claim([]int{10}); pid != 10 {
		t.Fatalf("the first shell is %d", pid)
	}
	closed.release()
	// This one is closed before its shell, 11, was found.
	open(10).release()

	next, last := open(10, 11), open(10, 11)
	if pid := next.claim([]int{10, 11}); pid != 0 {
		t.Fatalf("the shell of a closed terminal was taken: %d", pid)
	}
	// Two opened together get theirs in the order they were started.
	running := []int{10, 11, 12, 13}
	if pid := last.claim(running); pid != 0 {
		t.Fatalf("the last one took %d before its turn", pid)
	}
	if pid := next.claim(running); pid != 12 {
		t.Fatalf("the next shell is %d, want 12", pid)
	}
	if pid := last.claim(running); pid != 13 {
		t.Fatalf("the last shell is %d, want 13", pid)
	}
}
