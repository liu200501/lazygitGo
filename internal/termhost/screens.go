package termhost

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// What the shells show is followed by a process of its own, which has the
// native emulator (emulator.go). A fault in that library ends the process and
// no recover stops it, so the host, which has the shells, never loads it. When
// the process ends, or hangs and ends itself, another takes its place and is
// given the last of what each shell wrote.

const (
	// screensCommand is the argument that makes the app that process.
	screensCommand = "terminal-screens"
	// creditLimit is how much of a shell's output may wait for its emulator.
	creditLimit = 1 << 20
	// tailLimit is how much of a shell's output the host keeps.
	tailLimit = 1 << 20
	// tailRecords bounds the pieces of it, between which its size changed.
	tailRecords = 4096
	// queryWait bounds a question about what a shell shows.
	queryWait = time.Second
	// strikesWithout is how often in a row its own process may end over a
	// shell's output before the kept output is dropped, and strikesOut before
	// the shell goes on without an emulator for offRest.
	strikesWithout = 2
	strikesOut     = 5
	strikesForget  = time.Minute
	offRest        = 5 * time.Minute
)

// Messages between the host and the process; each has the shell's number.
const (
	screenOpen   byte = 'n' // to it, JSON screenOptions
	screenOutput byte = 'o' // to it: output
	screenSize   byte = 'r' // to it
	screenLive   byte = 'l' // to it: what came before was a replay, whose questions nobody asks any more
	screenEnd    byte = 'x' // to it: the shell is gone
	screenAsk    byte = 'q' // to it: a number, then JSON screenQuery; back: the number, then the answer
	screenDone   byte = 'k' // back: it did something, with so many bytes of output
	screenAnswer byte = 'a' // back: the emulator's answer to a program's question
	screenStatus byte = 't' // back: JSON screenState
)

type screenOptions struct {
	Marks bool `json:"marks,omitempty"`
}

type screenQuery struct {
	Op    string `json:"op"`
	Lines int    `json:"lines,omitempty"`
	ANSI  bool   `json:"ansi,omitempty"`
}

const (
	askSnapshot = "snapshot"
	askScreen   = "screen"
	askRead     = "read"
	askHistory  = "history"
	askClear    = "clear"
	askModes    = "modes"
	askSync     = "sync"
)

// screenState is what an emulator tells without being asked.
type screenState struct {
	Title    string          `json:"title,omitempty"`
	Titles   uint64          `json:"titles,omitempty"`
	Folder   string          `json:"folder,omitempty"`
	Progress string          `json:"progress,omitempty"`
	Programs []ProgramReport `json:"programs,omitempty"`
}

type screenText struct {
	Text string `json:"text"`
	Cut  bool   `json:"cut,omitempty"`
}

type screenModes struct {
	Arrows bool `json:"arrows,omitempty"`
	Paste  bool `json:"paste,omitempty"`
}

// errNoScreen is returned while a shell has no emulator to read.
var errNoScreen = errors.New("what the terminal shows cannot be read right now")

// screens has what each shell's emulator needs to begin again. One process has
// all of them, until it ends: the shells whose output or question it had then
// each get one of their own, so that the next end tells which shell it was over
// and takes nothing from the others.
type screens struct {
	// start starts a process, given its ends of the pipes.
	start func() (*screenProcess, error)

	mu      sync.Mutex
	changed *sync.Cond // emulators caught up, or a screen is gone
	all     map[uint32]*screen
	next    uint32
	asked   map[uint32]*screenWait
	shared  *screenGroup
	closed  bool
}

// screenGroup is the shells of one process. screens.mu guards it.
type screenGroup struct {
	of *screens
	// alone is the one shell of a group that is not the shared one.
	alone   *screen
	process *screenProcess
	wake    chan struct{}
}

type screenProcess struct {
	in    io.WriteCloser
	out   io.Reader
	wait  func() error
	kill  func()
	queue [][]byte
	more  *sync.Cond
	over  bool
	// heard says it has done something, and so can work at all.
	heard bool
}

