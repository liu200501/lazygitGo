package termhost

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/egoist/mygo/plugins/terminal"
)

var (
	// helloWait is how long a new connection may take to say what it wants.
	helloWait = 5 * time.Second
	// clientWait is how long a window may leave output unread before it is
	// given up, so that a stuck window does not stop the shell for good.
	clientWait = 15 * time.Second
	// viewWait is how long a new shell waits to be told its size.
	viewWait = 500 * time.Millisecond
)

// pseudoTerminal is a program and the terminal it runs in. Read returns an
// error once the program has ended and its output was read.
type pseudoTerminal interface {
	io.ReadWriter
	Resize(size) error
	// Clear has the console follow a clear of the screen.
	Clear()
	// Busy reports whether the program has started another.
	Busy() bool
	PID() int
	// Stop ends the program and what else has the terminal.
	Stop()
	// ExitCode is the program's, once Read has returned an error.
	ExitCode() int
}

// stopping counts the shells being ended, which the host stays for.
var stopping atomic.Int32

type launch struct {
	command []string
	dir     string
	env     []string
	login   bool
	size    size
}

type host struct {
	start func(launch) (pseudoTerminal, error)
	// dir is the store's folder.
	dir string

	mu       sync.Mutex
	sessions map[string]*session
	open     int       // connections being served
	stopped  bool      // it was told to end, and takes no more shells
	quiet    time.Time // since when there is no shell; that a window asks for the list is no use of it
}

// serve answers windows on l until it has kept no shell for idle.
func serve(l net.Listener, idle time.Duration, start func(launch) (pseudoTerminal, error)) error {
	h := &host{start: start, sessions: map[string]*session{}, quiet: time.Now(), dir: filepath.Dir(l.Addr().String())}
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer safego.Recover()
		tick := time.NewTicker(historyEvery)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				h.saveHistories()
			}
		}
	}()
	go func() {
		tick := time.NewTicker(min(max(idle/4, time.Millisecond), 250*time.Millisecond))
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			h.mu.Lock()
			over := len(h.sessions) == 0 && stopping.Load() == 0 && (h.stopped || h.open == 0 && time.Since(h.quiet) >= idle)
			h.mu.Unlock()
			if over {
				l.Close()
				return
			}
		}
	}()
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			// One connection that failed is no reason to end the shells.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		h.mu.Lock()
		h.open++
		h.mu.Unlock()
		go func() {
			defer safego.Recover()
			defer func() {
				conn.Close()
				h.mu.Lock()
				h.open--
				h.mu.Unlock()
			}()
			h.handle(conn)
		}()
	}
}

func (h *host) find(id string) *session {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessions[id]
}

// stop ends every shell, and has serve end once they are gone.
func (h *host) stop() {
	h.mu.Lock()
	h.stopped = true
	sessions := slices.Collect(maps.Values(h.sessions))
	h.mu.Unlock()
	for _, s := range sessions {
		s.stop()
	}
}

func (h *host) handle(conn net.Conn) {
	conn.SetDeadline(time.Now().Add(helloWait))
	var ask request
	if readJSON(conn, &ask) != nil {
		return
	}
	switch ask.Op {
	case opList:
		h.mu.Lock()
		sessions := make([]*session, 0, len(h.sessions))
		for _, s := range h.sessions {
			sessions = append(sessions, s)
		}
		h.mu.Unlock()
		answer := reply{Sessions: []Info{}}
		for _, s := range sessions {
			info := s.info
			// Without the locks that a flood of output holds.
			info.PID = int(s.pid.Load())
			if title := s.title.Load(); title != nil {
				info.Title = *title
			}
			if progress := s.progress.Load(); progress != nil {
				info.Progress = *progress
			}
			if name := s.name.Load(); name != nil {
				info.Name, info.NamePID = name.Name, name.NamePID
			}
			if !ask.Quick || slices.Contains(ask.Screens, info.ID) {
				info.Screen, info.Folder = s.term.ScreenText(), s.term.Dir()
			}
			answer.Sessions = append(answer.Sessions, info)
		}
		slices.SortFunc(answer.Sessions, func(a, b Info) int { return a.Started.Compare(b.Started) })
		_ = writeJSON(conn, answer)
	case opKill:
		s := h.find(ask.ID)
		if s == nil {
			_ = writeJSON(conn, reply{Gone: true})
			return
		}
		s.stop()
		_ = writeJSON(conn, reply{ID: ask.ID})
	case opRead, opInput, opName:
		s := h.find(ask.ID)
		if s == nil {
			_ = writeJSON(conn, reply{Gone: true})
			return
		}
		answer := reply{ID: ask.ID}
		switch ask.Op {
		case opRead:
			answer.Text, answer.Cut = s.read(ask.Lines, ask.ANSI)
		case opName:
			s.name.Store(&Info{Name: ask.Name, NamePID: ask.PID})
		case opInput:
			if ask.Input != nil {
				conn.SetDeadline(time.Now().Add(helloWait + ask.Input.Wait))
				if err := s.typeIn(*ask.Input); err != nil {
					answer.Error = err.Error()
				}
			}
		}
		_ = writeJSON(conn, answer)
	case opStop:
		h.stop()
		_ = writeJSON(conn, reply{})
	case opOpen, opAttach:
		var s *session
		var err error
		if ask.Op == opOpen {
			s, err = h.newSession(ask)
		} else if s = h.find(ask.ID); s == nil {
			_ = writeJSON(conn, reply{Gone: true})
			return
		}
		if err != nil {
			_ = writeJSON(conn, reply{Error: err.Error()})
			return
		}
		if writeJSON(conn, reply{ID: s.info.ID, Marks: s.marks}) != nil {
			return
		}
		conn.SetDeadline(time.Time{})
		if s.attach(conn) {
			s.follow(conn)
		}
	default:
		_ = writeJSON(conn, reply{Error: "unknown request " + ask.Op})
	}
}

