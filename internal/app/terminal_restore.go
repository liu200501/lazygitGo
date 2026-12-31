package app

import (
	"cmp"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// Shells end with the computer, and those that are not kept with the app. The
// tabs, splits, names and folders of a repository's terminals can come back
// even so, with new shells, and the coding agents with their conversation
// (RestoreTerminals). What else ran in them does not.

// agentNote is the agent of a shell as it is saved.
type agentNote struct {
	Agent        string `json:"agent,omitempty"`
	Conversation string `json:"conversation,omitempty"`
	Folder       string `json:"agentFolder,omitempty"`
	// Command is the line by which the agent itself says it is taken up again
	// (termhost.ResumeReport), its words apart by NUL.
	Command string `json:"agentCommand,omitempty"`
}

// talk tells one conversation from others, and is "" where none is known.
func (n agentNote) talk() string {
	if n.Conversation == "" && n.Command == "" {
		return ""
	}
	return n.Agent + " " + cmp.Or(n.Conversation, n.Command)
}

// resume is what is typed into a new shell to go on (typedResume).
func (n agentNote) resume() string {
	if n.Command != "" {
		return "\x00" + n.Command
	}
	return agents.ResumeCommand(n.Agent, n.Conversation)
}

// typedResume writes a line of agentNote.resume for the shell that it is typed
// into. "" is one that this shell cannot be given safely.
func typedResume(resume, shell string) string {
	words, ok := strings.CutPrefix(resume, "\x00")
	if !ok {
		return resume
	}
	quote := posixShellQuote
	shell = strings.ToLower(shell)
	switch shell {
	case "cmd":
		quote = cmdQuote
	case "pwsh", "powershell":
		quote = powershellQuote
	}
	var line []string
	for i, word := range strings.Split(words, "\x00") {
		if strings.ContainsFunc(word, unicode.IsControl) {
			return ""
		}
		plain := word != "" && strings.IndexFunc(word, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+:=", r))
		}) < 0
		if !plain {
			word = quote(word)
			if i == 0 && (shell == "pwsh" || shell == "powershell") {
				word = "& " + word
			}
		}
		line = append(line, word)
	}
	return strings.Join(line, " ")
}

// systemEnding says the computer is shutting down or the user signing out. It
// is a seam for tests.
var systemEnding = systemIsEnding

// restoresTerminals says whether the terminals of this repository come back.
func (a *app) restoresTerminals() bool {
	return terminalBackgroundEnabled && a.settings.RestoreTerminals && !a.term.holder
}

// savedFolder is where a shell is to be opened again.
func savedFolder(session *terminalSessionState) string {
	if session.agent.Folder != "" {
		return session.agent.Folder
	}
	if dir := terminalReportedDir(session); dir != "" {
		return dir
	}
	return session.startDir
}

// replacement is a shell in the place of one that is gone. If its old one runs
// after all, it is connected to that instead.
func (a *app) replacement(saved keptTerminal) terminalSessionState {
	session := terminalSessionState{id: saved.Session, groupID: saved.Group, name: saved.Name, keptRef: saved.Ref, key: saved.Key}
	if info, err := os.Stat(saved.Dir); err == nil && info.IsDir() {
		session.startDir = saved.Dir
	}
	if !a.settings.ResumeAgentsOff && session.startDir != "" {
		if session.resume = saved.agentNote.resume(); session.resume != "" {
			session.agent = saved.agentNote
		}
	}
	return session
}

// exitSettles is how long after a shell ended by itself its terminal stays in
// the file.
const exitSettles = 3 * time.Second

// saveAfterClose saves the terminals without the one just closed. One that ended
// by itself is dropped a moment later only: shells also end because the user
// signs out, and then this app is gone before the moment has passed.
func (a *app) saveAfterClose() {
	if !a.term.exited || !a.restoresTerminals() {
		a.saveKeptTerminals()
		return
	}
	safeAfterFunc(exitSettles, func() {
		a.updateChanged(func() bool {
			a.saveKeptTerminals()
			return false
		})
	})
}
