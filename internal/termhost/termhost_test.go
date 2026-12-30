package termhost

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
)

// The test's own program is the app here: it is the host that Open starts, and
// a window that dies.
func TestMain(m *testing.M) {
	IdleWait, historyEvery, socketEvery = 500*time.Millisecond, 200*time.Millisecond, 200*time.Millisecond
	if code, handled := Run(os.Args[1:]); handled {
		os.Exit(code)
	}
	if dir := os.Getenv("TERMHOST_TEST_WINDOW"); dir != "" {
		conn, err := (Store{Dir: dir}).Open(context.Background(), "root", dir, plainShell())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_ = json.NewEncoder(os.Stdout).Encode(conn.Ref)
		time.Sleep(time.Minute) // until it is killed
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func plainShell() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd.exe"}
	}
	return []string{"sh"}
}

func testStore(t *testing.T) Store {
	t.Helper()
	if !Supported {
		t.Skip("not supported here")
	}
	// t.TempDir is too long for a socket on some systems, and Windows lets a
	// program's file go only a moment after the program.
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	store := Store{Dir: filepath.Join(dir, "t")}
	t.Cleanup(func() {
		for _, info := range store.List(context.Background()) {
			_ = store.Kill(context.Background(), info.Ref)
		}
		until(t, "the host to end and its files to go", func() bool { return os.RemoveAll(dir) == nil })
	})
	return store
}

func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("waited too long for %s", what)
}

// window is a terminal showing a shell, as the app's.
type window struct {
	*terminal.Terminal
	conn *Conn
}

func show(t *testing.T, conn *Conn, err error) *window {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	pane, err := terminal.New(terminal.Options{Conn: conn, ResizeByConn: true, NoExitMessage: true, ShellIntegration: conn.Marks})
	if err != nil {
		t.Fatal(err)
	}
	conn.Bind(pane.Resize, func() { pane.ClearScreen() })
	t.Cleanup(func() { pane.Close() })
	return &window{pane, conn}
}

func (w *window) waitFor(t *testing.T, text string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(w.Text(), text) {
			return
		}
	}
	t.Fatalf("the terminal never showed %q:\n%s", text, w.Text())
}

func open(t *testing.T, store Store) *window {
	t.Helper()
	conn, err := store.Open(context.Background(), "root", store.dirForShell(), plainShell())
	return show(t, conn, err)
}

func (s Store) dirForShell() string { return os.TempDir() }

func setAndPrint(value string) (set, print string) {
	if runtime.GOOS == "windows" {
		return "set KEPT=" + value + "\r", "echo [%KEPT%]\r"
	}
	return "KEPT=" + value + "\r", "echo [$KEPT]\r"
}

func TestShellOutlivesItsWindow(t *testing.T) {
	store := testStore(t)
	first := open(t, store)
	set, print := setAndPrint("alive")
	first.Send([]byte(set + print))
	first.waitFor(t, "[alive]")
	first.Close()

	list := store.List(context.Background())
	if len(list) != 1 || list[0].Ref != first.conn.Ref || list[0].Root != "root" {
		t.Fatalf("list = %+v, want the shell %+v", list, first.conn.Ref)
	}
	conn, err := store.Attach(context.Background(), list[0].Ref)
	second := show(t, conn, err)
	// What it showed, and then the same shell at work.
	second.waitFor(t, "[alive]")
	second.Send([]byte("echo again" + print[4:]))
	second.waitFor(t, "again [alive]")
}

// The screens, which take a while to read, are told of those asked for alone.
func TestListTellsScreensWhenAsked(t *testing.T) {
	store := testStore(t)
	first, second := open(t, store), open(t, store)
	for _, w := range []*window{first, second} {
		w.Send([]byte("echo shown\r"))
		w.waitFor(t, "shown")
	}
	list, silent := store.Read(context.Background())
	if len(list) != 2 || len(silent) != 0 || list[0].PID == 0 {
		t.Fatalf("list = %+v, silent %v", list, silent)
	}
	for _, info := range list {
		if info.Screen != "" {
			t.Errorf("a screen nobody asked for: %q", info.Screen)
		}
	}
	screens := store.Screens(context.Background(), []Ref{second.conn.Ref})
	if len(screens) != 1 || !strings.Contains(screens[second.conn.Ref], "shown") {
		t.Errorf("screens = %q", screens)
	}
}

