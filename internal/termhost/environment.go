package termhost

import (
	"os"
	"slices"
	"strings"
)

// foreignVariables name the terminal, the multiplexer or the agent session that
// this app was started from. A shell here is in none of them: a program that
// believes them talks to a window it is not in, or takes itself for the child of
// an agent. The list is herdr's.
var foreignVariables = []string{
	"ITERM_SESSION_ID", "ITERM_PROFILE", "LC_TERMINAL", "LC_TERMINAL_VERSION", "TERM_SESSION_ID", "WEZTERM_PANE", "WEZTERM_UNIX_SOCKET",
	"KITTY_WINDOW_ID", "KITTY_PID", "KITTY_LISTEN_ON", "WT_SESSION", "WT_PROFILE_ID", "TMUX", "TMUX_PANE", "STY",
	"ZELLIJ", "ZELLIJ_SESSION_NAME", "ZELLIJ_PANE_ID", "HERDR_ENV", "HERDR_PANE_ID", "HERDR_TAB_ID", "HERDR_WORKSPACE_ID",
	resumeVariable, "CODEX_THREAD_ID", "OMPCODE", "CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_MESSAGING_TOKEN",
}

// ProgramName is what the terminals here call themselves (TERM_PROGRAM), and
// ProgramVersion the app's version.
const ProgramName = "lazygitGo"

var ProgramVersion string

// fishReflow has fish leave its prompt alone as the window changes its size: the
// terminal wraps the lines anew itself, and both doing so doubles the prompt.
const fishReflow = "fish_handle_reflow"

// ForgetForeign has this process, and all that it starts, forget where it was
// started from.
func ForgetForeign() {
	for _, name := range foreignVariables {
		_ = os.Unsetenv(name)
	}
}

// OwnVariables are what a shell here is told of its terminal.
func OwnVariables() []string {
	own := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=" + ProgramName, "TERM_PROGRAM_VERSION=" + ProgramVersion}
	if os.Getenv(fishReflow) == "" {
		own = append(own, fishReflow+"=0")
	}
	return own
}

func foreign(name string) bool {
	return slices.ContainsFunc(foreignVariables, func(one string) bool { return strings.EqualFold(one, name) })
}