type screenWait struct {
	screen *screen
	done   func(body []byte, ok bool)
}

// screen is the host's side of one shell's emulator. screens.mu guards it.
type screen struct {
	of      *screens
	group   *screenGroup
	id      uint32
	options screenOptions
	size    size
	tail    outputTail
	// live says the process has the emulator, which everything so far reached.
	live bool
	over bool
	off  bool // it has none for now (strikesOut)
	// pending is what the emulator has not done yet, and waiting the bytes of
	// output in it.
	pending, waiting int
	strikes          int
	struck           time.Time
	owner            screenOwner
}

// screenOwner is the shell, as its screen sees it. Nothing here is called with
// screens.mu held.
type screenOwner interface {
	// screenAnswers has what the emulator answers to a program.
	screenAnswers([]byte)
	screenTells(screenState)
	// screenBack is called with the screen's emulator up again; cut says that
	// it does not show all that was there before.
	screenBack(cut bool)
}

func newScreens() *screens {
	ss := &screens{start: startScreens, all: map[uint32]*screen{}, asked: map[uint32]*screenWait{}}
	ss.changed = sync.NewCond(&ss.mu)
	return ss
}

func (ss *screens) add(owner screenOwner, marks bool, at size) *screen {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.shared == nil {
		ss.shared = ss.newGroup(nil)
	}
	ss.next++
	sc := &screen{of: ss, group: ss.shared, id: ss.next, options: screenOptions{Marks: marks}, size: at, owner: owner}
	ss.all[sc.id] = sc
	if sc.group.process != nil {
		sc.begin()
	}
	return sc
}

// newGroup has a process run for the group from now on; mu is held.
func (ss *screens) newGroup(alone *screen) *screenGroup {
	g := &screenGroup{of: ss, alone: alone, wake: make(chan struct{}, 1)}
	if !ss.closed {
		go g.run()
	}
	return g
}

func (ss *screens) close() {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.closed = true
	if ss.shared != nil {
		ss.shared.stop()
	}
	for _, sc := range ss.all {
		sc.group.stop()
	}
	ss.changed.Broadcast()
}

// stop ends the group's process, for run to see whether another is wanted; mu
// is held.
func (g *screenGroup) stop() {
	if g.process != nil {
		g.process.kill()
	}
	select {
	case g.wake <- struct{}{}:
	default:
	}
}

// run keeps a process running until the host ends, or the group's only shell.
func (g *screenGroup) run() {
	ss := g.of
	pause := time.Duration(0)
	for {
		if pause > 0 {
			select {
			case <-g.wake:
			case <-time.After(pause):
			}
		}
		ss.mu.Lock()
		over := ss.closed || g.alone != nil && g.alone.over
		if g.alone != nil && g.alone.off {
			g.alone.off, g.alone.strikes = false, 0
			g.alone.tail.clear(g.alone.size)
		}
		ss.mu.Unlock()
		if over {
			return
		}
		began := time.Now()
		func() {
			defer safego.Recover()
			if process, err := ss.start(); err != nil {
				log.Printf("lazygitGo terminals: the screens' process did not start: %v", err)
			} else {
				g.serve(process)
			}
		}()
		if time.Since(began) > 10*time.Second {
			pause = 0
		}
		pause = min(max(2*pause, 50*time.Millisecond), 30*time.Second)
		ss.mu.Lock()
		if g.alone != nil && g.alone.off {
			pause = offRest
		}
		ss.mu.Unlock()
	}
}