// session is one shell. mu orders its output, its size and who is watching:
// what holds it may write to the window, which clientWait bounds.
type session struct {
	host *host
	info Info
	term *terminal.Terminal
	mute *answers
	// marks says the shell marks its prompts, and tidy removes what that took.
	marks bool
	tidy  func()
	input inputQueue
	// title, progress and pid are for a list, which waits for no shell.
	title, progress atomic.Pointer[string]
	pid             atomic.Int64
	name            atomic.Pointer[Info]
	// fresh says it showed something since it was last saved, and past is the
	// text to begin with.
	fresh atomic.Bool
	past  []byte

	mu       sync.Mutex
	launch   *launch // until the shell starts
	timer    *time.Timer
	pty      pseudoTerminal
	window   net.Conn
	size     size
	left     leftSizes
	resizing *time.Timer // to a size that waits (resize)
	winInput winInput
	over     bool
}

// sizeRest is how long a size stays before one the shell had just before it may
// come back.
const sizeRest = 100 * time.Millisecond

// leftSizes is when the shell's window last had the sizes it had of late, in
// columns and rows.
type leftSizes map[[2]int]time.Time

// wait is how long the shell is to keep the size it has before it gets to.
func (l leftSizes) wait(to size, now time.Time) time.Duration {
	for size, left := range l {
		if now.Sub(left) >= sizeRest {
			delete(l, size)
		}
	}
	if left, ok := l[[2]int{to.cols, to.rows}]; ok {
		return sizeRest - now.Sub(left)
	}
	return 0
}

// resize gives the shell the size its window asks for; mu is held. A new size
// clears zsh's prompt, for zsh to draw it anew, which it does not when it finds
// the size it knows. One that comes right back waits for it to see the other.
func (s *session) resize(to size) {
	if s.resizing != nil {
		s.resizing.Stop()
		s.resizing = nil
	}
	if to == s.size || s.over {
		return
	}
	if s.pty != nil && (to.cols != s.size.cols || to.rows != s.size.rows) {
		now := time.Now()
		if wait := s.left.wait(to, now); wait > 0 {
			var timer *time.Timer
			timer = time.AfterFunc(wait, func() {
				defer safego.Recover()
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.resizing == timer {
					s.resize(to)
				}
			})
			s.resizing = timer
			return
		}
		if s.left == nil {
			s.left = leftSizes{}
		}
		s.left[[2]int{s.size.cols, s.size.rows}] = now
	}
	// The window lays out what follows at the new size.
	s.size = to
	s.tell(msgSize, to.encode())
	s.term.ResizePixels(to.cols, to.rows, to.cellW, to.cellH)
	if s.pty != nil {
		_ = s.pty.Resize(to)
	}
}

// answers is the emulator's connection. It has nothing to read, as output is
// fed to it, and what it writes are its answers to programs' questions. A
// window that watches answers them itself.
type answers struct {
	s      *session
	closed chan struct{}
	once   sync.Once
}

