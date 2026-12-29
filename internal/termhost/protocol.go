// Package termhost keeps shells running in a process of their own, so that they
// outlive the window that shows them. The host owns each shell's
// pseudo-terminal and an emulator that follows it; a window connects over a
// Unix socket in the user's data directory, is given what the emulator shows,
// and from then on the shell's own output.
package termhost

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// protocolVersion is part of a socket's name: a window only opens shells in a
// host that speaks as it does. Attaching to an older host's shells needs the
// messages below to keep their meaning, so change them only by adding.
const protocolVersion = 1

// Kinds of message. The first of each side is a hello: a request, then a reply.
const (
	msgHello  byte = 'H' // both ways, JSON
	msgInput  byte = 'i' // to the host: what is typed
	msgSize   byte = 'r' // to the host: the size the view fits; to the window: the size from here on
	msgClear  byte = 'c' // to the host: clear the screen
	msgBusy   byte = 'b' // to the host: does the shell run something; to the window: 0 or 1
	msgOutput byte = 'o' // to the window: output
	msgExit   byte = 'x' // to the window: the exit code, and the end
	msgTaken  byte = 't' // to the window: another one shows the shell now, and the end
)

// maxMessage bounds what a side accepts; output is cut into outputChunk.
const (
	maxMessage  = 4 << 20
	outputChunk = 64 << 10
)

// Operations of a request.
const (
	opOpen   = "open"
	opAttach = "attach"
	opList   = "list"
	opKill   = "kill"
	opStop   = "stop"
	opRead   = "read"
	opInput  = "input"
	opName   = "name"
	opPin    = "pin"
)

type request struct {
	Op      string   `json:"op"`
	ID      string   `json:"id,omitempty"`
	Root    string   `json:"root,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Command []string `json:"command,omitempty"`
	Env     []string `json:"env,omitempty"`
	// Login runs the program as the user's login shell.
	Login bool `json:"login,omitempty"`
	// Quick lists the shells without what they show, which takes a while to
	// read, but for those in Screens. An older host always tells it.
	Quick   bool     `json:"quick,omitempty"`
	Screens []string `json:"screens,omitempty"`
	// Lines is how many of the last lines to read, 0 for the screen as it is.
	Lines int `json:"lines,omitempty"`
	// Past is the shell whose saved text the new one begins with (Store.After).
	Past string `json:"past,omitempty"`
	// ANSI keeps the colors in what is read.
	ANSI bool `json:"ansi,omitempty"`
	// Input is what to type.
	Input *Input `json:"input,omitempty"`
	// Name is what the agent of process PID is called.
	Name string `json:"name,omitempty"`
	PID  int    `json:"pid,omitempty"`
	// Parent is the shell whose agent started that one.
	Parent string `json:"parent,omitempty"`
}

type reply struct {
	Error string `json:"error,omitempty"`
	Gone  bool   `json:"gone,omitempty"`
	ID    string `json:"id,omitempty"`
	// Marks says the shell marks its prompts (terminal.Options.ShellIntegration).
	Marks bool `json:"marks,omitempty"`
	// Tells says the host tells a window that another one took its shell.
	Tells    bool   `json:"tells,omitempty"`
	Sessions []Info `json:"sessions,omitempty"`
	Text     string `json:"text,omitempty"`
	// Cut says there was more text than asked for.
	Cut bool `json:"cut,omitempty"`
}

// Info describes a shell a host keeps.
type Info struct {
	Ref
	// Root is the repository the shell was opened for, Dir where it started.
	Root    string    `json:"root"`
	Dir     string    `json:"dir"`
	Title   string    `json:"title,omitempty"`
	Started time.Time `json:"started"`
	// PID is the shell's process, 0 before it starts.
	PID int `json:"pid,omitempty"`
	// Progress is what the program in it reports (see Progress).
	Progress string `json:"progress,omitempty"`
	// Screen is the text the shell shows, for telling what an agent in it does.
	// It is there when it was asked for (Store.Screens).
	Screen string `json:"screen,omitempty"`
	// Folder is where the shell says it is, there with Screen.
	Folder string `json:"folder,omitempty"`
	// Silent says the host could not tell the screen in time.
	Silent bool `json:"silent,omitempty"`
	// Programs are what programs in it report of their work (OSC 7501).
	Programs []ProgramReport `json:"programs,omitempty"`
	// Resumes are how programs in it are taken up again (OSC 7577).
	Resumes []ResumeReport `json:"resumes,omitempty"`
	// Titles counts how often its title was set, also to what it was.
	Titles uint64 `json:"titles,omitempty"`
	// Unread is for a window to note that it could not get the screen.
	Unread bool `json:"-"`
	// Name is what the agent of process NamePID was called by a command.
	Name    string `json:"name,omitempty"`
	NamePID int    `json:"namePid,omitempty"`
	// Parent is the ID of the shell from which that agent was started, "" for
	// one that the user did.
	Parent string `json:"parent,omitempty"`
	// PinnedPID is the agent that the user keeps at the top of the lists.
	PinnedPID int `json:"pinnedPid,omitempty"`
}

// ProgramReport is a terminal.ProgramStatus.
type ProgramReport struct {
	ID      string `json:"id,omitempty"`
	State   int    `json:"state"`
	Kind    string `json:"kind,omitempty"`
	App     string `json:"app,omitempty"`
	Title   string `json:"title,omitempty"`
	Message string `json:"message,omitempty"`
}

// Ref names a shell: the socket of its host, and its ID there.
type Ref struct {
	Host string `json:"host"`
	ID   string `json:"id"`
}

// ErrGone is returned for a shell that has ended, or whose host has.
var ErrGone = errors.New("the terminal is no longer running")

type size struct{ cols, rows, cellW, cellH int }

func (s size) encode() []byte {
	var b [16]byte
	for i, v := range [...]int{s.cols, s.rows, s.cellW, s.cellH} {
		binary.BigEndian.PutUint32(b[i*4:], uint32(max(v, 0)))
	}
	return b[:]
}

func decodeSize(b []byte) (size, bool) {
	if len(b) != 16 {
		return size{}, false
	}
	at := func(i int) int { return int(min(binary.BigEndian.Uint32(b[i*4:]), 1<<15)) }
	s := size{at(0), at(1), at(2), at(3)}
	return s, s.cols > 0 && s.rows > 0
}

func writeMessage(w io.Writer, kind byte, body []byte) error {
	_, err := w.Write(messageOf(kind, body))
	return err
}

func messageOf(kind byte, body []byte) []byte {
	message := make([]byte, 5, 5+len(body))
	message[0] = kind
	binary.BigEndian.PutUint32(message[1:], uint32(len(body)))
	return append(message, body...)
}

func readMessage(r io.Reader) (byte, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n > maxMessage {
		return 0, nil, fmt.Errorf("a message of %d bytes is too long", n)
	}
	body := make([]byte, n)
	_, err := io.ReadFull(r, body)
	return head[0], body, err
}

func writeJSON(w io.Writer, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeMessage(w, msgHello, body)
}

func readJSON(r io.Reader, value any) error {
	kind, body, err := readMessage(r)
	if err != nil {
		return err
	}
	if kind != msgHello {
		return fmt.Errorf("unexpected message %q", kind)
	}
	return json.Unmarshal(body, value)
}
