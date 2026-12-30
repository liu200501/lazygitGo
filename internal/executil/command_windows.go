//go:build windows

package executil

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// ConfigureBackgroundCommand keeps a child of the GUI executable from
// allocating and briefly displaying its own console window. Preserve fields
// such as CmdLine, which a Windows shell builder may already have set.
func ConfigureBackgroundCommand(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}
	command.SysProcAttr.HideWindow = true
	command.SysProcAttr.CreationFlags |= createNoWindow
}
