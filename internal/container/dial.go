package container

import (
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/executil"
	"github.com/FleetingEcho/lazygitGo/internal/safego"
)

// The folders the helper may live in, tried in this order: one may be read
// only, or not allowed to run programs.
const folders = `/tmp "$HOME" /var/tmp /dev/shm`

// Dial copies the helper into a running container, unless it is there already,
// and starts it. The connection is the helper's input and output; closing it
// ends the helper and everything it started.
func Dial(ctx context.Context, engine, place, name string) (net.Conn, error) {
	if !ValidEngine(engine) || !ValidName(name) || place != "" && !ValidContext(place) {
		return nil, fmt.Errorf("invalid container %q of %q", name, engine)
	}
	path, ok := Find(engine)
	if !ok {
		return nil, fmt.Errorf("%s is not installed on this machine", engine)
	}
	return dial(ctx, target{engine: engine, path: path, name: name, line: func(input bool, command ...string) []string {
		line := []string{"exec", name}
		if input {
			line = []string{"exec", "-i", name}
		}
		return at(engine, place, append(line, command...)...)
	}})
}

// DialWSL is Dial for a WSL distribution, whose network is not always that of
// Windows.
func DialWSL(ctx context.Context, distribution string) (net.Conn, error) {
	return dial(ctx, target{engine: "WSL", path: "wsl.exe", name: distribution, line: func(_ bool, command ...string) []string {
		return append([]string{"--distribution", distribution, "--exec"}, command...)
	}})
}

// target is where the helper runs: line is the arguments of the program at path
// that run a command there, with input or without.
type target struct {
	engine, path, name string
	line               func(input bool, command ...string) []string
}

func dial(ctx context.Context, where target) (net.Conn, error) {
	program, err := install(ctx, where)
	if err != nil {
		return nil, err
	}
	command := exec.Command(where.path, where.line(true, program, "serve")...)
	executil.ConfigureBackgroundCommand(command)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := &tail{}
	command.Stderr = stderr
	command.WaitDelay = outputDelay
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("%s exec: %w", where.engine, err)
	}
	return &execConn{command: command, stdin: stdin, stdout: stdout, stderr: stderr}, nil
}

// install is the helper's path inside the container.
func install(ctx context.Context, where target) (string, error) {
	engine, path, name := where.engine, where.path, where.name
	machine, err := run(ctx, engine, path, nil, where.line(false, "/bin/sh", "-c", "uname -m")...)
	if err != nil {
		return "", fmt.Errorf("cannot run a command in %s, which needs to be running and have /bin/sh: %w", name, err)
	}
	architecture := ""
	switch strings.TrimSpace(machine) {
	case "x86_64", "amd64":
		architecture = "amd64"
	case "aarch64", "arm64":
		architecture = "arm64"
	default:
		return "", fmt.Errorf("containers on %q processors are not supported", strings.TrimSpace(machine))
	}
	program, err := helper(architecture)
	if err != nil {
		return "", err
	}
	// Only a copy this user owns is run: /tmp is shared.
	present := `for d in ` + folders + `; do p="$d/` + program.name + `"; ` +
		`if [ -O "$p" ] && "$p" version >/dev/null 2>&1; then echo "$p"; exit 0; fi; done`
	found, err := run(ctx, engine, path, nil, where.line(false, "/bin/sh", "-c", present)...)
	if err != nil {
		return "", err
	}
	if found = strings.TrimSpace(found); found != "" {
		return found, nil
	}
	// The input can be read once: it goes to the first folder that takes it
	// and is copied on from there if programs cannot run in that one.
	copyIn := `umask 077; set -C; have=; for d in ` + folders + `; do p="$d/` + program.name + `"; t="$p.$$"; ` +
		`if [ -z "$have" ]; then if (: >"$t") 2>/dev/null; then cat >>"$t" || exit 1; else continue; fi; ` +
		`else cp "$have" "$t" 2>/dev/null || continue; fi; ` +
		`chmod 700 "$t" && mv -f "$t" "$p" || continue; have="$p"; ` +
		`if "$p" version >/dev/null 2>&1; then echo "$p"; break; fi; done; ` +
		// A copy in a folder that runs no programs is of no use.
		`for d in ` + folders + `; do q="$d/` + program.name + `"; ` +
		`if [ "$q" != "$p" ] && [ -O "$q" ] && ! "$q" version >/dev/null 2>&1; then rm -f "$q"; fi; done; ` +
		`[ -n "$have" ] && "$have" version >/dev/null 2>&1 || { rm -f "$have"; exit 3; }`
	copied, err := run(ctx, engine, path, program.data, where.line(true, "/bin/sh", "-c", copyIn)...)
	if err != nil {
		return "", fmt.Errorf("copy the helper into %s, which needs a writable folder that runs programs: %w", name, err)
	}
	return strings.TrimSpace(copied), nil
}

// execConn is a running "exec -i" as a connection.
type execConn struct {
	command *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  *tail
	once    sync.Once
}

func (c *execConn) Read(p []byte) (int, error)  { return c.stdout.Read(p) }
func (c *execConn) Write(p []byte) (int, error) { return c.stdin.Write(p) }

// Close ends the helper's input, which ends the helper, and does not leave the
// engine's command behind.
func (c *execConn) Close() error {
	c.once.Do(func() {
		_ = c.stdin.Close()
		timer := time.AfterFunc(3*time.Second, func() { _ = c.command.Process.Kill() })
		go func() {
			defer safego.Recover()
			defer timer.Stop()
			// Drain what the helper still says, or it cannot exit.
			_, _ = io.Copy(io.Discard, c.stdout)
			_ = c.command.Wait()
		}()
	})
	return nil
}

// Complaint is what the engine or the helper wrote about a failure.
func (c *execConn) Complaint() string { return c.stderr.String() }

func (*execConn) LocalAddr() net.Addr              { return &net.UnixAddr{Name: "exec", Net: "unix"} }
func (*execConn) RemoteAddr() net.Addr             { return &net.UnixAddr{Name: "container", Net: "unix"} }
func (*execConn) SetDeadline(time.Time) error      { return nil }
func (*execConn) SetReadDeadline(time.Time) error  { return nil }
func (*execConn) SetWriteDeadline(time.Time) error { return nil }

// tail keeps the end of a long-lived process's error output.
type tail struct {
	mu   sync.Mutex
	text []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.text = append(t.text, p...)
	if len(t.text) > 4096 {
		t.text = append([]byte(nil), t.text[len(t.text)-4096:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.text))
}
