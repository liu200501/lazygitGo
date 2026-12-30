//go:build !windows

package executil

import "os/exec"

func ConfigureBackgroundCommand(*exec.Cmd) {}
