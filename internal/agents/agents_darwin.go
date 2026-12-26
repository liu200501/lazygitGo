package agents

import (
	"bytes"
	"encoding/binary"
	"time"

	"golang.org/x/sys/unix"
)

// exited is the state of a process whose parent has not asked after it yet.
const exited = 5

// Processes is the system's process table, nil when it cannot be read.
func Processes() []Process {
	table, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	all := make([]Process, 0, len(table))
	for i := range table {
		p := &table[i]
		all = append(all, Process{PID: int(p.Proc.P_pid), Parent: int(p.Eproc.Ppid), Name: unix.ByteSliceToString(p.Proc.P_comm[:]),
			Group: int(p.Eproc.Pgid), Foreground: max(int(p.Eproc.Tpgid), 0), Exiting: p.Proc.P_stat == exited})
	}
	return all
}

func arguments(pid int) []string {
	data, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil
	}
	return parseArguments(data)
}

// parseArguments reads the kernel's answer: how many arguments there are, the
// program's file, padding, then the arguments, each ending in NUL.
func parseArguments(data []byte) []string {
	if len(data) < 4 {
		return nil
	}
	count := int(binary.NativeEndian.Uint32(data))
	data = data[4:]
	end := bytes.IndexByte(data, 0)
	if end < 0 {
		return nil
	}
	data = bytes.TrimLeft(data[end:], "\x00")
	var all []string
	for len(all) < min(count, maxArguments) {
		end := bytes.IndexByte(data, 0)
		if end < 0 {
			break
		}
		all = append(all, string(data[:end]))
		data = data[end+1:]
	}
	return all
}

func startTime(pid int) (time.Time, bool) {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, false
	}
	started := process.Proc.P_starttime
	return time.Unix(started.Sec, int64(started.Usec)*1000), true
}
