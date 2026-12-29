package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// How an agent is told to take a conversation up again is as in herdr
// (https://github.com/herdrdev/herdr, src/agent_resume.rs, Apache License 2.0).
// There a plugin in each agent tells which conversation it has. Here that is
// read from what the agents keep themselves, and nothing is put into them.

// DescribeConversations adds the conversations of the agents found, but for
// Claude Code's. folders are where their shells are, as far as is known. It
// reads files.
func DescribeConversations(found map[int]Running, folders map[int]string) {
	type place struct{ agent, folder string }
	until := time.Now().Add(filesWait)
	count := map[place]int{}
	for shell, running := range found {
		count[place{running.ID, filepath.Clean(folders[shell])}]++
	}
	for shell, running := range found {
		folder := folders[shell]
		if folder == "" || running.Away {
			continue
		}
		var find func(started time.Time, alone bool) string
		switch running.ID {
		case "codex":
			find = func(started time.Time, alone bool) string {
				return codexConversation(codexFolder(), folder, started, alone, time.Now())
			}
		case "pi":
			find = func(started time.Time, alone bool) string {
				return piConversation(piSessions(folder), folder, started, alone)
			}
		case "opencode":
			find = func(started time.Time, alone bool) string {
				return openCodeConversation(running.program(), folder, started, alone)
			}
		case "grok":
			find = func(started time.Time, alone bool) string {
				return grokConversation(homeFolder("GROK_HOME", ".grok"), []int{running.PID, running.child}, folder, started, alone)
			}
		default:
			continue
		}
		started, ok := startTime(running.PID)
		if !ok {
			continue
		}
		alone := count[place{running.ID, filepath.Clean(folder)}] == 1
		// The folder may be on a server that is gone.
		key := conversationKey{Held{running.PID, running.Birth}, folder, alone}
		if id, _ := conversations.do(key, max(time.Until(until), 0), func() string { return find(started, alone) }); id != "" {
			running.Conversation, running.Folder = id, folder
			found[shell] = running
		}
	}
}

type conversationKey struct {
	agent  Held
	folder string
	alone  bool
}

var conversations patient[conversationKey, string]

// homeFolder is an agent's folder: what the variable says, or one of the home.
func homeFolder(variable string, parts ...string) string {
	if dir := os.Getenv(variable); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(append([]string{home}, parts...)...)
}

// grokConversation is what Grok notes of the conversations that are open. The
// last one opened is on show.
func grokConversation(home string, pids []int, dir string, started time.Time, alone bool) string {
	data, err := os.ReadFile(filepath.Join(home, "active_sessions.json"))
	var open []struct {
		ID     string    `json:"session_id"`
		PID    int       `json:"pid"`
		Folder string    `json:"cwd"`
		Opened time.Time `json:"opened_at"`
	}
	if home == "" || err != nil || json.Unmarshal(data, &open) != nil {
		return ""
	}
	last := func(own func(i int) bool) string {
		best := -1
		for i, session := range open {
			if session.Opened.Before(started.Add(-2*time.Second)) || !conversationID.MatchString(session.ID) || !sameFolder(session.Folder, dir) || !own(i) {
				continue
			}
			if best < 0 || session.Opened.After(open[best].Opened) {
				best = i
			}
		}
		if best < 0 {
			return ""
		}
		return open[best].ID
	}
	if id := last(func(i int) bool { return open[i].PID != 0 && slices.Contains(pids, open[i].PID) }); id != "" || !alone {
		return id
	}
	// Another process of Grok's may have it.
	return last(func(int) bool { return true })
}