func (a *answers) Read([]byte) (int, error) { <-a.closed; return 0, io.EOF }
func (a *answers) Close() error             { a.once.Do(func() { close(a.closed) }); return nil }
func (a *answers) Write(p []byte) (int, error) {
	a.s.mu.Lock()
	watched := a.s.window != nil
	a.s.mu.Unlock()
	if !watched {
		a.s.input.push(p)
	}
	return len(p), nil
}

func (h *host) newSession(ask request) (*session, error) {
	if len(ask.Command) == 0 {
		return nil, errors.New("no program to run")
	}
	var id [8]byte
	_, _ = rand.Read(id[:])
	s := &session{host: h, size: size{80, 24, 8, 16},
		info:   Info{Ref: Ref{ID: hex.EncodeToString(id[:])}, Root: ask.Root, Dir: ask.Dir, Started: time.Now()},
		launch: &launch{command: ask.Command, dir: ask.Dir, env: ask.Env, login: ask.Login}}
	if len(ask.Env) > 0 {
		ask.Env = paneEnvironment(ask.Env, s.info.ID, ask.Root)
		s.launch.env = ask.Env
	}
	s.input.init()
	if file := historyFile(h.dir, ask.Past); file != "" {
		s.past, _ = os.ReadFile(file)
	}
	if ask.Login {
		s.launch.env, s.tidy, s.marks = markPrompts(ask.Command[0], ask.Env)
	}
	s.mute = &answers{s: s, closed: make(chan struct{})}
	term, err := terminal.New(terminal.Options{Conn: s.mute, NoExitMessage: true, NoClipboardWrite: true, ShellIntegration: s.marks,
		OnTitle: func(title string) { s.title.Store(&title) }})
	if err != nil {
		if s.tidy != nil {
			s.tidy()
		}
		return nil, err
	}
	s.term = term
	h.mu.Lock()
	stopped := h.stopped
	if !stopped {
		h.sessions[s.info.ID] = s
	}
	h.mu.Unlock()
	if stopped {
		if s.tidy != nil {
			s.tidy()
		}
		term.Close()
		return nil, errors.New("the background process is ending")
	}
	s.mu.Lock()
	s.timer = time.AfterFunc(viewWait, func() {
		defer safego.Recover()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.begin()
	})
	s.mu.Unlock()
	return s, nil
}

// Progress is the progress a program reports to a terminal, in the words of its
// OSC 9: "4;1;42", or "4;1;-1" without a percentage; "" before a report.
func Progress(term *terminal.Terminal) string {
	report, ok := term.Progress()
	switch {
	case !ok:
		return ""
	case report.State == terminal.ProgressNone:
		return "4;0;0"
	case report.HasPercent:
		return fmt.Sprintf("4;%d;%d", report.State, report.Percent)
	case report.State == terminal.ProgressNormal:
		return "4;1;-1"
	}
	return fmt.Sprintf("4;%d", report.State)
}

// begin starts the shell, once, at the size known by now; mu is held.
func (s *session) begin() {
	if s.launch == nil || s.over {
		return
	}
	start := *s.launch
	s.launch = nil
	s.timer.Stop()
	start.size = s.size
	s.showPast(s.past)
	s.past = nil
	pty, err := s.host.start(start)
	if err != nil {
		s.output([]byte("\x1b[31m" + strings.ReplaceAll(err.Error(), "\n", "\r\n") + "\x1b[0m\r\n"))
		s.end(-1)
		return
	}
	s.pty = pty
	s.pid.Store(int64(pty.PID()))
	go s.input.run(pty)
	go s.pump(pty)
}