func TestShellOutlivesAKilledWindow(t *testing.T) {
	store := testStore(t)
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), "TERMHOST_TEST_WINDOW="+store.Dir)
	command.Stderr = os.Stderr
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadBytes('\n')
	if runtime.GOOS == "windows" {
		// With all it started, as a development build is ended for the next one.
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(command.Process.Pid)).Run()
	}
	_ = command.Process.Kill()
	_ = command.Wait()
	var ref Ref
	if err != nil || json.Unmarshal(line, &ref) != nil {
		t.Fatalf("the other window opened no shell: %q, %v", line, err)
	}
	conn, err := store.Attach(context.Background(), ref)
	w := show(t, conn, err)
	set, print := setAndPrint("orphan")
	w.Send([]byte(set + print))
	w.waitFor(t, "[orphan]")
}

func TestCtrlCStopsWhatRunsInTheShell(t *testing.T) {
	w := open(t, testStore(t))
	long := "echo started; sleep 100\r"
	if runtime.GOOS == "windows" {
		long = "ping -n 100 127.0.0.1\r"
	}
	_, print := setAndPrint("")
	w.Send([]byte(long))
	if runtime.GOOS == "windows" {
		w.waitFor(t, "TTL=")
	} else {
		w.waitFor(t, "started")
		until(t, "the program to run", w.conn.Busy)
	}
	w.Send([]byte{3})
	until(t, "the program to stop", func() bool { return !w.conn.Busy() })
	w.Send([]byte("echo after" + print[4:]))
	w.waitFor(t, "after [")
}

func TestDefaultShellStartsAndIsNotBusy(t *testing.T) {
	store := testStore(t)
	conn, err := store.Open(context.Background(), "root", os.TempDir(), nil)
	w := show(t, conn, err)
	w.Send([]byte("echo re''ady\r"))
	w.waitFor(t, "ready")
	until(t, "the shell to be idle", func() bool { return !w.conn.Busy() })
}

func TestOneHostKeepsManyShellsAndKillEndsOne(t *testing.T) {
	store := testStore(t)
	type opened struct {
		conn *Conn
		err  error
	}
	results := make(chan opened, 4)
	for range 4 {
		go func() {
			conn, err := store.Open(context.Background(), "root", os.TempDir(), plainShell())
			results <- opened{conn, err}
		}()
	}
	var windows []*window
	for range 4 {
		r := <-results
		windows = append(windows, show(t, r.conn, r.err))
	}
	if sockets := store.sockets(); len(sockets) != 1 {
		t.Fatalf("%d hosts were started, want 1", len(sockets))
	}
	if err := store.Kill(context.Background(), windows[0].conn.Ref); err != nil {
		t.Fatal(err)
	}
	<-windows[0].Done()
	if _, ended := windows[0].conn.ExitStatus(); !ended {
		t.Fatal("a killed shell looks like a lost connection")
	}
	if _, err := store.Attach(context.Background(), windows[0].conn.Ref); err != ErrGone {
		t.Fatalf("attaching to a killed shell: %v", err)
	}
	if err := store.Kill(context.Background(), windows[0].conn.Ref); err != nil {
		t.Fatalf("killing it again: %v", err)
	}
	if n := len(store.List(context.Background())); n != 3 {
		t.Fatalf("%d shells are left, want 3", n)
	}
	windows[1].Send([]byte("echo still here\r"))
	windows[1].waitFor(t, "still here")
}

func TestExitCodeAndHostEnd(t *testing.T) {
	store := testStore(t)
	w := open(t, store)
	w.Send([]byte("exit 7\r"))
	select {
	case <-w.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("the shell did not end")
	}
	if code, ok := w.conn.ExitStatus(); code != 7 || !ok {
		t.Fatalf("exit = %d, %v, want 7", code, ok)
	}
	until(t, "the host to end", func() bool { return len(store.sockets()) == 0 })
	// The next shell gets a new host.
	open(t, store).Send([]byte("exit\r"))
}

