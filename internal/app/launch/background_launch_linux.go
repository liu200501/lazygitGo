//go:build linux

package launch

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// commandLine is the command line as the system passed it.
func commandLine() []string {
	data, err := os.ReadFile("/proc/self/cmdline")
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func ConfigureDetachedLaunch(command *exec.Cmd) {
	// A new session removes the child's controlling terminal, so shell job
	// control and later terminal signals do not take down the GUI.
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