// pump shows the shell's output until it ends. A fault in one shell's ends that
// shell and no other.
func (s *session) pump(pty pseudoTerminal) {
	defer safego.Recover()
	defer func() {
		pty.Stop()
		code := pty.ExitCode()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.end(code)
	}()
	buf := make([]byte, outputChunk)
	show := func(p []byte) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.winInput.track(p)
		s.output(p)
	}
	for {
		n, err := pty.Read(buf)
		if n > 0 {
			show(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// output shows p in the emulator and the window; mu is held.
func (s *session) output(p []byte) {
	s.term.Feed(p)
	s.fresh.Store(true)
	if now, before := Progress(s.term), s.progress.Load(); before == nil || *before != now {
		s.progress.Store(&now)
	}
	for len(p) > 0 {
		n := min(len(p), outputChunk)
		s.tell(msgOutput, p[:n])
		p = p[n:]
	}
}

// tell sends the window a message, and gives up one that takes none; mu is held.
func (s *session) tell(kind byte, body []byte) {
	if s.window == nil {
		return
	}
	s.window.SetWriteDeadline(time.Now().Add(clientWait))
	if writeMessage(s.window, kind, body) != nil {
		s.window.Close()
		s.window = nil
	}
}

// end forgets the shell, which has ended; mu is held.
func (s *session) end(code int) {
	if s.over {
		return
	}
	s.over = true
	var body [4]byte
	binary.BigEndian.PutUint32(body[:], uint32(int32(code)))
	s.tell(msgExit, body[:])
	h := s.host
	h.mu.Lock()
	delete(h.sessions, s.info.ID)
	h.quiet = time.Now()
	h.mu.Unlock()
	h.forgetHistoryLater(s.info.ID)
	s.input.close()
	if s.tidy != nil {
		go s.tidy()
	}
	go s.term.Close()
}

// stop ends the shell because the user asked for it.
func (s *session) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pty != nil {
		s.pty.Stop()
		return
	}
	s.launch = nil
	s.end(-1)
}

// attach makes conn the window that shows the shell, in place of any other,
// and brings it to what the shell shows now.
func (s *session) attach(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		return false
	}
	if s.window != nil {
		s.window.Close()
	}
	s.window = conn
	s.tell(msgSize, s.size.encode())
	if s.pty == nil {
		return s.window == conn
	}
	var now bytes.Buffer
	now.Write(s.winInput.restore())
	now.Write(s.term.Snapshot())
	if title := s.term.Title(); title != "" {
		now.WriteString("\x1b]2;" + title + "\x1b\\")
	}
	for p := now.Bytes(); len(p) > 0; {
		n := min(len(p), outputChunk)
		s.tell(msgOutput, p[:n])
		p = p[n:]
	}
	return s.window == conn
}

// follow does what the window asks until it goes away.
func (s *session) follow(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		if s.window == conn {
			s.window = nil
		}
		s.mu.Unlock()
	}()
	for {
		kind, body, err := readMessage(conn)
		if err != nil || !s.do(conn, kind, body) {
			return
		}
	}
}

// do is one thing the window asks; false once another window has the shell.
func (s *session) do(conn net.Conn, kind byte, body []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	pty := s.pty
	if s.window != conn {
		return false
	}
	switch kind {
	case msgInput:
		s.input.push(body)
	case msgSize:
		if to, ok := decodeSize(body); ok {
			s.resize(to)
			s.begin()
		}
	case msgClear:
		if pty != nil && s.term.ClearScreen() {
			pty.Clear()
			s.tell(msgClear, nil)
		}
	case msgBusy:
		busy := byte(0)
		if pty != nil && pty.Busy() {
			busy = 1
		}
		s.tell(msgBusy, []byte{busy})
	}
	return true
}

// inputLimit is how much may be typed ahead of a program that does not read.
const inputLimit = 16 << 20

// inputQueue is what is typed, on its way to the shell. A program that does not
// read holds up only the writer, never the window's other wishes.
type inputQueue struct {
	mu      sync.Mutex
	more    *sync.Cond
	waiting []byte
	closed  bool
}

func (q *inputQueue) init() { q.more = sync.NewCond(&q.mu) }

func (q *inputQueue) push(p []byte) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed && len(q.waiting)+len(p) <= inputLimit {
		q.waiting = append(q.waiting, p...)
		q.more.Signal()
	}
}

func (q *inputQueue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.more.Signal()
}

func (q *inputQueue) run(to io.Writer) {
	defer safego.Recover()
	for {
		q.mu.Lock()
		for len(q.waiting) == 0 && !q.closed {
			q.more.Wait()
		}
		next := q.waiting
		q.waiting = nil
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return
		}
		if _, err := to.Write(next); err != nil {
			q.close()
			return
		}
	}
}

// winInput follows whether a Windows console asked for keys as its own input
// records (mode 9001), which the emulator's snapshot does not tell.
type winInput struct {
	on   bool
	tail []byte
}

const winInputMode = "\x1b[?9001"

func (w *winInput) track(p []byte) {
	joined := append(w.tail, p...)
	if i := bytes.LastIndex(joined, []byte(winInputMode)); i >= 0 && i+len(winInputMode) < len(joined) {
		switch joined[i+len(winInputMode)] {
		case 'h':
			w.on = true
		case 'l':
			w.on = false
		}
	}
	w.tail = append([]byte(nil), joined[max(0, len(joined)-len(winInputMode)):]...)
}

func (w *winInput) restore() []byte {
	if !w.on {
		return nil
	}
	return []byte(winInputMode + "h")
}
