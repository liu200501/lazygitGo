package termhost

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// emulatorStuck is how long one piece of work may take. The library can loop
// for good; the process ends then, and the next begins anew.
const emulatorStuck = 20 * time.Second

// imageLimit is the most bytes the pictures of a shell take, which the window
// has once more.
const imageLimit = 64 << 20

// runScreens is the process that has the emulators (screens.go).
func runScreens(in io.Reader, out io.Writer) error {
	if err := terminal.Load(); err != nil {
		return err
	}
	e := &emulators{out: bufio.NewWriterSize(out, outputChunk), all: map[uint32]*emulator{}}
	safego.Go(e.watch)
	from := bufio.NewReaderSize(in, outputChunk)
	for {
		kind, id, body, err := readScreenMessage(from)
		if err != nil {
			return nil // the host is gone
		}
		e.heed(kind, id, body)
	}
}

type emulators struct {
	writing sync.Mutex
	out     *bufio.Writer

	mu  sync.Mutex
	all map[uint32]*emulator
}

type emulator struct {
	of   *emulators
	id   uint32
	term *terminal.Terminal
	// answers is its connection.
	answers *answers
	// live says that programs wait for its answers.
	live atomic.Bool
	// titles counts how often the title was set.
	titles atomic.Uint64
	last   []byte
	// since is when the work at hand began, 0 without any.
	since atomic.Int64

	mu   sync.Mutex
	more *sync.Cond
	work []screenWork
	over bool
}

type screenWork struct {
	kind byte
	body []byte
}

func (e *emulators) heed(kind byte, id uint32, body []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	one := e.all[id]
	if kind == screenOpen {
		one = &emulator{of: e, id: id}
		one.more = sync.NewCond(&one.mu)
		e.all[id] = one
		go one.run()
	}
	if one == nil {
		if kind == screenAsk && len(body) >= 4 {
			e.tell(screenAsk, id, body[:4])
		}
		return
	}
	if kind == screenEnd {
		delete(e.all, id)
	}
	one.mu.Lock()
	one.work = append(one.work, screenWork{kind, body})
	one.more.Signal()
	one.mu.Unlock()
}

// watch ends the process when an emulator does not come back.
func (e *emulators) watch() {
	for range time.Tick(time.Second) {
		e.mu.Lock()
		all := make([]*emulator, 0, len(e.all))
		for _, one := range e.all {
			all = append(all, one)
		}
		e.mu.Unlock()
		for _, one := range all {
			if since := one.since.Load(); since != 0 && time.Since(time.Unix(0, since)) > emulatorStuck {
				fmt.Fprintln(os.Stderr, "lazygitGo terminals: an emulator hangs")
				os.Exit(3)
			}
		}
	}
}

func (e *emulators) tell(kind byte, id uint32, body []byte) {
	e.writing.Lock()
	defer e.writing.Unlock()
	var head [9]byte
	head[0] = kind
	binary.BigEndian.PutUint32(head[1:], uint32(4+len(body)))
	binary.BigEndian.PutUint32(head[5:], id)
	_, _ = e.out.Write(head[:])
	_, _ = e.out.Write(body)
	if err := e.out.Flush(); err != nil {
		os.Exit(0) // the host is gone
	}
}

// run does what the host asks in order. A fault here is of no use to anyone but
// the next process, so none is recovered.
func (one *emulator) run() {
	defer func() {
		if one.term != nil {
			one.term.Close()
		}
	}()
	for {
		one.mu.Lock()
		for len(one.work) == 0 {
			one.more.Wait()
		}
		work := one.work
		one.work = nil
		one.mu.Unlock()
		for _, next := range work {
			one.since.Store(time.Now().UnixNano())
			if !one.do(next) {
				one.since.Store(0)
				return
			}
			one.since.Store(0)
		}
	}
}

