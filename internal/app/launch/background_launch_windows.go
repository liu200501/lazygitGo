//go:build windows

package launch

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

// commandLine is the command line as the system passed it.
func commandLine() []string {
	arguments, err := windows.DecomposeCommandLine(windows.UTF16PtrToString(windows.GetCommandLine()))
	if err != nil {
		return nil
	}
	return arguments
}

func ConfigureDetachedLaunch(command *exec.Cmd) {
	// DETACHED_PROCESS keeps the child off the console. HideWindow would set
	// STARTUPINFO to SW_HIDE, overriding MyGo's first ShowWindow call.
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
	}
}

// checkSystem finds nothing: Windows has all that a window needs.
func checkSystem() error { return nil }
