package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
)

// A shell started on a pty is found among this process's children and named
// from the kernel's process table, without running ps.
func TestTerminalShellIsReadFromTheProcessTable(t *testing.T) {
	before := localTerminalShellCandidates()
	pane, err := terminal.New(terminal.Options{Command: []string{"/bin/cat"}, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer pane.Close()
	found := func() string {
		for _, pid := range localTerminalShellCandidates() {
			if !slices.Contains(before, pid) {
				return localTerminalProcessName(pid)
			}
		}
		return ""
	}
	name := ""
	for deadline := time.Now().Add(5 * time.Second); name != "cat" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		name = found()
	}
	if name != "cat" {
		t.Fatalf("the shell's program is %q", name)
	}
	if gone := localTerminalProcessName(1 << 30); gone != "" {
		t.Fatalf("a process that is not there is called %q", gone)
	}
}

func BenchmarkTerminalProcessName(b *testing.B) {
	for b.Loop() {
		localTerminalProcessName(1)
	}
}
