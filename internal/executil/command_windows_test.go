//go:build windows

package executil

import "testing"

func TestCommandContextDoesNotAllocateConsole(t *testing.T) {
	cmd := CommandContext(t.Context(), "git", "config", "--global", "user.name")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("background command can create a visible console: %+v", cmd.SysProcAttr)
	}
}
