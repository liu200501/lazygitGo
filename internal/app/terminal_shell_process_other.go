//go:build !darwin

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// localTerminalShellCandidates lists this process's children that lead their
// own process group and own a terminal: the shells of the pty terminals.
func localTerminalShellCandidates() []int {
	if runtime.GOOS == "windows" {
		return windowsShellCandidates(os.Getpid(), agents.Processes())
	}
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,pgid=,tty=").Output()
	if err != nil {
		return nil
	}
	self := os.Getpid()
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		pgid, err3 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || err3 != nil || ppid != self || pgid != pid {
			continue
		}
		if tty := fields[3]; tty == "?" || tty == "??" || tty == "-" {
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

// localTerminalProcessName is the program name of pid, without a login
// shell's leading "-", or "" once the process is gone.
func localTerminalProcessName(pid int) string {
	name := ""
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm"); err == nil {
			name = string(data)
		}
	}
	if name == "" {
		out, err := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			return ""
		}
		name = string(out)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return strings.TrimPrefix(filepath.Base(name), "-")
}