// serve has the process show the group's shells, and returns once it has ended.
func (g *screenGroup) serve(p *screenProcess) {
	ss := g.of
	p.more = sync.NewCond(&ss.mu)
	ss.mu.Lock()
	g.process = p
	if ss.closed || g.alone != nil && g.alone.over {
		p.kill()
	}
	ss.mu.Unlock()
	began := time.Now()
	ended := make(chan struct{})
	safego.Go(func() { ss.write(p) })
	safego.Go(func() {
		defer close(ended)
		defer p.kill()
		ss.read(p)
	})
	safego.Go(func() { g.bringBack(p) })
	<-ended
	_ = p.in.Close()
	err := p.wait()

	ss.mu.Lock()
	g.process = nil
	p.over = true
	p.queue = nil
	p.more.Broadcast()
	wanted := !ss.closed && (g.alone == nil || !g.alone.over)
	var suspects, others []*screen
	unanswered := map[*screen][]*screenWait{}
	for number, ask := range ss.asked {
		if ask.screen.group == g {
			delete(ss.asked, number)
			unanswered[ask.screen] = append(unanswered[ask.screen], ask)
		}
	}
	for _, sc := range ss.all {
		if sc.group != g || !sc.live {
			continue
		}
		if sc.pending > 0 || unanswered[sc] != nil {
			suspects = append(suspects, sc)
		} else {
			others = append(others, sc)
		}
		sc.live, sc.pending, sc.waiting = false, 0, 0
	}
	if len(suspects) == 0 && p.heard && time.Since(began) < 10*time.Second {
		// Something in one of them ends it later than when it came.
		suspects = others
	}
	for _, sc := range suspects {
		switch {
		case !wanted:
		case g.alone != nil:
			sc.strike(time.Now())
		default:
			sc.group = ss.newGroup(sc)
		}
	}
	ss.changed.Broadcast()
	ss.mu.Unlock()
	if wanted {
		log.Printf("lazygitGo terminals: a screens' process ended with %d shells at work (%v); starting another", len(suspects), err)
	}
	for _, asks := range unanswered {
		for _, ask := range asks {
			ask.done(nil, false)
		}
	}
}

// strike notes that a process ended over this shell's output; mu is held.
func (sc *screen) strike(now time.Time) {
	if now.Sub(sc.struck) > strikesForget {
		sc.strikes = 0
	}
	sc.struck = now
	sc.strikes++
	if sc.strikes >= strikesWithout {
		sc.tail.clear(sc.size)
	}
	if sc.strikes >= strikesOut {
		sc.off = true
	}
}

// bringBack gives the process the shells that were there before it, one after
// the other, so that one whose output ends it is told from the others.
func (g *screenGroup) bringBack(p *screenProcess) {
	ss := g.of
	for {
		ss.mu.Lock()
		var sc *screen
		for _, next := range ss.all {
			if next.group == g && !next.live && !next.off && (sc == nil || next.id < sc.id) {
				sc = next
			}
		}
		if sc == nil || g.process != p {
			ss.mu.Unlock()
			return
		}
		cut := sc.tail.cut
		sc.begin()
		shown := make(chan bool, 1)
		sc.ask(screenQuery{Op: askSync}, func(_ []byte, ok bool) { shown <- ok })
		ss.mu.Unlock()
		if <-shown {
			sc.owner.screenBack(cut)
		}
	}
}

// begin gives the process an emulator for the shell and what it is to show;
// screens.mu is held.
func (sc *screen) begin() {
	options, _ := json.Marshal(sc.options)
	sc.live = true
	sc.send(screenOpen, options)
	for _, record := range sc.tail.replay() {
		if record.size != nil {
			sc.send(screenSize, record.size.encode())
		} else {
			sc.send(screenOutput, record.data)
		}
	}
	sc.send(screenSize, sc.size.encode())
	sc.send(screenLive, nil)
}

// send has the emulator do something; mu is held, and the screen is live.
func (sc *screen) send(kind byte, body []byte) {
	p := sc.group.process
	if p == nil {
		return
	}
	switch kind {
	case screenAsk, screenEnd:
	case screenOutput:
		sc.waiting += len(body)
		fallthrough
	default:
		sc.pending++
	}
	p.queue = append(p.queue, screenMessage(kind, sc.id, body))
	p.more.Broadcast()
}