func TestAnotherWindowTakesTheShell(t *testing.T) {
	store := testStore(t)
	first := open(t, store)
	first.Send([]byte("echo one\r"))
	first.waitFor(t, "one")
	conn, err := store.Attach(context.Background(), first.conn.Ref)
	second := show(t, conn, err)
	<-first.Done()
	if _, ended := first.conn.ExitStatus(); ended {
		t.Fatal("a window that lost its shell to another reports an exit")
	}
	second.Send([]byte("echo two\r"))
	second.waitFor(t, "two")
}

func TestSizeFollowsTheWindow(t *testing.T) {
	store := testStore(t)
	w := open(t, store)
	if err := w.conn.ResizePixels(101, 33, 9, 18); err != nil {
		t.Fatal(err)
	}
	until(t, "the new size", func() bool { cols, rows := w.Size(); return cols == 101 && rows == 33 })
	ask, want := "stty size\r", "33 101"
	if runtime.GOOS == "windows" {
		ask, want = "mode con\r", "101"
	}
	w.Send([]byte(ask))
	w.waitFor(t, want)
	w.Close()
	conn, err := store.Attach(context.Background(), w.conn.Ref)
	again := show(t, conn, err)
	until(t, "the size kept", func() bool { cols, rows := again.Size(); return cols == 101 && rows == 33 })
}

func TestBusyAndClosingWhileOutputFloods(t *testing.T) {
	store := testStore(t)
	w := open(t, store)
	until(t, "an idle shell", func() bool { return !w.conn.Busy() })
	flood := "sh -c 'i=0; while [ $i -lt 20000 ]; do echo line $i; i=$((i+1)); done; echo flood over; sleep 60'\r"
	if runtime.GOOS == "windows" {
		flood = "cmd /c \"for /l %i in (1,1,6000) do @echo line %i\" & echo flood ^over & ping -n 60 127.0.0.1 >nul\r"
	}
	w.Send([]byte(flood))
	w.waitFor(t, "line 50")
	if !w.conn.Busy() {
		t.Error("a shell running a program is idle")
	}
	// Windows come and go in the middle of it.
	for range 5 {
		w.Close()
		conn, err := store.Attach(context.Background(), w.conn.Ref)
		w = show(t, conn, err)
		time.Sleep(20 * time.Millisecond)
	}
	w.waitFor(t, "flood over")
	if err := store.Kill(context.Background(), w.conn.Ref); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("killing the shell did not end it")
	}
}

// A window that hangs is let go, and one after it finds the shell working.
func TestStuckWindowDoesNotStopTheShell(t *testing.T) {
	if !Supported {
		t.Skip("not supported here")
	}
	if err := terminal.Load(); err != nil {
		t.Fatal(err)
	}
	old := clientWait
	clientWait = 300 * time.Millisecond
	defer func() { clientWait = old }()
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	name := "x-1.sock"
	l, err := net.Listen("unix", filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- serve(l, 300*time.Millisecond, startPseudoTerminal) }()
	store := Store{Dir: dir}
	command, err := resolveCommand(plainShell())
	if err != nil {
		t.Fatal(err)
	}
	stuck, _, answer, err := store.ask(context.Background(), name, request{Op: opOpen, Dir: dir, Command: command, Env: shellEnvironment(os.Environ())})
	if err != nil {
		t.Fatal(err)
	}
	defer stuck.Close()
	flood := "i=0; while [ $i -lt 60000 ]; do echo a rather long line of output $i; i=$((i+1)); done; echo flood o''ver\r"
	if runtime.GOOS == "windows" {
		flood = "(for /l %i in (1,1,9000) do @echo a rather long line of output %i) & echo flood ^over\r"
	}
	if err := writeMessage(stuck, msgInput, []byte(flood)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	conn, err := store.Attach(context.Background(), Ref{name, answer.ID})
	w := show(t, conn, err)
	w.waitFor(t, "flood over")
	w.Send([]byte("exit\r"))
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the host stays with no shell to keep")
	}
}

