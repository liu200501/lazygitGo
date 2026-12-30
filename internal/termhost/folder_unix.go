//go:build !windows

package termhost

import (
	"path/filepath"
	"runtime"
	"slices"
)

// ReportFolder changes nothing: markPrompts has zsh report its folder, and fish
// does by itself.
func ReportFolder(command, environment []string) ([]string, []string) { return command, environment }

// MarkShell changes nothing: here the shells are told by their processes.
func MarkShell(environment []string) []string { return environment }

// ShellCommand is a shell the user chose, for one that is not kept. On macOS
// terminals open login shells, which set the PATH up.
func ShellCommand(shell, environment []string) (command, extra []string) {
	if runtime.GOOS == "darwin" && len(shell) == 1 && slices.Contains([]string{"bash", "zsh", "fish"}, filepath.Base(shell[0])) {
		return []string{shell[0], "-l"}, environment
	}
	return shell, environment
}

// ReportingShell is empty: the terminal plugin starts these shells as they are.
func ReportingShell([]string) (command, extra []string) { return nil, nil }
