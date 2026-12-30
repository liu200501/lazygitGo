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
	// screens follow what the shells show, in a process of their own.
	screens *screens
	// dir is the store's folder.
	dir string
	// again is a listener in place of the first (keepSocket).
	again net.Listener

	mu       sync.Mutex
	sessions map[string]*session
	open     int       // connections being served
	stopped  bool      // it was told to end, and takes no more shells
	quiet    time.Time // since when there is no shell; that a window asks for the list is no use of it
}

// serve answers windows on l until it has kept no shell for idle.
func serve(l net.Listener, idle time.Duration, start func(launch) (pseudoTerminal, error)) error {
	h := &host{start: start, sessions: map[string]*session{}, quiet: time.Now(), dir: filepath.Dir(l.Addr().String())}
	h.screens = newScreens()
	defer h.screens.close()
	done := make(chan struct{})
	defer close(done)
	every(done, historyEvery, h.saveHistories)
	every(done, min(max(idle/4, time.Millisecond), 250*time.Millisecond), func() {
		h.mu.Lock()
		over := len(h.sessions) == 0 && stopping.Load() == 0 && (h.stopped || h.open == 0 && time.Since(h.quiet) >= idle)
		h.mu.Unlock()
		if over {
			// Before the socket goes, by which others see that it ended.
			fmt.Fprintln(os.Stderr, endedWell)
			l.Close()
		}
	})
	every(done, socketEvery, func() { h.keepSocket(l.Addr().String()) })
	h.accept(l)
	h.mu.Lock()
	h.stopped = true
	again := h.again
	h.mu.Unlock()
	if again != nil {
		again.Close()
	}
	return nil
}

// socketEvery is how often the host looks after its socket.
var socketEvery = 5 * time.Second

// keepSocket makes the host's socket again when its file is gone, as one that
// takes the host for dead removes it: nobody would find the shells any more.
func (h *host) keepSocket(path string) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped || len(h.sessions) == 0 {
		return
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return
	}
	if h.again != nil {
		if old, ok := h.again.(*net.UnixListener); ok {
			old.SetUnlinkOnClose(false)
		}
		h.again.Close()
	}
	h.again = l
	safego.Go(func() { h.accept(l) })
}

// accept answers who connects until l is closed.
func (h *host) accept(l net.Listener) {
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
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

// every does something again and again until done. One time that fails is no
// reason to end the host, nor to stop doing it.
func every(done <-chan struct{}, step time.Duration, do func()) {
	go func() {
		tick := time.NewTicker(step)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				func() {
					defer safego.Recover()
					do()
				}()
			}
		}
	}()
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
		answer := reply{Sessions: make([]Info, len(sessions))}
		var asked sync.WaitGroup
		for i, s := range sessions {
			answer.Sessions[i] = s.told()
			if ask.Quick && !slices.Contains(ask.Screens, s.info.ID) {
				continue
			}
			// All at once: one that does not answer holds up no other.
			asked.Go(func() {
				defer safego.Recover()
				info := &answer.Sessions[i]
				screen, err := s.screen.get(screenQuery{Op: askScreen}, queryWait)
				info.Screen, info.Silent = string(screen), err != nil
			})
		}
		asked.Wait()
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
	case opRead, opInput, opName, opPin:
		s := h.find(ask.ID)
		if s == nil {
			_ = writeJSON(conn, reply{Gone: true})
			return
		}
		answer := reply{ID: ask.ID}
		switch ask.Op {
		case opRead:
			var err error
			if answer.Text, answer.Cut, err = s.read(ask.Lines, ask.ANSI); err != nil {
				answer.Error = err.Error()
			}
		case opName:
			named := Info{Name: ask.Name, NamePID: ask.PID, Parent: ask.Parent}
			if last := s.name.Load(); last != nil && last.NamePID == ask.PID && named.Parent == "" {
				named.Parent = last.Parent // another name is no other start
			}
			s.name.Store(&named)
		case opPin:
			s.pinned.Store(int64(ask.PID))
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
		if writeJSON(conn, reply{ID: s.info.ID, Marks: s.marks, Tells: true}) != nil {
			return
		}
		conn.SetDeadline(time.Time{})
		if w := s.attach(conn); w != nil {
			s.follow(w)
		}
	default:
		_ = writeJSON(conn, reply{Error: "unknown request " + ask.Op})
	}
}

