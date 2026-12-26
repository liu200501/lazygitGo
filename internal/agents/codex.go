package agents

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// codexNote is the first line of a conversation's file.
type codexNote struct {
	Payload struct {
		ID        string    `json:"id"`
		Timestamp time.Time `json:"timestamp"`
		Folder    string    `json:"cwd"`
		Source    any       `json:"source"`
	} `json:"payload"`
}

// maxCodexNote bounds a first line, which has the agent's instructions in it.
const maxCodexNote = 1 << 20

// codexNotes are the files read so far: a first line does not change.
var codexNotes struct {
	sync.Mutex
	read map[string]codexNote
}

func codexFolder() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

func readCodexNote(file string) (codexNote, bool) {
	codexNotes.Lock()
	defer codexNotes.Unlock()
	if note, ok := codexNotes.read[file]; ok {
		return note, true
	}
	in, err := os.Open(file)
	if err != nil {
		return codexNote{}, false
	}
	defer in.Close()
	line, err := bufio.NewReader(io.LimitReader(in, maxCodexNote)).ReadBytes('\n')
	var note codexNote
	if err != nil || json.Unmarshal(line, &note) != nil {
		return codexNote{}, false
	}
	if codexNotes.read == nil || len(codexNotes.read) > 2000 {
		codexNotes.read = map[string]codexNote{}
	}
	codexNotes.read[file] = note
	return note, true
}

// codexConversation is the conversation of the Codex that started at that time
// in dir, "" unless there is one it must be. alone says no other Codex runs in
// the folder: then the newest is its own, and an earlier one was left with /new.
func codexConversation(home, dir string, started time.Time, alone bool, now time.Time) string {
	if home == "" || dir == "" || started.IsZero() {
		return ""
	}
	var newest codexNote
	count := 0
	// Files are kept by the day the conversation began, in local time.
	for day, n := now, 0; n < 8 && !day.Before(started.AddDate(0, 0, -1)); day, n = day.AddDate(0, 0, -1), n+1 {
		files, _ := filepath.Glob(filepath.Join(home, "sessions", day.Format("2006"), day.Format("01"), day.Format("02"), "rollout-*.jsonl"))
		for _, file := range files {
			if info, err := os.Stat(file); err != nil || info.ModTime().Before(started) {
				continue
			}
			note, ok := readCodexNote(file)
			// Conversations of the desktop app and of editors are others'.
			if !ok || note.Payload.Source != "cli" || note.Payload.Timestamp.Before(started.Add(-2*time.Second)) || !sameFolder(note.Payload.Folder, dir) {
				continue
			}
			count++
			if note.Payload.Timestamp.After(newest.Payload.Timestamp) {
				newest = note
			}
		}
	}
	if count == 0 || count > 1 && !alone || !conversationID.MatchString(newest.Payload.ID) {
		return ""
	}
	return newest.Payload.ID
}

func sameFolder(a, b string) bool {
	a, b = filepath.Clean(strings.TrimPrefix(a, `\\?\`)), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// DescribeCodex adds the conversations of the Codex agents found. folders are
// where their shells are, as far as is known. It reads files.
func DescribeCodex(found map[int]Running, folders map[int]string) {
	count := map[string]int{}
	for shell, running := range found {
		if running.ID == "codex" {
			count[filepath.Clean(folders[shell])]++
		}
	}
	for shell, running := range found {
		if running.ID != "codex" || folders[shell] == "" {
			continue
		}
		started, ok := startTime(running.PID)
		if !ok {
			continue
		}
		folder := folders[shell]
		if id := codexConversation(codexFolder(), folder, started, count[filepath.Clean(folder)] == 1, time.Now()); id != "" {
			running.Conversation, running.Folder = id, folder
			found[shell] = running
		}
	}
}
