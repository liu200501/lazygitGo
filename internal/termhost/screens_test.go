package termhost

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

// screensOf is the process that has the emulators of a shell's host: the one
// child of the shell's parent that is this program.
func screensOf(t *testing.T, shell int) int {
	t.Helper()
	processes := agents.Processes()
	host := 0
	for _, p := range processes {
		if p.PID == shell {
			host = p.Parent
		}
	}
	name := ""
	for _, p := range processes {
		if p.PID == host {
			name = p.Name
		}
	}
	for _, p := range processes {
		if p.Parent == host && p.PID != shell && (p.Name == name || p.Name == "exe") { // started from /proc/self/exe
			return p.PID
		}
	}
	return 0
}

func killProcess(t *testing.T, pid int) {
	t.Helper()
	process, err := os.FindProcess(pid)
	if err == nil {
		err = process.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
}

// The end of the emulators' process is no end of a shell: the window goes on,
// and one that comes later finds what was there.
func TestShellOutlivesItsEmulator(t *testing.T) {
	store, ctx := testStore(t), context.Background()
	w := open(t, store)
	set, print := setAndPrint("alive")
	w.Send([]byte(set + print))
	w.waitFor(t, "[alive]")
	shell := store.List(ctx)[0].PID
	// Once more would drop what was there, as output that ends every emulator
	// is (strikesWithout).
	for round := range strikesWithout {
		var pid int
		until(t, "the emulators' process", func() bool { pid = screensOf(t, shell); return pid != 0 })
		killProcess(t, pid)
		word := "round" + strconv.Itoa(round)
		w.Send([]byte("echo " + word + "\r"))
		w.waitFor(t, word)
		until(t, "the screen to be told again", func() bool {
			info, err := store.Show(ctx, w.conn.Ref)
			return err == nil && strings.Contains(info.Screen, word) && strings.Contains(info.Screen, "[alive]")
		})
	}
	conn, err := store.Attach(ctx, w.conn.Ref)
	second := show(t, conn, err)
	second.waitFor(t, "[alive]")
	second.Send([]byte("echo again" + print[4:]))
	second.waitFor(t, "again [alive]")
	if now := store.List(ctx)[0].PID; now != shell {
		t.Errorf("the shell is process %d, was %d", now, shell)
	}
}

// fakeScreens is a process that ends when it is shown a word.
func fakeScreens(poison []byte) func() (*screenProcess, error) {
	return func() (*screenProcess, error) {
		in, to := io.Pipe()
		from, out := io.Pipe()
		var once sync.Once
		over := make(chan struct{})
		kill := func() {
			once.Do(func() { close(over); in.CloseWithError(io.EOF); out.CloseWithError(io.EOF) })
		}
		go func() {
			defer kill()
			seen := map[uint32][]byte{}
			reply := func(kind byte, id uint32, body []byte) {
				_, _ = out.Write(screenMessage(kind, id, body))
			}
			for {
				kind, id, body, err := readScreenMessage(in)
				if err != nil {
					return
				}
				switch kind {
				case screenOutput:
					if bytes.Contains(body, poison) {
						return
					}
					seen[id] = append(seen[id], body...)
					reply(screenDone, id, []byte{0, 0, byte(len(body) >> 8), byte(len(body))})
				case screenAsk:
					reply(screenAsk, id, append(body[:4:4], seen[id]...))
				case screenOpen, screenSize, screenLive:
					reply(screenDone, id, make([]byte, 4))
				}
			}
		}()
		return &screenProcess{in: to, out: from, kill: kill, wait: func() error { <-over; return errors.New("poisoned") }}, nil
	}
}

type quietOwner struct {
	mu   sync.Mutex
	cuts []bool
}

func (*quietOwner) screenAnswers([]byte)    {}
func (*quietOwner) screenTells(screenState) {}
func (o *quietOwner) screenBack(cut bool)   { o.mu.Lock(); o.cuts = append(o.cuts, cut); o.mu.Unlock() }
func shownBy(sc *screen) (string, error) {
	body, err := sc.get(screenQuery{Op: askScreen}, 10*time.Second)
	return string(body), err
}

// Output that ends the process each time costs its own shell the emulator, and
// the others nothing.
func TestOutputThatEndsTheEmulators(t *testing.T) {
	ss := newScreens()
	ss.start = fakeScreens([]byte("POISON"))
	defer ss.close()
	at := size{80, 24, 8, 16}
	good, bad := ss.add(&quietOwner{}, false, at), ss.add(&quietOwner{}, false, at)
	good.output([]byte("fine "))
	bad.output([]byte("before "))
	if text, err := shownBy(bad); err != nil || !strings.Contains(text, "before") {
		t.Fatalf("%q, %v", text, err)
	}
	bad.output([]byte("POISON"))
	if text, err := shownBy(bad); err != nil || strings.Contains(text, "POISON") {
		t.Fatalf("after the bad output: %q, %v", text, err)
	}
	if text, err := shownBy(good); err != nil || !strings.Contains(text, "fine ") {
		t.Fatalf("the other shell: %q, %v", text, err)
	}
	until(t, "the emulators to be given up", func() bool {
		bad.output([]byte("POISON"))
		return bad.none()
	})
	if _, err := shownBy(bad); err == nil {
		t.Error("a shell whose output always ends the emulators still has one")
	}
	good.output([]byte("still"))
	if text, err := shownBy(good); err != nil || !strings.Contains(text, "fine still") {
		t.Fatalf("the other shell at last: %q, %v", text, err)
	}
	// Nobody waits for an emulator that is gone.
	bad.output(bytes.Repeat([]byte("x"), 2*creditLimit))
	bad.settle()
}

func TestTailKeepsTheEndAndItsModes(t *testing.T) {
	var tail outputTail
	tail.add([]byte("\x1b[?1049h\x1b[?2004;25h\x1b[?25lfirst\x1b[c"))
	tail.resize(size{100, 30, 8, 16})
	for i := range 40 {
		tail.add(bytes.Repeat([]byte{'a' + byte(i%26)}, outputChunk))
	}
	if tail.bytes > tailLimit || !tail.cut {
		t.Fatalf("%d bytes, cut %v", tail.bytes, tail.cut)
	}
	all := tail.replay()
	if all[0].size == nil || all[0].size.cols != 100 {
		t.Errorf("begins at %v", all[0].size)
	}
	if got := string(all[1].data); got != "\x1b[?1049h\x1b[?2004h\x1b[?25l" {
		t.Errorf("modes: %q", got)
	}
	var asked outputTail
	asked.add([]byte("a\x1b[cb\x1b]11;?\x1b\\c\x1b[6nd\x1b]52;c;aGk=\x07e\x1b]0;title\x07"))
	if got := string(asked.replay()[0].data); got != "abcde\x1b]0;title\x07" {
		t.Errorf("a replay asks again: %q", got)
	}
}

// Text that ends an unpatched libghostty-vt (egoist/mygo#4805) ends no shell.
func TestCrashingOutputLeavesTheShell(t *testing.T) {
	if testing.Short() {
		t.Skip("writes much")
	}
	python, err := exec.LookPath("python3")
	if runtime.GOOS == "windows" {
		python, err = exec.LookPath("python")
	}
	if err != nil {
		t.Skip("no Python")
	}
	store, ctx := testStore(t), context.Background()
	file := t.TempDir() + "/crash.vt"
	if err := os.WriteFile(file, crashingOutput(), 0o600); err != nil {
		t.Fatal(err)
	}
	// A program that writes it, waits, and then writes on.
	conn, err := store.Open(ctx, "root", os.TempDir(), []string{python, "-c",
		"import sys,time;sys.stdout.reconfigure(newline='');sys.stdout.write(open(sys.argv[1],newline='').read());sys.stdout.flush();print('\\x1b[2J\\x1b[Hstill here');sys.stdout.flush();time.sleep(60)", file})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The window reads on without an emulator, which would end with it here.
	conn.Bind(func(int, int) {}, func() {})
	if err := conn.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, conn) }()
	until(t, "the end of the output", func() bool {
		info, err := store.Show(ctx, conn.Ref)
		return err == nil && strings.Contains(info.Screen, "still here")
	})
	said, _ := os.ReadFile(store.logPath(conn.Host))
	t.Logf("the emulators' process ended %d times", bytes.Count(said, []byte("screens' process ended")))
}

func crashingOutput() []byte {
	var b strings.Builder
	color := 0
	rgb := func() string {
		color++
		return fmt.Sprintf("%d;%d;%d", color>>16&255, color>>8&255, color&255)
	}
	for trial := range 1200 {
		b.WriteString("\x1b[0m\x1b[2J")
		for i := range 1 + trial%960 {
			if i%80 == 0 {
				fmt.Fprintf(&b, "\x1b[%d;1H", 13+i/80)
			}
			b.WriteString("\x1b[48;2;" + rgb() + "mx")
		}
		fmt.Fprintf(&b, "\x1b[0m\x1b[1;1H\x1b[1;38;2;%sm\x1b]8;id=k%d;https://example.com/%d\x1b\\", rgb(), color, color)
		b.WriteString("\x1b[24;1H\x1b]8;;\x1b\\\x1b[0m\x1b[24;1H" + strings.Repeat("\n", 1+trial%11))
	}
	return []byte(b.String())
}
