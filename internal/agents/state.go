package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// openCodeID is what OpenCode names its conversations by.
var openCodeID = regexp.MustCompile(`^ses_[0-9A-Za-z]{1,64}$`)

// StartCommand is the program of an agent, "" for one that is not known.
func StartCommand(agent string) string {
	if agent == "claude" || agent == "codex" {
		return agent
	}
	return ResumeCommand(agent, "")
}

// KindIDs are the agents that are known.
func KindIDs() []string {
	ids := make([]string, len(kinds))
	for i, kind := range kinds {
		ids[i] = kind.ID
	}
	return ids
}

// Kinds are the agents that are known, with their names, the most common first.
func Kinds() []Kind {
	list := make([]Kind, 0, len(kinds))
	first := []string{"claude", "codex", "opencode", "gemini", "copilot", "cursor", "pi"}
	for _, id := range first {
		for _, kind := range kinds {
			if kind.ID == id {
				list = append(list, kind.Kind)
			}
		}
	}
	for _, kind := range kinds {
		if !slices.Contains(first, kind.ID) {
			list = append(list, kind.Kind)
		}
	}
	return list
}

// ResumeCommand is the line that takes a conversation up again. Without its ID
// Claude Code and Codex show a list to pick from, and the others start anew. It
// is "" for a program that only the user counts as an agent.
func ResumeCommand(agent, conversation string) string {
	valid := conversationID.MatchString(conversation)
	switch agent {
	case "claude":
		if !valid {
			return "claude --resume"
		}
		return "claude --resume " + conversation
	case "codex":
		if !valid {
			return "codex resume"
		}
		return "codex resume " + conversation
	case "grok":
		if valid {
			return "grok --resume " + conversation
		}
	case "pi":
		if valid {
			return "pi --session " + conversation
		}
	case "opencode":
		if openCodeID.MatchString(conversation) {
			return "opencode --session " + conversation
		}
	case "cursor":
		if reportedID.MatchString(conversation) {
			return "cursor-agent --resume " + conversation
		}
		return "cursor-agent" // "cursor" is the editor
	case "letta":
		if agent, ok := strings.CutPrefix(conversation, "default:"); ok && reportedID.MatchString(agent) {
			return "letta --conversation default --agent " + agent
		}
		if reportedID.MatchString(conversation) {
			return "letta --conversation " + conversation
		}
	case "copilot", "omp":
		if reportedID.MatchString(conversation) {
			return agent + " --resume=" + conversation
		}
	case "devin", "droid", "hermes", "qodercli", "qwen":
		if reportedID.MatchString(conversation) {
			return agent + " --resume " + conversation
		}
	case "kimi", "kilo":
		if reportedID.MatchString(conversation) {
			return agent + " --session " + conversation
		}
	case "mastracode":
		if reportedID.MatchString(conversation) {
			return "mastracode --thread " + conversation
		}
	case "agy":
		if reportedID.MatchString(conversation) {
			return "agy --conversation " + conversation
		}
	case "kiro":
		return "kiro-cli"
	}
	for _, kind := range kinds {
		if kind.ID == agent {
			return kind.names[0]
		}
	}
	return ""
}