// piSessions is where Pi keeps the conversations of a folder.
func piSessions(dir string) string {
	if sessions := os.Getenv("PI_CODING_AGENT_SESSION_DIR"); sessions != "" {
		return sessions
	}
	agent := homeFolder("PI_CODING_AGENT_DIR", ".pi", "agent")
	if agent == "" {
		return ""
	}
	name := strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(strings.TrimLeft(dir, `/\`))
	return filepath.Join(agent, "sessions", "--"+name+"--")
}

// piConversation is the conversation of the Pi that started at that time in dir,
// "" unless there is one it must be. The one written last is on show. Where more
// than one Pi runs in the folder, it is the one that began with the process.
func piConversation(sessions, dir string, started time.Time, alone bool) string {
	if sessions == "" {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(globLiteral(sessions), "*.jsonl"))
	var id string
	var written time.Time
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil || info.ModTime().Before(started) || !info.ModTime().After(written) {
			continue
		}
		note, ok := readPiNote(file)
		if !ok || note.Type != "session" || !conversationID.MatchString(note.ID) || !sameFolder(note.Folder, dir) {
			continue
		}
		if since := note.Timestamp.Sub(started); !alone && (since < 0 || since > 5*time.Second) {
			continue
		}
		if !alone && id != "" {
			return ""
		}
		id = note.ID
		if alone {
			written = info.ModTime()
		}
	}
	return id
}

// piNote is the first line of a conversation's file.
type piNote struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Folder    string    `json:"cwd"`
}

func readPiNote(file string) (note piNote, ok bool) {
	in, err := os.Open(file)
	if err != nil {
		return note, false
	}
	defer in.Close()
	line, err := bufio.NewReader(io.LimitReader(in, 1<<16)).ReadBytes('\n')
	return note, err == nil && json.Unmarshal(line, &note) == nil
}

// globLiteral has filepath.Glob take a folder's name as it is.
func globLiteral(dir string) string {
	if os.PathSeparator == '\\' {
		return dir // no escape there; Pi's own names have none of the signs
	}
	return regexp.MustCompile(`[*?\[\\]`).ReplaceAllString(dir, `\$0`)
}

// openCodeSession is a conversation as OpenCode lists it, without those its
// agents had among themselves.
type openCodeSession struct {
	ID      string `json:"id"`
	Folder  string `json:"directory"`
	Updated int64  `json:"updated"` // milliseconds
}

// openCodeEvery is how often OpenCode is asked at most: it keeps a database,
// which only itself can be asked about, and takes a second to answer.
const openCodeEvery = 30 * time.Second

// openCodeLists are the conversations by folder, as last told.
var openCodeLists struct {
	sync.Mutex
	of map[string]*openCodeList
}

type openCodeList struct {
	asking   bool
	asked    time.Time
	stamp    time.Time // of the database, once it had answered
	sessions []openCodeSession
}

// listOpenCode asks OpenCode for the conversations of a folder. It is a seam
// for tests.
var listOpenCode = func(program, dir string) ([]openCodeSession, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := executil.CommandContext(ctx, program, "session", "list", "--format", "json", "--max-count", "20")
	command.Dir = dir
	out, err := command.Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return nil, err
	}
	var sessions []openCodeSession
	return sessions, json.Unmarshal(out, &sessions)
}

// program is how to run the agent once more. An app started from the desktop may
// not have the folder in its PATH that the agent was found in by the shell, and
// then the file that runs is taken.
func (r Running) program() string {
	if _, err := exec.LookPath(r.ID); err == nil {
		return r.ID
	}
	for _, pid := range []int{r.child, r.PID} {
		if file := programFile(pid); filepath.IsAbs(file) && !runsScripts(programName(file)) {
			return file
		}
	}
	return r.ID
}

// openCodeStamp is when OpenCode's database was last written.
func openCodeStamp() (last time.Time) {
	data := homeFolder("XDG_DATA_HOME", ".local", "share")
	entries, _ := os.ReadDir(filepath.Join(data, "opencode"))
	for _, entry := range entries {
		if name := entry.Name(); !strings.HasPrefix(name, "opencode") || !strings.HasSuffix(name, ".db") && !strings.HasSuffix(name, ".db-wal") {
			continue
		}
		if info, err := entry.Info(); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last
}

// openCodeConversation is the conversation the OpenCode that started at that
// time in dir was last at. It answers from what was told before, and has more
// told for the next time.
func openCodeConversation(program, dir string, started time.Time, alone bool) string {
	if !alone {
		// Nothing says which of them has which.
		return ""
	}
	openCodeLists.Lock()
	defer openCodeLists.Unlock()
	list := openCodeLists.of[dir]
	if list == nil {
		if openCodeLists.of == nil {
			openCodeLists.of = map[string]*openCodeList{}
		}
		list = &openCodeList{}
		openCodeLists.of[dir] = list
	}
	if stamp := openCodeStamp(); !list.asking && time.Since(list.asked) >= openCodeEvery && stamp.After(list.stamp) {
		list.asking, list.asked = true, time.Now()
		go func() {
			defer safego.Recover()
			sessions, err := listOpenCode(program, dir)
			openCodeLists.Lock()
			defer openCodeLists.Unlock()
			list.asking = false
			if err == nil {
				// Asking writes to it too.
				list.sessions, list.stamp = sessions, openCodeStamp()
			}
		}()
	}
	var last openCodeSession
	for _, session := range list.sessions {
		if session.Updated > last.Updated && session.Updated >= started.UnixMilli() && openCodeID.MatchString(session.ID) && sameFolder(session.Folder, dir) {
			last = session
		}
	}
	return last.ID
}
