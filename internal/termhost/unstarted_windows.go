package termhost

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A shell whose console closes just as it starts a program leaves that program
// made but never let run: it has no way to end, and keeps the console's process
// with it. endUnstarted ends the ones that parents, which are gone by now, made.
func endUnstarted(parents map[uint32]bool) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return // what is read below has the places of a 64-bit system
	}
	buf := make([]uint64, 1<<16)
	for range 6 {
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)*8), &need)
		if err == nil {
			break
		}
		if err != windows.STATUS_INFO_LENGTH_MISMATCH {
			return
		}
		buf = make([]uint64, int(need)/8+1<<14)
	}
	const (
		processSize, threadSize = 256, 80
		waiting, suspended      = 5, 5
	)
	for base := unsafe.Pointer(&buf[0]); ; {
		next, threads := *(*uint32)(base), *(*uint32)(unsafe.Add(base, 4))
		used := *(*int64)(unsafe.Add(base, 40)) + *(*int64)(unsafe.Add(base, 48))
		pid, parent := *(*uintptr)(unsafe.Add(base, 80)), *(*uintptr)(unsafe.Add(base, 88))
		if parents[uint32(parent)] && threads == 1 && used == 0 {
			thread := unsafe.Add(base, processSize)
			state, reason := *(*uint32)(unsafe.Add(thread, 68)), *(*uint32)(unsafe.Add(thread, 72))
			if state == waiting && reason == suspended {
				endProcess(uint32(pid))
			}
		}
		if next == 0 {
			return
		}
		base = unsafe.Add(base, next)
	}
}

func endProcess(pid uint32) {
	process, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return
	}
	_ = windows.TerminateProcess(process, 1)
	windows.CloseHandle(process)
}

// family is a program and all that it started, as far as those between still
// run.
func family(root uint32) map[uint32]bool {
	found := map[uint32]bool{root: true}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return found
	}
	defer windows.CloseHandle(snapshot)
	parents := map[uint32]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parents[entry.ProcessID] = entry.ParentProcessID
	}
	for more := true; more; {
		more = false
		for pid, parent := range parents {
			if pid != 0 && found[parent] && !found[pid] {
				found[pid], more = true, true
			}
		}
	}
	return found
}

// consoleProcess is the process behind a pseudo-console, 0 if it is not known.
// The handle points at three: the pipe of its signals, a reference, and this.
func consoleProcess(console windows.Handle) windows.Handle {
	behind := (**(**[3]windows.Handle)(unsafe.Pointer(&console)))[2]
	if id, err := windows.GetProcessId(behind); err != nil || id == 0 {
		return 0
	}
	var own windows.Handle
	self := windows.CurrentProcess()
	if windows.DuplicateHandle(self, behind, self, &own, windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, 0) != nil {
		return 0
	}
	return own
}

// consoleWait is how long a console may go on once it was closed. Windows gives
// a program five seconds to end by itself.
const consoleWait = 7 * time.Second

// endConsole ends a closed console that a program goes on holding.
func endConsole(process windows.Handle) {
	if process == 0 {
		return
	}
	defer windows.CloseHandle(process)
	if event, _ := windows.WaitForSingleObject(process, uint32(consoleWait.Milliseconds())); event == uint32(windows.WAIT_TIMEOUT) {
		_ = windows.TerminateProcess(process, 1)
	}
}