func screenMessage(kind byte, id uint32, body []byte) []byte {
	message := make([]byte, 9, 9+len(body))
	message[0] = kind
	binary.BigEndian.PutUint32(message[1:], uint32(4+len(body)))
	binary.BigEndian.PutUint32(message[5:], id)
	return append(message, body...)
}

// ask sends a question; screens.mu is held. done is called without it, once,
// but not when there is no emulator to ask, which ask tells.
func (sc *screen) ask(query screenQuery, done func(body []byte, ok bool)) bool {
	if !sc.live || sc.over || sc.group.process == nil {
		return false
	}
	sc.of.next++
	number := sc.of.next
	sc.of.asked[number] = &screenWait{screen: sc, done: done}
	words, _ := json.Marshal(query)
	sc.send(screenAsk, append(binary.BigEndian.AppendUint32(nil, number), words...))
	return true
}

// request asks and has done called with the answer. It tells whether it could.
func (sc *screen) request(query screenQuery, done func(body []byte, ok bool)) bool {
	sc.of.mu.Lock()
	defer sc.of.mu.Unlock()
	return sc.ask(query, done)
}

// none says that the shell has no emulator and gets none soon.
func (sc *screen) none() bool {
	sc.of.mu.Lock()
	defer sc.of.mu.Unlock()
	return sc.over || sc.off || sc.of.closed
}