// session is one shell. mu orders its output, its size and who is watching.
// Nothing that holds it waits for the window or the emulator.
type session struct {
	host   *host
	info   Info
	screen *screen
	// marks says the shell marks its prompts, and tidy removes what that took.
	marks bool
	tidy  func()
	input inputQueue
	// state, pid and name are for a list, which waits for no shell.
	state atomic.Pointer[screenState]
	pid   atomic.Int64
	name  atomic.Pointer[Info]
	// pinned is the agent at the top of the lists, by its process.
	pinned atomic.Int64
	// titled is how many titles this emulator counted, and titledBefore those
	// before it.
	titled, titledBefore atomic.Uint64
	// resumable is what resumes has, which mu guards.
	resumable atomic.Pointer[[]ResumeReport]
	// fresh says it showed something since it was last saved, and past is the
	// text to begin with.
	fresh atomic.Bool
	past  []byte

	mu       sync.Mutex
	launch   *launch // until the shell starts
	timer    *time.Timer
	pty      pseudoTerminal
	window   *viewer
	size     size
	left     leftSizes
	resizing *time.Timer // to a size that waits (resize)
	winInput winInput
	resumes  resumeReports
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
	s.screen.resize(to)
	if s.pty != nil {
		_ = s.pty.Resize(to)
	}
}

// screenAnswers types what the emulator answers to a program, unless a window
// answers it itself.
func (s *session) screenAnswers(p []byte) {
	s.mu.Lock()
	watched := s.window != nil && !s.window.closed() && !s.window.held()
	s.mu.Unlock()
	if !watched {
		s.input.push(p)
	}
}

// screenTells keeps what the emulator tells. A new emulator counts the titles
// from the start, and the shell goes on counting.
func (s *session) screenTells(state screenState) {
	count := state.Titles
	if last := s.titled.Load(); count < last {
		s.titledBefore.Add(last)
	}
	s.titled.Store(count)
	state.Titles += s.titledBefore.Load()
	s.state.Store(&state)
}

// screenBack leaves a window that shows the shell by itself as it is.
func (s *session) screenBack(cut bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		return
	}
	if s.window != nil && s.window.held() {
		// It has waited for the emulator that is gone.
		s.showNow(s.window)
	}
	if cut {
		s.drawAnew()
	}
}

// drawAnew has a full-screen program draw all it shows, as it does for a size
// that is new to it; mu is held.
func (s *session) drawAnew() {
	if s.pty == nil || s.size.rows < 2 {
		return
	}
	other := s.size
	other.rows--
	_ = s.pty.Resize(other)
	pty, to := s.pty, s.size
	time.AfterFunc(sizeRest, func() {
		defer safego.Recover()
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.over && s.size == to {
			_ = pty.Resize(to)
		}
	})
}