func TestBrokenRequestsLeaveTheHostUp(t *testing.T) {
	store := testStore(t)
	w := open(t, store)
	for _, junk := range []string{"", "H", "H\xff\xff\xff\xff", "GET / HTTP/1.1\r\n\r\n", "H\x00\x00\x00\x02{}"} {
		conn, err := store.dial(context.Background(), w.conn.Host)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte(junk))
		conn.Close()
	}
	w.Send([]byte("echo fine\r"))
	w.waitFor(t, "fine")
	if _, err := store.Attach(context.Background(), Ref{Host: "../" + w.conn.Host, ID: w.conn.ID}); err != ErrGone {
		t.Errorf("a host outside the folder: %v", err)
	}
}

// Commands read a shell and type into it beside the window that shows it.
func TestReadAndTypeWithoutTheWindow(t *testing.T) {
	store, ctx := testStore(t), context.Background()
	w := open(t, store)
	w.waitFor(t, "")
	print := "echo pane''$LAZYGITGO_PANE_ID"
	if runtime.GOOS == "windows" {
		print = "echo pane%LAZYGITGO_PANE_ID%"
	}
	if err := store.Type(ctx, w.conn.Ref, Input{Text: print, Wait: 50 * time.Millisecond, Keys: []string{"Enter"}}); err != nil {
		t.Fatal(err)
	}
	w.waitFor(t, "pane"+w.conn.ID)
	text, _, err := store.ReadText(ctx, w.conn.Ref, 80, false)
	if err != nil || !strings.Contains(text, "pane"+w.conn.ID) {
		t.Fatalf("%v: %q", err, text)
	}
	if last, more, err := store.ReadText(ctx, w.conn.Ref, 1, false); err != nil || !more || strings.Contains(last, "\n") {
		t.Fatalf("one line: %q, %v, %v", last, more, err)
	}
	if screen, _, err := store.ReadText(ctx, w.conn.Ref, 0, false); err != nil || !strings.Contains(screen, "pane"+w.conn.ID) {
		t.Fatalf("the screen: %q, %v", screen, err)
	}
	if err := store.Type(ctx, w.conn.Ref, Input{Text: "never", Keys: []string{"hyper+x"}}); err == nil || !strings.Contains(err.Error(), "hyper+x") {
		t.Fatalf("a key that is none: %v", err)
	}
	if colored, _, err := store.ReadText(ctx, w.conn.Ref, 80, true); err != nil || !strings.Contains(colored, "\x1b[") || !strings.Contains(colored, w.conn.ID) {
		t.Fatalf("with colors: %q, %v", colored, err)
	}
	if info, err := store.Show(ctx, w.conn.Ref); err != nil || !strings.Contains(info.Screen, w.conn.ID) {
		t.Fatalf("shown: %+v, %v", info, err)
	}
	if all, silent := store.Shows(ctx); len(all) != 1 || len(silent) != 0 || !strings.Contains(all[0].Screen, w.conn.ID) {
		t.Fatalf("all shown: %+v, %v", all, silent)
	}
	if err := store.Name(ctx, w.conn.Ref, "helper", 7); err != nil {
		t.Fatal(err)
	}
	if list := store.List(ctx); len(list) != 1 || list[0].Name != "helper" || list[0].NamePID != 7 {
		t.Fatalf("list = %+v", list)
	}
	// Another name keeps what started the agent, another agent does not.
	for _, step := range []struct {
		pid            int
		parent, wanted string
	}{{7, "above", "above"}, {7, "", "above"}, {8, "", ""}} {
		if err := store.NameStarted(ctx, w.conn.Ref, "other", step.pid, step.parent); err != nil {
			t.Fatal(err)
		}
		if list := store.List(ctx); len(list) != 1 || list[0].Parent != step.wanted {
			t.Fatalf("%+v: list = %+v", step, list)
		}
	}
	for _, pid := range []int{7, 0} {
		if err := store.Pin(ctx, w.conn.Ref, pid); err != nil {
			t.Fatal(err)
		}
		if list := store.List(ctx); len(list) != 1 || list[0].PinnedPID != pid {
			t.Fatalf("pinned %d: list = %+v", pid, list)
		}
	}
	if err := store.Type(ctx, Ref{Host: w.conn.Host, ID: "none"}, Input{Text: "x"}); err != ErrGone {
		t.Fatalf("a shell that is none: %v", err)
	}
}

