package termhost

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// reportPrompt has PowerShell say with each prompt which folder it is in (OSC
// 7), as zsh is asked to elsewhere. The user's profile has run by then, and the
// prompt it set draws as before: called first, it still sees $? as it was.
const reportPrompt = `$global:__lazygitgoPrompt = $function:prompt; ` +
	`function global:prompt { & $global:__lazygitgoPrompt; ` +
	`$at = $ExecutionContext.SessionState.Path.CurrentFileSystemLocation.ProviderPath; ` +
	`[Console]::Write([char]27 + ']7;' + $at + [char]27 + '\') }`

// MarkShell adds what a shell and all that is started from it are told by. WSL
// takes it over into the distribution, with the ID the host gives the shell.
func MarkShell(environment []string) []string {
	const handed = "WSLENV"
	list := os.Getenv(handed)
	environment = slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
		name, value, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, handed) {
			list = value
			return true
		}
		return strings.EqualFold(name, agents.MarkerVariable)
	})
	names := slices.DeleteFunc(strings.Split(list, ":"), func(name string) bool {
		name, _, _ = strings.Cut(name, "/")
		return name == "" || name == agents.MarkerVariable || name == PaneVariable
	})
	return append(environment, agents.MarkerVariable+"="+rand.Text(), handed+"="+strings.Join(append(names, agents.MarkerVariable, PaneVariable), ":"))
}

// ReportFolder adds to the user's shell what has it report its folder.
func ReportFolder(command, environment []string) ([]string, []string) {
	if len(command) != 1 {
		return command, environment
	}
	switch strings.ToLower(strings.TrimSuffix(filepath.Base(command[0]), filepath.Ext(command[0]))) {
	case "pwsh", "powershell":
		return []string{command[0], "-NoExit", "-Command", reportPrompt}, environment
	case "cmd":
		prompt := "$P$G"
		environment = slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
			name, value, _ := strings.Cut(entry, "=")
			if !strings.EqualFold(name, "PROMPT") {
				return false
			}
			prompt = value
			return true
		})
		return command, append(environment, `PROMPT=$E]7;$P$E\`+prompt)
	case "bash", "zsh", "fish":
		if strings.EqualFold(filepath.Base(filepath.Dir(command[0])), "system32") {
			// That of WSL, which has its own ways.
			return command, environment
		}
		// Those of Git and MSYS2 find their programs as a login shell, which
		// goes to the home folder unless told not to.
		const report = `printf '\033]7;%s\033\\' "$(pwd -W)"`
		environment = slices.Clone(environment)
		prompt := report
		for i, entry := range environment {
			if before, ok := strings.CutPrefix(entry, "PROMPT_COMMAND="); ok && before != "" {
				prompt = report + "; " + before
				environment = slices.Delete(environment, i, i+1)
				break
			}
		}
		return []string{command[0], "-l", "-i"}, append(environment, "CHERE_INVOKING=1", "PROMPT_COMMAND="+prompt)
	}
	return command, environment
}

// ShellCommand is a shell the user chose, for one that is not kept.
func ShellCommand(shell, environment []string) (command, extra []string) {
	return ReportFolder(shell, MarkShell(environment))
}

// ReportingShell is the user's shell with what has it report its folder, for a
// shell that is not kept.
func ReportingShell(environment []string) (command, extra []string) {
	shell, err := defaultShell()
	if err != nil {
		return nil, nil
	}
	return ReportFolder(shell, MarkShell(environment))
}
