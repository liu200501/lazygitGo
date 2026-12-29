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
			Group: int(p.Eproc.Pgid), Foreground: max(int(p.Eproc.Tpgid), 0), Exiting: p.Proc.P_stat == exited, Birth: born(p)})
	}
	return all
}

func born(p *unix.KinfoProc) int64 {
	return p.Proc.P_starttime.Sec*1e6 + int64(p.Proc.P_starttime.Usec)
}

func bornAt(pid int) int64 {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || process.Proc.P_stat == exited {
		return 0
	}
	return born(process)
}

var memory patient[int, []byte]

// readMemory is what the kernel reads out of the process's own memory. It can
// hang for as long as the process does.
func readMemory(pid int) []byte {
	data, _ := memory.do(pid, processWait, func() []byte { data, _ := unix.SysctlRaw("kern.procargs2", pid); return data })
	return data
}

func arguments(pid int) []string { return parseArguments(readMemory(pid)) }

// variable is one of a process's environment, which follows its arguments. The
// system leaves it out for its own programs.
func variable(pid int, name string) string {
	data := readMemory(pid)
	if len(data) < 4 {
		return ""
	}
	count := int(binary.NativeEndian.Uint32(data))
	data = data[4:]
	end := bytes.IndexByte(data, 0)
	if end < 0 {
		return ""
	}
	data = bytes.TrimLeft(data[end:], "\x00")
	for range count {
		end := bytes.IndexByte(data, 0)
		if end < 0 {
			return ""
		}
		data = data[end+1:]
	}
	return variableIn(data, name)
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

// programFile is the file a process runs, "" where the system does not say.
func programFile(pid int) string {
	data := readMemory(pid)
	if len(data) < 4 {
		return ""
	}
	file, _, _ := bytes.Cut(data[4:], []byte{0})
	return string(file)
}
