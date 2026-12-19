//go:build windows

package launch

import (
	"os/exec"
	"syscall"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

func ConfigureDetachedLaunch(command *exec.Cmd) {
	// DETACHED_PROCESS keeps the child off the console. HideWindow would set
	// STARTUPINFO to SW_HIDE, overriding MyGo's first ShowWindow call.
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
	}
}