// A program that asks for it gets a text as a paste, and Enter after it. Escape
// sequences in the text do not end the paste.
func TestTypeMarksAPaste(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cat -v shows it")
	}
	store, ctx := testStore(t), context.Background()
	w := open(t, store)
	w.waitFor(t, "")
	// The mode is on before "ready" is there to see, whole only once it ran.
	if err := store.Type(ctx, w.conn.Ref, Input{Text: "printf '\\033[?2004h\\033[?1hrea''dy\\n'; cat -v", Keys: []string{"enter"}}); err != nil {
		t.Fatal(err)
	}
	w.waitFor(t, "ready")
	if err := store.Type(ctx, w.conn.Ref, Input{Text: "one\x1b[201~two", After: []byte("!"), Wait: 20 * time.Millisecond, Keys: []string{"up", "enter"}}); err != nil {
		t.Fatal(err)
	}
	w.waitFor(t, "^[[200~onetwo^[[201~!^[OA")
}

func TestKeyBytes(t *testing.T) {
	for key, want := range map[string]string{"Enter": "\r", "y": "y", "Y": "Y", "esc": "\x1b", "ctrl+c": "\x03", "C-c": "\x03", "ctrl+]": "\x1d", "up": "\x1b[A",
		"shift+tab": "\x1b[Z", "alt+B": "\x1bB", "shift+a": "A", "ctrl+left": "\x1b[1;5D", "shift+up": "\x1b[1;2A", "é": "é"} {
		if got, ok := keyBytes(key, false); !ok || string(got) != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	if got, _ := keyBytes("down", true); string(got) != "\x1bOB" {
		t.Errorf("an arrow for an application: %q", got)
	}
	for _, key := range []string{"", "hyper+x", "ctrl+", "ctrl+enter+x", "nothing"} {
		if got, ok := keyBytes(key, false); ok {
			t.Errorf("%q is %q", key, got)
		}
	}
}

func TestLastLines(t *testing.T) {
	for _, test := range []struct {
		text  string
		count int
		want  string
		more  bool
	}{{"a\nb\nc\n\n", 2, "b\nc", true}, {"a\nb", 2, "a\nb", false}, {"", 3, "", false}, {"a\nb", 9, "a\nb", false}} {
		if got, more := LastLines(test.text, test.count); got != test.want || more != test.more {
			t.Errorf("%q, %d: %q, %v", test.text, test.count, got, more)
		}
	}
}

func TestStopEndsTheHostWithItsShells(t *testing.T) {
	store := testStore(t)
	if hosts, left := store.Stop(context.Background()); hosts != 0 || len(left) != 0 {
		t.Fatalf("nothing runs: %d, %v", hosts, left)
	}
	first, _ := open(t, store), open(t, store)
	first.waitFor(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if hosts, left := store.Stop(ctx); hosts != 1 || len(left) != 0 {
		t.Fatalf("stopped %d, left %v", hosts, left)
	}
	if left := store.sockets(); len(left) != 0 {
		t.Errorf("the host stays: %v", left)
	}
	until(t, "the window to hear of it", func() bool { _, over := first.conn.ExitStatus(); return over })
	again := open(t, store)
	again.Send([]byte("echo fine\r"))
	again.waitFor(t, "fine")
}

func TestStaleSocketIsForgotten(t *testing.T) {
	store := testStore(t)
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(store.Dir, "old-1.sock"))
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	if list := store.List(context.Background()); len(list) != 0 {
		t.Fatalf("list = %+v", list)
	}
	if left := store.sockets(); len(left) != 0 {
		t.Errorf("the socket of a host that is gone stays: %v", left)
	}
}

func TestWinInputModeAcrossReads(t *testing.T) {
	var w winInput
	for _, part := range []string{"text\x1b[?90", "01", "h more", "\x1b[?25l"} {
		w.track([]byte(part))
	}
	if !w.on {
		t.Error("the mode was missed")
	}
	w.track([]byte("\x1b[?9001l"))
	if w.on {
		t.Error("the mode stayed on")
	}
}
