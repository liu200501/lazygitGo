package app

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// macOS answers both questions from the kernel's process table. Every open
// terminal asks for its shell's name every two seconds, so starting ps for each
// answer would cost a process a time for as long as the terminals are open.

// noTTY is the device of a process without a terminal.
const noTTY = -1

// localTerminalShellCandidates lists this process's children that lead their
// own process group and own a terminal: the shells of the pty terminals.
func localTerminalShellCandidates() []int {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	self := int32(os.Getpid())
	var pids []int
	for i := range processes {
		process := &processes[i]
		if process.Eproc.Ppid == self && process.Eproc.Pgid == process.Proc.P_pid && process.Eproc.Tdev != noTTY {
			pids = append(pids, int(process.Proc.P_pid))
		}
	}
	return pids
}

// localTerminalProcessName is the program name of pid, or "" once the process
// is gone.
func localTerminalProcessName(pid int) string {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(process.Proc.P_pid) != pid {
		return ""
	}
	return strings.TrimPrefix(unix.ByteSliceToString(process.Proc.P_comm[:]), "-")
}
