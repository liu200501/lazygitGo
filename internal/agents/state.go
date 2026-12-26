package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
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

// screenRows is how much of a screen's end is read: a question with its choices.
const screenRows = 24

// spinner is a title that starts with the mark of work under way.
var spinner = regexp.MustCompile(`^[\x{2801}-\x{28FF}\x{25D0}-\x{25D3}] `)

var (
	codexSpinner = regexp.MustCompile(`(?:^| )[\x{2801}-\x{28FF}](?: |$)`)
	codexWorking = regexp.MustCompile(`(?m)^\s*(?:[•◦]\s+)?[^\s›].*\((?:\d+[hm] )*\d+s • [^\n)]* to interrupt\)`)
	// The marks of OpenCode and Pi are those herdr goes by
	// (https://github.com/herdrdev/herdr, distribution/agent-detection).
	openCodeWorks = regexp.MustCompile(`[■⬝]{4,}|(?:esc|ctrl\+c) (?:again )?(?:to )?interrupt`)
	piWorks       = regexp.MustCompile(`(?m)^\s*(?:── )?[\x{2801}-\x{28FF}] working(?:\.\.\.)?(?: ─+)?\s*$|^\s*working\.\.\.\s*$`)
	claudeWorks   = regexp.MustCompile(`(?m)^\s*[⏸⏵].*esc to interrupt`)
)

// ReadScreen tells a state from the title an agent sets and the end of its
// screen. The rules look for what the program itself draws, and for whole
// phrases together, as its output may quote any one of them.
func ReadScreen(agent, title, screen string) State {
	rows := strings.Split(strings.TrimRight(screen, " \t\r\n"), "\n")
	end := strings.ToLower(strings.Join(rows[max(0, len(rows)-screenRows):], "\n"))
	last := end
	if i := len(rows) - 10; i > 0 {
		last = strings.ToLower(strings.Join(rows[i:], "\n"))
	}
	has := func(text string, all ...string) bool {
		for _, part := range all {
			if !strings.Contains(text, part) {
				return false
			}
		}
		return true
	}
	switch agent {
	case "claude":
		choosing := has(last, "esc to cancel") && !has(end, "select model")
		switch {
		case spinner.MatchString(title):
			return Working
		case choosing && (has(last, "enter to select") || has(last, "enter to confirm") || has(last, "tab to amend") || has(end, "do you want to")):
			return Waiting
		case claudeWorks.MatchString(last):
			return Working
		case strings.HasPrefix(title, "\u2733 "):
			return Idle
		}
	case "codex":
		switch {
		case strings.Contains(title, "Action Required"):
			return Waiting
		case codexSpinner.MatchString(title):
			return Working
		case has(last, "press enter to confirm or esc to cancel"), has(last, "enter to submit answer"), has(last, "enter to submit all"):
			return Waiting
		case codexWorking.MatchString(last):
			return Working
		case strings.Contains(last, "\n›") || strings.HasPrefix(last, "›"):
			return Idle
		}
	case "opencode":
		choosing := has(end, "esc dismiss") && (has(end, "enter confirm") || has(end, "enter submit") || has(end, "enter toggle"))
		switch {
		case choosing, has(end, "△ permission required"):
			return Waiting
		case openCodeWorks.MatchString(last):
			return Working
		case strings.TrimSpace(end) != "":
			return Idle
		}
	case "pi":
		// It asks for no permission.
		switch {
		case piWorks.MatchString(last):
			return Working
		case strings.TrimSpace(end) != "":
			return Idle
		}
	}
	return Unknown
}

// claudeSession is what Claude Code notes of each of its processes. The file is
// its own and may change, so all of it is optional.
type claudeSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Folder    string `json:"cwd"`
	Status    string `json:"status"`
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

// describeClaude adds what Claude Code notes of itself.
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
		switch note.Status {
		case "busy":
			running.State = Working
		case "waiting":
			running.State = Waiting
		case "idle":
			running.State = Idle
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
