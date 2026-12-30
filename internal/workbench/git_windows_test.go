//go:build windows

package workbench

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestGitCommandDoesNotAllocateConsole(t *testing.T) {
	cmd := (Git{}).command(t.Context(), t.TempDir(), "status")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("Workbench Git command can create a visible console: %+v", cmd.SysProcAttr)
	}
}
