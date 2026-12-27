package app

import (
	"os"
	"time"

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
}

// systemEnding says the computer is shutting down or the user signing out. It
// is a seam for tests.
var systemEnding = systemIsEnding

// restoresTerminals says whether the terminals of this repository come back.
func (a *app) restoresTerminals() bool {
	return a.settings.RestoreTerminals && !a.term.holder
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
		if session.resume = agents.ResumeCommand(saved.Agent, saved.Conversation); session.resume != "" {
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