// told is what a list says of the shell without asking its emulator.
func (s *session) told() Info {
	info := s.info
	info.PID = int(s.pid.Load())
	if state := s.state.Load(); state != nil {
		info.Title, info.Progress, info.Folder, info.Programs, info.Titles = state.Title, state.Progress, state.Folder, state.Programs, state.Titles
	}
	if resumes := s.resumable.Load(); resumes != nil {
		info.Resumes = *resumes
	}
	if name := s.name.Load(); name != nil {
		info.Name, info.NamePID, info.Parent = name.Name, name.NamePID, name.Parent
	}
	info.PinnedPID = int(s.pinned.Load())
	return info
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
		s.resumes.token = strings.ToLower(rand.Text())
		ask.Env = paneEnvironment(ask.Env, s.info.ID, ask.Root, s.resumes.token)
		s.launch.env = ask.Env
	}
	s.input.init()
	if file := historyFile(h.dir, ask.Past); file != "" {
		s.past, _ = os.ReadFile(file)
	}
	if ask.Login {
		s.launch.env, s.tidy, s.marks = markPrompts(ask.Command[0], ask.Env)
	}
	h.mu.Lock()
	stopped := h.stopped
	if !stopped {
		s.screen = h.screens.add(s, s.marks, s.size)
		h.sessions[s.info.ID] = s
	}
	h.mu.Unlock()
	if stopped {
		if s.tidy != nil {
			s.tidy()
		}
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

// pump shows the shell's output until it ends. A fault in showing a piece of it
// loses that piece, and not the shell.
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
		defer safego.Recover()
		w := s.shows(p)
		// The shell writes no faster than what shows it reads.
		if w != nil {
			w.settle()
		}
		s.screen.settle()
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

// shows is output that also gives the window that has it. A fault in it must not
// leave the shell locked.
func (s *session) shows(p []byte) *viewer {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.winInput.track(p)
	s.output(p)
	return s.window
}

// output shows p in the emulator and the window; mu is held.
func (s *session) output(p []byte) {
	s.screen.output(p)
	s.fresh.Store(true)
	if s.window != nil {
		s.window.output(p)
	}
	// Last, as it is the least of what a fault could cost.
	if s.resumes.feed(p, time.Now()) {
		list := s.resumes.list
		s.resumable.Store(&list)
	}
}

// tell sends the window a message; mu is held.
func (s *session) tell(kind byte, body []byte) {
	if s.window != nil {
		s.window.tell(kind, body)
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
	s.screen.end()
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
// and brings it to what the shell shows now. It is nil once the shell is over.
func (s *session) attach(conn net.Conn) *viewer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over {
		return nil
	}
	if s.window != nil {
		s.window.leave()
	}
	w := newViewer(conn)
	s.window = w
	if s.pty == nil {
		w.tell(msgSize, s.size.encode())
		return w
	}
	s.showNow(w)
	time.AfterFunc(holdWait, func() {
		defer safego.Recover()
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.over && s.window == w {
			s.showWithout(w)
		}
	})
	return w
}

// showNow has the window begin with what the emulator shows, and go on with the
// output from here; mu is held.
func (s *session) showNow(w *viewer) {
	w.hold()
	at, keys := s.size, s.winInput.restore()
	asked := s.screen.request(screenQuery{Op: askSnapshot}, func(shown []byte, ok bool) {
		if ok {
			ahead := append([][]byte{messageOf(msgSize, at.encode())}, outputMessages(append(keys, shown...))...)
			w.release(ahead...)
		}
	})
	if !asked && s.screen.none() {
		s.showWithout(w)
	}
}

// showWithout has the window go on without what the shell shows, which nobody
// can tell: what the shell draws from now on has to do. mu is held.
func (s *session) showWithout(w *viewer) {
	if w.release(messageOf(msgSize, s.size.encode()), messageOf(msgOutput, s.winInput.restore())) {
		s.drawAnew()
	}
}

// follow does what the window asks until it goes away.
func (s *session) follow(w *viewer) {
	defer func() {
		w.close()
		s.mu.Lock()
		if s.window == w {
			s.window = nil
		}
		s.mu.Unlock()
	}()
	for {
		kind, body, err := readMessage(w.conn)
		if err != nil || !s.do(w, kind, body) {
			return
		}
	}
}

// do is one thing the window asks; false once another window has the shell.
func (s *session) do(w *viewer, kind byte, body []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	pty := s.pty
	if s.window != w {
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
		if pty != nil {
			// The window clears what it shows where the emulator does, unless a
			// program has the whole screen.
			s.screen.request(screenQuery{Op: askClear}, func(cleared []byte, _ bool) {
				if len(cleared) > 0 {
					pty.Clear()
				}
			})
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

// push has p typed. It is false for a program that has not read so much that no
// more is taken, or is gone.
func (q *inputQueue) push(p []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed || len(q.waiting)+len(p) > inputLimit {
		return false
	}
	q.waiting = append(q.waiting, p...)
	q.more.Signal()
	return true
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
