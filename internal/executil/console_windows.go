//go:build windows

package executil

import (
	"os/exec"
	"time"

	"golang.org/x/sys/windows"
)

var (
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	attachConsole = kernel32.NewProc("AttachConsole")
	freeConsole   = kernel32.NewProc("FreeConsole")
)

// HideChildConsoles is for a GUI process about to run code that starts console
// programs without ConfigureBackgroundCommand: Windows would give each of them
// a visible window. It joins the hidden console of a helper, which they then
// inherit. Call the returned function when done.
func HideChildConsoles() (release func()) {
	release = func() {}
	// The helper waits on its input and ends when it is closed, also when
	// this process dies.
	helper := exec.Command("cmd.exe", "/d", "/q")
	ConfigureBackgroundCommand(helper)
	input, err := helper.StdinPipe()
	if err != nil || helper.Start() != nil {
		return release
	}
	stop := func() {
		_ = input.Close()
		_ = helper.Wait()
	}
	// The console exists shortly after the process does.
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		ok, _, err := attachConsole.Call(uintptr(helper.Process.Pid))
		if ok != 0 {
			return func() {
				_, _, _ = freeConsole.Call()
				stop()
			}
		}
		if err == windows.ERROR_ACCESS_DENIED { // already has a console
			break
		}
	}
	stop()
	return release
}
