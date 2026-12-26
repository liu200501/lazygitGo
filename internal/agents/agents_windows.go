package agents

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// cutsNames says a process's name may not be its program's, so that its
// arguments are always read.
const cutsNames = false

// Processes is the system's process table, nil when it cannot be read.
func Processes() []Process {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	var all []Process
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		all = append(all, Process{PID: int(entry.ProcessID), Parent: int(entry.ParentProcessID), Name: windows.UTF16ToString(entry.ExeFile[:])})
	}
	return all
}

func open(pid int) (windows.Handle, error) {
	return windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
}

func arguments(pid int) []string {
	process, err := open(pid)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(process)
	// A command line is at most 32767 characters, after the string's header.
	buffer := make([]uint64, (64<<10+64)/8)
	var used uint32
	if windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, unsafe.Pointer(&buffer[0]), uint32(len(buffer)*8), &used) != nil {
		return nil
	}
	line := (*windows.NTUnicodeString)(unsafe.Pointer(&buffer[0])).String()
	all, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return nil
	}
	return all
}

// startedAfter guards against a parent that has ended and whose number the
// shell was given since: Windows does not move its children to another.
func startedAfter(child, shell int) bool {
	c, childOK := startTime(child)
	s, shellOK := startTime(shell)
	return !childOK || !shellOK || !c.Before(s)
}

func startTime(pid int) (time.Time, bool) {
	process, err := open(pid)
	if err != nil {
		return time.Time{}, false
	}
	defer windows.CloseHandle(process)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(process, &created, &exited, &kernel, &user) != nil {
		return time.Time{}, false
	}
	return time.Unix(0, created.Nanoseconds()), true
}