func (one *emulator) do(work screenWork) bool {
	switch work.kind {
	case screenOpen:
		var options screenOptions
		_ = json.Unmarshal(work.body, &options)
		one.answers = &answers{to: one, closed: make(chan struct{}), flushed: make(chan struct{}, 1)}
		term, err := terminal.New(terminal.Options{Conn: one.answers, NoExitMessage: true, NoClipboardWrite: true,
			ShellIntegration: options.Marks, ImageLimit: imageLimit, OnProgramStatus: func([]terminal.ProgramStatus) {},
			OnTitle: one.titleSet})
		if err != nil {
			fmt.Fprintln(os.Stderr, "lazygitGo terminals:", err)
			os.Exit(1)
		}
		one.term = term
	case screenOutput:
		one.term.Feed(work.body)
		one.status()
	case screenSize:
		if to, ok := decodeSize(work.body); ok {
			one.term.ResizePixels(to.cols, to.rows, to.cellW, to.cellH)
		}
	case screenLive:
		one.flush()
		one.live.Store(true)
	case screenAsk:
		if len(work.body) < 4 {
			return true
		}
		var query screenQuery
		_ = json.Unmarshal(work.body[4:], &query)
		if query.Op == askSnapshot {
			// A window goes on from here, and answers the questions after it.
			one.flush()
		}
		one.of.tell(screenAsk, one.id, append(slices.Clone(work.body[:4]), one.answer(query)...))
		return true
	case screenEnd:
		return false
	}
	var shown uint32
	if work.kind == screenOutput {
		shown = uint32(len(work.body))
	}
	one.of.tell(screenDone, one.id, binary.BigEndian.AppendUint32(nil, shown))
	return true
}

// titleSet counts a title. Those of a replay were counted before.
func (one *emulator) titleSet(string) {
	if one.live.Load() {
		one.titles.Add(1)
	}
}

// flush waits until the answers so far are written, which the terminal does on
// a goroutine of its own.
func (one *emulator) flush() {
	one.term.Send([]byte(flushed))
	select {
	case <-one.answers.flushed:
	case <-time.After(time.Second):
	}
}

// flushed goes through the queue of answers to tell that those before it did.
const flushed = "\x00flushed"

func (one *emulator) answer(query screenQuery) []byte {
	asJSON := func(value any) []byte {
		body, _ := json.Marshal(value)
		return body
	}
	switch query.Op {
	case askSnapshot:
		now := one.term.Snapshot()
		if title := one.term.Title(); title != "" {
			now = append(now, "\x1b]2;"+title+"\x1b\\"...)
		}
		return now
	case askScreen:
		return []byte(one.term.ScreenText())
	case askHistory:
		return one.term.History()
	case askRead:
		text, cut := readScreen(one.term, query.Lines, query.ANSI)
		return asJSON(screenText{text, cut})
	case askClear:
		if one.term.ClearScreen() {
			return []byte{1}
		}
	case askModes:
		modes := one.term.Snapshot()
		return asJSON(screenModes{Arrows: bytes.Contains(modes, []byte("\x1b[?1h")), Paste: bytes.Contains(modes, []byte("\x1b[?2004h"))})
	}
	return nil
}

// status tells the host what it lists, when that changed.
func (one *emulator) status() {
	state := screenState{Title: one.term.Title(), Titles: one.titles.Load(), Folder: one.term.Dir(), Progress: Progress(one.term)}
	for _, report := range one.term.ProgramStatuses() {
		state.Programs = append(state.Programs, ProgramReport{ID: report.ID, State: int(report.State), Kind: report.Kind, App: report.App, Title: report.Title, Message: report.Message})
	}
	if now, _ := json.Marshal(state); !bytes.Equal(now, one.last) {
		one.last = now
		one.of.tell(screenStatus, one.id, now)
	}
}

// readScreen is the last lines of what the terminal shows and showed, or its
// screen when lines is 0, and whether there was more.
func readScreen(term *terminal.Terminal, lines int, ansi bool) (string, bool) {
	screen := lines <= 0
	if ansi {
		if screen {
			lines = strings.Count(term.ScreenText(), "\n") + 1
		}
		// A program that has the whole screen leaves no history, and its text is
		// all there is to read.
		if history := term.History(); len(history) > 0 {
			text, more := LastLines(string(history), min(lines, MaxLines))
			return text, more && !screen
		}
	}
	if screen {
		return term.ScreenText(), false
	}
	return LastLines(term.Text(), min(lines, MaxLines))
}

// answers is the emulator's connection. It has nothing to read, as output is
// fed to it, and what it writes are its answers to programs' questions.
type answers struct {
	to      *emulator
	closed  chan struct{}
	flushed chan struct{}
	once    sync.Once
}

func (a *answers) Read([]byte) (int, error) { <-a.closed; return 0, io.EOF }
func (a *answers) Close() error             { a.once.Do(func() { close(a.closed) }); return nil }
func (a *answers) Write(p []byte) (int, error) {
	if string(p) == flushed {
		select {
		case a.flushed <- struct{}{}:
		default:
		}
		return len(p), nil
	}
	if a.to.live.Load() {
		a.to.of.tell(screenAnswer, a.to.id, p)
	}
	return len(p), nil
}
