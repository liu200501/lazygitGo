//go:build windows

package app

import "syscall"

const belowNormalPriorityClass = 0x00004000

func lowerProcessPriority() {
	handle, err := syscall.GetCurrentProcess()
	if err != nil {
		return
	}
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetPriorityClass")
	_, _, _ = proc.Call(uintptr(handle), belowNormalPriorityClass)
}