// get asks and waits for the answer, over the end of the process if need be.
func (sc *screen) get(query screenQuery, wait time.Duration) ([]byte, error) {
	limit := time.NewTimer(wait)
	defer limit.Stop()
	type answer struct {
		body []byte
		ok   bool
	}
	for {
		came := make(chan answer, 1)
		if sc.request(query, func(body []byte, ok bool) { came <- answer{body, ok} }) {
			select {
			case got := <-came:
				if got.ok {
					return got.body, nil
				}
			case <-limit.C:
				return nil, errNoScreen
			}
		}
		if sc.none() {
			return nil, errNoScreen
		}
		select {
		case <-limit.C:
			return nil, errNoScreen
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (sc *screen) output(p []byte) {
	sc.of.mu.Lock()
	defer sc.of.mu.Unlock()
	if sc.over {
		return
	}
	sc.tail.add(p)
	if sc.live {
		sc.send(screenOutput, p)
	}
}

func (sc *screen) resize(to size) {
	sc.of.mu.Lock()
	defer sc.of.mu.Unlock()
	if sc.over {
		return
	}
	sc.size = to
	sc.tail.resize(to)
	if sc.live {
		sc.send(screenSize, to.encode())
	}
}

// settle waits until the emulator has shown most of the output it was given.
func (sc *screen) settle() {
	sc.of.mu.Lock()
	defer sc.of.mu.Unlock()
	for sc.live && !sc.over && !sc.of.closed && sc.waiting > creditLimit {
		sc.of.changed.Wait()
	}
}

func (sc *screen) end() {
	ss := sc.of
	ss.mu.Lock()
	if sc.over {
		ss.mu.Unlock()
		return
	}
	if sc.live {
		sc.send(screenEnd, nil)
	}
	sc.over, sc.live = true, false
	sc.tail = outputTail{}
	delete(ss.all, sc.id)
	if sc.group.alone != nil {
		sc.group.stop()
	}
	var unanswered []*screenWait
	for number, ask := range ss.asked {
		if ask.screen == sc {
			delete(ss.asked, number)
			unanswered = append(unanswered, ask)
		}
	}
	ss.changed.Broadcast()
	ss.mu.Unlock()
	for _, ask := range unanswered {
		// Whoever ended the shell may hold what done needs.
		safego.Go(func() { ask.done(nil, false) })
	}
}

func (ss *screens) write(p *screenProcess) {
	for {
		ss.mu.Lock()
		for len(p.queue) == 0 && !p.over {
			p.more.Wait()
		}
		next := p.queue
		p.queue = nil
		over := p.over
		ss.mu.Unlock()
		if over {
			return
		}
		for _, message := range next {
			if _, err := p.in.Write(message); err != nil {
				p.kill()
				return
			}
		}
	}
}

func (ss *screens) read(p *screenProcess) {
	in := bufio.NewReaderSize(p.out, outputChunk)
	for {
		kind, id, body, err := readScreenMessage(in)
		if err != nil {
			return
		}
		ss.heed(p, kind, id, body)
	}
}

func (ss *screens) heed(p *screenProcess, kind byte, id uint32, body []byte) {
	defer safego.Recover()
	ss.mu.Lock()
	p.heard = true
	sc := ss.all[id]
	var ask *screenWait
	switch {
	case kind == screenDone && len(body) == 4 && sc != nil:
		sc.pending = max(sc.pending-1, 0)
		sc.waiting = max(sc.waiting-int(binary.BigEndian.Uint32(body)), 0)
		ss.changed.Broadcast()
	case kind == screenAsk && len(body) >= 4:
		number := binary.BigEndian.Uint32(body)
		ask = ss.asked[number]
		delete(ss.asked, number)
	}
	ss.mu.Unlock()
	switch {
	case ask != nil:
		ask.done(body[4:], true)
	case sc == nil:
	case kind == screenAnswer:
		sc.owner.screenAnswers(body)
	case kind == screenStatus:
		var state screenState
		if json.Unmarshal(body, &state) == nil {
			sc.owner.screenTells(state)
		}
	}
}

// maxScreenMessage bounds a message; a snapshot has the whole scrollback.
const maxScreenMessage = 256 << 20

func readScreenMessage(r io.Reader) (kind byte, id uint32, body []byte, err error) {
	var head [9]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return 0, 0, nil, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n < 4 || n > maxScreenMessage {
		return 0, 0, nil, errors.New("a message of the screens' process is broken")
	}
	body = make([]byte, n-4)
	_, err = io.ReadFull(r, body)
	return head[0], binary.BigEndian.Uint32(head[5:]), body, err
}

// startScreens starts the process from this one's own program.
func startScreens() (*screenProcess, error) {
	command := exec.Command(ownProgram(), screensCommand)
	command.Env = os.Environ()
	if screenLibrary != "" {
		command.Env = append(command.Env, libraryEnvironment+"="+screenLibrary)
	}
	command.Stderr = &boundedLog{to: os.Stderr, left: screensLogLimit}
	hideWindow(command)
	in, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, err
	}
	return &screenProcess{in: in, out: out, wait: command.Wait, kill: func() { _ = command.Process.Kill() }}, nil
}

// screenLibrary is the emulator's library, for the process to load.
var screenLibrary string

// screensProgram is the name of the app's file next to the library.
const screensProgram = "lazygitGo-terminals"

// program is this process's file, as it was when it started.
var program struct {
	path string
	size int64
	at   time.Time
}

func rememberProgram() {
	program.path, _ = os.Executable()
	if info, err := os.Stat(program.path); err == nil {
		program.size, program.at = info.Size(), info.ModTime()
	}
}

// ownProgram is the file to start the app from as this process has it. An update
// may have put another version in its place, which need not know what this one
// asks of it, and would open a window.
func ownProgram() string {
	if runtime.GOOS == "linux" {
		return "/proc/self/exe"
	}
	path := program.path
	if path == "" {
		path, _ = os.Executable()
		return path
	}
	if info, err := os.Stat(path); err != nil || info.Size() != program.size || !info.ModTime().Equal(program.at) {
		return filepath.Join(filepath.Dir(screenLibrary), screensProgram+filepath.Ext(path))
	}
	return path
}

// outputTail is the last of what a shell wrote, with the sizes it had.
type outputTail struct {
	records []tailRecord
	bytes   int
	// cut says there was more. first is the size where it was cut, and modes are
	// those that the part cut off had set, whose end is before.
	cut    bool
	first  *size
	modes  map[string]byte
	before []byte
}

type tailRecord struct {
	data []byte
	size *size
}

func (t *outputTail) add(p []byte) {
	if len(p) == 0 {
		return
	}
	// Many small pieces go into one.
	if last := len(t.records) - 1; last >= 0 && t.records[last].size == nil && len(t.records[last].data)+len(p) <= outputChunk {
		t.records[last].data = append(t.records[last].data, p...)
	} else {
		t.records = append(t.records, tailRecord{data: slices.Clone(p)})
	}
	t.bytes += len(p)
	t.trim()
}

func (t *outputTail) resize(to size) {
	if last := len(t.records) - 1; last >= 0 && t.records[last].size != nil {
		t.records[last].size = &to
		return
	}
	t.records = append(t.records, tailRecord{size: &to})
	t.trim()
}

func (t *outputTail) trim() {
	gone := 0
	for (t.bytes > tailLimit || len(t.records)-gone > tailRecords) && gone < len(t.records)-1 {
		record := t.records[gone]
		if record.size != nil {
			t.first = record.size
		} else {
			t.note(record.data)
			t.bytes -= len(record.data)
			t.cut = true
		}
		gone++
	}
	if gone > 0 {
		t.records = slices.Delete(t.records, 0, gone)
	}
}

// clear forgets the output of a shell that has this size now.
func (t *outputTail) clear(at size) { *t = outputTail{cut: true, first: &at} }

var privateModes = regexp.MustCompile(`\x1b\[\?([0-9;]+)([hl])|\x1bc`)

// note takes the modes that output set, which programs do once and not again.
func (t *outputTail) note(p []byte) {
	// One may be split between two pieces.
	joined := append(t.before, p...)
	t.before = slices.Clone(joined[max(0, len(joined)-32):])
	for _, found := range privateModes.FindAllSubmatch(joined, -1) {
		if found[1] == nil {
			t.modes = nil
			continue
		}
		if t.modes == nil {
			t.modes = map[string]byte{}
		}
		for mode := range strings.SplitSeq(string(found[1]), ";") {
			// 2026 holds back what is drawn for a moment, and is never left on.
			if mode != "" && mode != "2026" {
				t.modes[mode] = found[2][0]
			}
		}
	}
}

// asks are what programs ask a terminal, and what has it copy, which a replay
// is not to do again.
var asks = regexp.MustCompile(`\x1b\](?:52;[^\x07\x1b]*|(?:4|5|1[0-9]|21);[^\x07\x1b]*\?)(?:\x07|\x1b\\)` +
	`|\x1bP[+$]q[^\x1b]*\x1b\\` +
	`|\x1b\[[>=]?[0-9;]*c|\x1b\[\??[0-9;]*n|\x1b\[\?u|\x1b\[>[0-9;]*q|\x1b\[\??[0-9;]*\$p|\x1b\[(?:1[1-9]|2[01])t|\x1b\[[0-9;]*x`)

func (t *outputTail) replay() []tailRecord {
	var all []tailRecord
	if t.first != nil {
		all = append(all, tailRecord{size: t.first})
	}
	if len(t.modes) > 0 {
		names := make([]string, 0, len(t.modes))
		for mode := range t.modes {
			names = append(names, mode)
		}
		slices.Sort(names)
		var set []byte
		for _, mode := range names {
			set = append(set, "\x1b[?"+mode+string(t.modes[mode])...)
		}
		all = append(all, tailRecord{data: set})
	}
	whole := !t.cut
	for _, record := range t.records {
		if record.size == nil {
			data := record.data
			if !whole {
				// It may begin within a sequence, or a picture.
				start := bytes.IndexAny(data, "\x1b\n")
				if start < 0 {
					continue
				}
				data, whole = data[start:], true
			}
			record.data = asks.ReplaceAll(data, nil)
		}
		all = append(all, record)
	}
	return all
}
