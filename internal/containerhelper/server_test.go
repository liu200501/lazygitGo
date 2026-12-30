//go:build linux || darwin

package containerhelper_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/containerhelper"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

// connect runs the helper in this process over a pipe and reaches it with the
// client the app uses.
func connect(t *testing.T) *sshworkspace.Client {
	t.Helper()
	// Buffered pipes, as an exec's are: both ends of SSH write first.
	serverIn, clientOut := pipe(t)
	clientIn, serverOut := pipe(t)
	served := make(chan error, 1)
	go func() { served <- containerhelper.Serve(containerhelper.Stdio(serverIn, serverOut)) }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := sshworkspace.NewStreamClient(ctx, containerhelper.Stdio(clientIn, clientOut), sshworkspace.Profile{ID: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = clientOut.Close()
		select {
		case <-served:
		case <-time.After(10 * time.Second):
			t.Error("the helper did not stop with its connection")
		}
	})
	return client
}

func pipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	return read, write
}

func TestHelperRunsCommands(t *testing.T) {
	client := connect(t)
	ctx := context.Background()
	dir := t.TempDir()

	result, err := client.Run(ctx, dir, "sh", "-c", "pwd; echo oops >&2")
	if err != nil || !strings.Contains(string(result.Output), filepath.Base(dir)) || !strings.Contains(string(result.Output), "oops") {
		t.Fatalf("run: %q %v", result.Output, err)
	}
	if result, err = client.Run(ctx, "", "sh", "-c", "exit 7"); result.ExitCode != 7 || err == nil {
		t.Errorf("exit code = %d, %v", result.ExitCode, err)
	}
	result, err = client.RunWithEnv(ctx, "", map[string]string{"HELPER_VALUE": "a b"}, "sh", "-c", `printf %s "$HELPER_VALUE"`)
	if err != nil || string(result.Output) != "a b" {
		t.Errorf("environment: %q %v", result.Output, err)
	}
	var out bytes.Buffer
	large := bytes.Repeat([]byte("0123456789abcdef"), 1<<18)
	if _, err = client.RunStreaming(ctx, sshworkspace.ExecOptions{Stdin: bytes.NewReader(large), Stdout: &out}, "cat"); err != nil || !bytes.Equal(out.Bytes(), large) {
		t.Errorf("stdin to stdout: %d of %d bytes, %v", out.Len(), len(large), err)
	}
	// Commands that end at once, many at a time: none may be lost.
	var group sync.WaitGroup
	for range 80 {
		group.Go(func() {
			if result, err := client.Run(ctx, "", "echo", "ok"); err != nil || string(result.Output) != "ok\n" {
				t.Errorf("parallel: %q %v", result.Output, err)
			}
		})
	}
	group.Wait()
}

func TestHelperStopsACanceledCommand(t *testing.T) {
	client := connect(t)
	marker := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		// The command's child must end with it.
		_, err := client.Run(ctx, "", "sh", "-c", "sleep 60 & echo $! > "+sshworkspace.ShellQuote(marker)+"; wait")
		done <- err
	}()
	var pid int
	for deadline := time.Now().Add(10 * time.Second); pid == 0; time.Sleep(20 * time.Millisecond) {
		if data, err := os.ReadFile(marker); err == nil {
			pid = atoi(strings.TrimSpace(string(data)))
		}
		if time.Now().After(deadline) {
			t.Fatal("the command did not start")
		}
	}
	cancel()
	<-done
	for deadline := time.Now().Add(10 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the canceled command's child is still running")
		}
	}
}

func atoi(s string) (n int) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func TestHelperFilesAndTerminal(t *testing.T) {
	client := connect(t)
	dir := t.TempDir()
	name := filepath.Join(dir, "sub", "file.txt")
	if err := client.MkdirAll(filepath.Dir(name)); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"first", "second"} {
		if err := client.WriteFileAtomic(name, []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	data, err := client.ReadFile(name)
	if err != nil || string(data) != "second" {
		t.Fatalf("read back %q %v", data, err)
	}
	entries, err := client.ReadDirFast(context.Background(), dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Errorf("listing: %v %v", entries, err)
	}

	terminal, err := client.OpenTerminal(context.Background(), sshworkspace.TerminalOptions{
		Columns: 91, Rows: 17, Command: "stty size; printf 'TERM=%s\\n' \"$TERM\"",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	output, _ := io.ReadAll(net.Conn(terminal))
	if !strings.Contains(string(output), "17 91") || !strings.Contains(string(output), "TERM=xterm-256color") {
		t.Errorf("terminal output %q", output)
	}
}

// A job in the background has a process group of its own, and still ends with
// the terminal it was started in.
func TestHelperEndsBackgroundJobsWithTheirTerminal(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	client := connect(t)
	marker := filepath.Join(t.TempDir(), "pid")
	terminal, err := client.OpenTerminal(context.Background(), sshworkspace.TerminalOptions{
		Columns: 80, Rows: 24, Command: "exec " + bash + " --norc --noprofile -i",
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, terminal) }()
	if _, err := io.WriteString(terminal, "sleep 60 & echo $! > "+sshworkspace.ShellQuote(marker)+"\n"); err != nil {
		t.Fatal(err)
	}
	pid := 0
	for deadline := time.Now().Add(10 * time.Second); pid == 0; time.Sleep(20 * time.Millisecond) {
		if data, err := os.ReadFile(marker); err == nil {
			pid = atoi(strings.TrimSpace(string(data)))
		}
		if time.Now().After(deadline) {
			t.Fatal("the job did not start")
		}
	}
	_ = terminal.Close()
	for deadline := time.Now().Add(10 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the job is still running")
		}
	}
}

func TestHelperForwardsToWhatItCanReach(t *testing.T) {
	client := connect(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// Answers only once the other side has said it all.
		asked, _ := io.ReadAll(conn)
		_, _ = conn.Write(append([]byte("heard "), asked...))
	}()
	conn, err := client.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("hello"))
	_ = conn.(interface{ CloseWrite() error }).CloseWrite()
	if answer, err := io.ReadAll(conn); err != nil || string(answer) != "heard hello" {
		t.Errorf("answer = %q, %v", answer, err)
	}
	_ = listener.Close()
	if _, err := client.DialContext(t.Context(), "tcp", listener.Addr().String()); !errors.Is(err, sshworkspace.ErrNotReachedFromThere) {
		t.Errorf("a closed port = %v", err)
	}
}
