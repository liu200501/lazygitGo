package agents

import (
	"slices"
	"strings"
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

// terminalMarker is the MarkerVariable a process was started with, or "".
func terminalMarker(pid int) string { return variable(pid, MarkerVariable) }

func namedAgent(pid int) string { return variable(pid, NameVariable) }

func bornAt(pid int) int64 {
	process, err := open(pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(process, &created, &exited, &kernel, &user) != nil || exited != (windows.Filetime{}) {
		return 0
	}
	return created.Nanoseconds()
}

// variable is one that a process was started with, or "".
func variable(pid int, name string) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	read := func(at, into unsafe.Pointer, size uintptr) bool {
		var got uintptr
		return at != nil && windows.ReadProcessMemory(process, uintptr(at), (*byte)(into), size, &got) == nil && got == size
	}
	var basic windows.PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(process, windows.ProcessBasicInformation, unsafe.Pointer(&basic), uint32(unsafe.Sizeof(basic)), nil) != nil {
		return ""
	}
	var peb windows.PEB
	var parameters windows.RTL_USER_PROCESS_PARAMETERS
	if !read(unsafe.Pointer(basic.PebBaseAddress), unsafe.Pointer(&peb), unsafe.Sizeof(peb)) ||
		!read(unsafe.Pointer(peb.ProcessParameters), unsafe.Pointer(&parameters), unsafe.Sizeof(parameters)) {
		return ""
	}
	// An environment is rarely above a few kilobytes.
	size := parameters.EnvironmentSize / 2 * 2
	if size == 0 || size > 1<<20 {
		return ""
	}
	block := make([]uint16, size/2)
	if !read(parameters.Environment, unsafe.Pointer(&block[0]), size) {
		return ""
	}
	for len(block) > 0 && block[0] != 0 {
		end := slices.Index(block, 0)
		if end < 0 {
			break
		}
		if len(block) > len(name) && block[len(name)] == '=' {
			if key, value, _ := strings.Cut(windows.UTF16ToString(block[:end]), "="); strings.EqualFold(key, name) {
				return value
			}
		}
		block = block[end+1:]
	}
	return ""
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

// programFile is the file a process runs, "" where the system does not say.
func programFile(pid int) string {
	process, err := open(pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(process, 0, &name[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:size])
}
