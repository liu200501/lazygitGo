package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// State is what an agent is doing.
type State uint8

const (
	// Unknown is an agent that runs, and nothing more is known of it. It is
	// never guessed at: one that waits must not pass for one that is idle.
	Unknown State = iota
	Working
	Waiting // for the user's answer or permission
	Idle    // at its prompt
)

// conversationID is what the programs name their conversations by. It is typed
// into a shell, so nothing else is taken for one.
var conversationID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// claudeSession is what Claude Code notes of each of its processes. The file is
// its own and may change, so all of it is optional.
type claudeSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Folder    string `json:"cwd"`
}

func claudeFolder() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude")
}

// describeClaude adds which conversation Claude Code notes for itself.
func describeClaude(running *Running, folder string) {
	for _, pid := range [...]int{running.PID, running.child} {
		if pid == 0 || folder == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(folder, "sessions", strconv.Itoa(pid)+".json"))
		var note claudeSession
		if err != nil || json.Unmarshal(data, &note) != nil || note.PID != pid {
			continue
		}
		if conversationID.MatchString(note.SessionID) {
			running.Conversation, running.Folder = note.SessionID, note.Folder
		}
		return
	}
}

// ResumeCommand is the line that takes a conversation up again, "" for an agent
// that has none known here. Without its ID the agent shows a list to pick from.
func ResumeCommand(agent, conversation string) string {
	command := map[string]string{"claude": "claude --resume", "codex": "codex resume"}[agent]
	if command != "" && conversationID.MatchString(conversation) {
		command += " " + conversation
	}
	return command
}
