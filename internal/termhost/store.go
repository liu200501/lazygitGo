package termhost

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
)

const (
	// Command is the argument that makes the app a host, followed by a socket.
	Command = "terminal-host"
	// startCommand has the process that is given it start the host and end.
	startCommand = "terminal-host-start"
	// askWait bounds a question to a host, and startWait a new host's start.
	askWait            = 2 * time.Second
	startWait          = 10 * time.Second
	libraryEnvironment = "MYGO_GHOSTTY_VT"
	// A host that refuses so often, with so long between, has ended.
	refusedTries = 4
	refusedRest  = 100 * time.Millisecond
)

// IdleWait is how long a host without shells stays, for the next one.
var IdleWait = 10 * time.Second

// Store is a folder that hosts have their sockets in. The folder belongs to the
// user alone, and who cannot write in it cannot reach a shell.
type Store struct {
	Dir string
	// past is the shell that the next one opened follows (After).
	past string
}

// starting has one shell at a time look for a host, so that two do not each
// start one.
var starting sync.Mutex

// unusable are the folders whose sockets cannot be reached, with the reason: a
// host for them would only be waited for. starting guards it.
var unusable = map[string]error{}

func (s Store) sockets() []string {
	entries, _ := os.ReadDir(s.Dir)
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".sock") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func (s Store) dial(ctx context.Context, name string) (net.Conn, error) {
	if name != filepath.Base(name) || !strings.HasSuffix(name, ".sock") {
		return nil, ErrGone
	}
	path := filepath.Join(s.Dir, name)
	dialer := net.Dialer{Timeout: askWait}
	for try := 1; ; try++ {
		conn, err := dialer.DialContext(ctx, "unix", path)
		if err == nil {
			return conn, nil
		}
		if _, missing := os.Lstat(path); errors.Is(missing, os.ErrNotExist) {
			return nil, ErrGone
		}
		if !refused(err) || ctx.Err() != nil {
			return nil, err
		}
		if try == refusedTries {
			// Its host ended without tidying up.
			_ = os.Remove(path)
			return nil, ErrGone
		}
		// A host that many ask at once refuses some too.
		time.Sleep(refusedRest)
	}
}

// ask sends a request and reads the reply, leaving the connection open.
func (s Store) ask(ctx context.Context, name string, ask request) (net.Conn, *bufio.Reader, reply, error) {
	conn, err := s.dial(ctx, name)
	if err != nil {
		return nil, nil, reply{}, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(askWait))
	in := bufio.NewReaderSize(conn, outputChunk)
	var answer reply
	if err = writeJSON(conn, ask); err == nil {
		err = readJSON(in, &answer)
	}
	switch {
	case err != nil:
	case answer.Gone:
		err = ErrGone
	case answer.Error != "":
		err = errors.New(answer.Error)
	}
	if err != nil {
		conn.Close()
		return nil, nil, answer, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, in, answer, nil
}

// List is every shell the hosts keep.
func (s Store) List(ctx context.Context) []Info {
	all, _ := s.Read(ctx)
	return all
}

// Read is List that also names the hosts that did not answer, whose shells may
// still run.
func (s Store) Read(ctx context.Context) (all []Info, silent []string) {
	_, all, silent = s.Hosts(ctx)
	return all, silent
}

func (s Store) list(ctx context.Context, host string, screens []string) ([]Info, error) {
	conn, _, answer, err := s.ask(ctx, host, request{Op: opList, Quick: true, Screens: screens})
	if err != nil {
		return nil, err
	}
	conn.Close()
	for i := range answer.Sessions {
		answer.Sessions[i].Host = host
	}
	return answer.Sessions, nil
}

// Screens is the text that some shells show, without those that cannot be read.
func (s Store) Screens(ctx context.Context, shells []Ref) map[Ref]string {
	hosts := map[string][]string{}
	for _, ref := range shells {
		hosts[ref.Host] = append(hosts[ref.Host], ref.ID)
	}
	screens := map[Ref]string{}
	var mu sync.Mutex
	var asked sync.WaitGroup
	for host, ids := range hosts {
		asked.Go(func() {
			sessions, _ := s.list(ctx, host, ids)
			mu.Lock()
			defer mu.Unlock()
			for _, info := range sessions {
				if !info.Silent && slices.Contains(ids, info.ID) {
					screens[info.Ref] = info.Screen
				}
			}
		})
	}
	asked.Wait()
	return screens
}

// Kill ends a shell and what it runs. One that is gone is no error.
func (s Store) Kill(ctx context.Context, ref Ref) error {
	conn, _, _, err := s.ask(ctx, ref.Host, request{Op: opKill, ID: ref.ID})
	s.forgetHistory(ref.ID)
	if errors.Is(err, ErrGone) {
		return nil
	}
	if err == nil {
		conn.Close()
	}
	return err
}

// Stop ends every host with all its shells, and returns once they are gone: how
// many hosts there were, and which did not answer or end in time.
func (s Store) Stop(ctx context.Context) (hosts int, left []string) {
	var mu sync.Mutex
	var asked sync.WaitGroup
	for _, name := range s.sockets() {
		asked.Go(func() {
			err := s.stop(ctx, name)
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, ErrGone) {
				return
			}
			hosts++
			if err != nil {
				left = append(left, name)
			}
		})
	}
	asked.Wait()
	slices.Sort(left)
	return hosts, left
}

func (s Store) stop(ctx context.Context, name string) error {
	conn, _, _, err := s.ask(ctx, name, request{Op: opStop})
	gone := func() (bool, error) {
		_, err := os.Lstat(filepath.Join(s.Dir, name))
		return errors.Is(err, os.ErrNotExist), nil
	}
	if err == nil {
		conn.Close()
	} else {
		// A host of an older version knows no such request. It ends by itself
		// some time after its last shell.
		shells, listed := s.list(ctx, name, nil)
		if listed != nil {
			return listed
		}
		for _, info := range shells {
			if err := s.Kill(ctx, info.Ref); err != nil {
				return err
			}
		}
		gone = func() (bool, error) {
			shells, err := s.list(ctx, name, nil)
			if errors.Is(err, ErrGone) {
				return true, nil
			}
			return len(shells) == 0, err
		}
	}
	for {
		if over, err := gone(); over || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// Path is where a host's socket is.
func (s Store) Path(host string) string { return filepath.Join(s.Dir, host) }

// Hosts are the hosts that answer, with their shells.
func (s Store) Hosts(ctx context.Context) (hosts []string, shells []Info, silent []string) {
	type found struct {
		sessions []Info
		err      error
	}
	names := s.sockets()
	all := make([]found, len(names))
	var asked sync.WaitGroup
	for i, name := range names {
		// One that does not answer holds up no other.
		asked.Go(func() { all[i].sessions, all[i].err = s.list(ctx, name, nil) })
	}
	asked.Wait()
	for i, name := range names {
		switch err := all[i].err; {
		case err == nil:
			hosts = append(hosts, name)
			shells = append(shells, all[i].sessions...)
		case !errors.Is(err, ErrGone):
			silent = append(silent, name)
		}
	}
	return hosts, shells, silent
}

// Attach connects to a shell, taking it from any window that shows it.
func (s Store) Attach(ctx context.Context, ref Ref) (*Conn, error) {
	conn, in, answer, err := s.ask(ctx, ref.Host, request{Op: opAttach, ID: ref.ID})
	if err != nil {
		return nil, err
	}
	return newConn(conn, in, ref, answer), nil
}

// Prepare starts this version's host ahead of the first shell, which would wait
// for its copy and for the system to look the copy through. Unused, the host
// ends by itself.
func (s Store) Prepare(ctx context.Context) error {
	starting.Lock()
	defer starting.Unlock()
	build, err := s.build()
	if err != nil || s.hosted(build) {
		return err
	}
	_, err = s.spawn(ctx, build)
	return err
}

// Open starts a program, the user's shell when command is empty, in dir for the
// repository root, in this app's host, which it starts if there is none.
func (s Store) Open(ctx context.Context, root, dir string, command []string) (*Conn, error) {
	return s.open(ctx, root, dir, command, len(command) == 0)
}

// OpenShell is Open for a shell the user chose, started as their own is.
func (s Store) OpenShell(ctx context.Context, root, dir string, shell []string) (*Conn, error) {
	return s.open(ctx, root, dir, shell, true)
}

func (s Store) open(ctx context.Context, root, dir string, command []string, login bool) (*Conn, error) {
	command, err := resolveCommand(command)
	if err != nil {
		return nil, err
	}
	ask := request{Op: opOpen, Root: root, Dir: dir, Command: command, Login: login, Past: s.past, Env: append(MarkShell(shellEnvironment(os.Environ())), agents.ReportsVariable+"="+s.Reports())}
	if login {
		ask.Command, ask.Env = ReportFolder(ask.Command, ask.Env)
	}
	_ = os.MkdirAll(s.Reports(), 0o700)
	starting.Lock()
	defer starting.Unlock()
	build, err := s.build()
	if err != nil {
		return nil, err
	}
	for _, name := range s.sockets() {
		if !strings.HasPrefix(name, build+"-") {
			continue
		}
		if conn, in, answer, err := s.ask(ctx, name, ask); err == nil {
			return newConn(conn, in, Ref{Host: name, ID: answer.ID}, answer), nil
		}
	}
	name, err := s.spawn(ctx, build)
	if err != nil {
		return nil, fmt.Errorf("start the background terminal process: %w", err)
	}
	conn, in, answer, err := s.ask(ctx, name, ask)
	if err != nil {
		return nil, err
	}
	return newConn(conn, in, Ref{Host: name, ID: answer.ID}, answer), nil
}

// resolveCommand finds the program as this process sees it, whose PATH may be
// newer than the host's.
func resolveCommand(command []string) ([]string, error) {
	if len(command) == 0 {
		return defaultShell()
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return nil, err
	}
	return append([]string{path}, command[1:]...), nil
}

func shellEnvironment(environment []string) []string {
	own := OwnVariables()
	kept := make([]string, 0, len(environment)+len(own)+2)
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		told := slices.ContainsFunc(own, func(entry string) bool { return strings.HasPrefix(entry, name+"=") })
		if !told && !foreign(name) && name != ProgramVariable && name != agents.ReportsVariable {
			kept = append(kept, entry)
		}
	}
	if program, err := os.Executable(); err == nil {
		kept = append(kept, ProgramVariable+"="+program)
	}
	kept = append(kept, own...)
	if runtime.GOOS != "windows" && os.Getenv("LANG") == "" && os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" {
		kept = append(kept, "LANG=en_US.UTF-8")
	}
	return kept
}

// build names this version of the app, as its file's size and time tell it.
func (s Store) build() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	info, err := os.Stat(executable)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%d %s %d %d", protocolVersion, executable, info.Size(), info.ModTime().UnixNano()))
	return hex.EncodeToString(sum[:4]), nil
}

// maxSocketPath is the longest socket path every system takes, its end included.
const maxSocketPath = 103

// spawn starts a host.
func (s Store) spawn(ctx context.Context, build string) (string, error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", err
	}
	if err := unusable[s.Dir]; err != nil {
		return "", err
	}
	executable, library, err := s.install(build)
	if err != nil {
		return "", err
	}
	var id [3]byte
	_, _ = rand.Read(id[:])
	name := build + "-" + hex.EncodeToString(id[:]) + ".sock"
	if path := filepath.Join(s.Dir, name); len(path) > maxSocketPath {
		return "", fmt.Errorf("the path %s is too long for a socket", path)
	}
	log := s.openLog(name)
	if log != nil {
		defer log.Close()
	}
	command := exec.Command(executable, Command, filepath.Join(s.Dir, name))
	// Not the repository's folder, which it would keep from being removed.
	command.Dir = s.Dir
	command.Env = append(os.Environ(), libraryEnvironment+"="+library)
	if log != nil {
		command.Stderr = log
	}
	process, err := startDetached(command)
	if err != nil {
		return "", err
	}
	exited := make(chan string, 1)
	go func() {
		state, err := process.Wait()
		if err != nil {
			exited <- err.Error()
			return
		}
		exited <- state.String()
	}()
	limit := time.After(startWait)
	for {
		if _, err := os.Lstat(filepath.Join(s.Dir, name)); err == nil {
			if conn, err := s.dial(ctx, name); err == nil {
				conn.Close()
				return name, nil
			} else if socketsUnusable(err) {
				_ = process.Kill()
				unusable[s.Dir] = fmt.Errorf("sockets do not work in %s: %w", s.Dir, err)
				return "", unusable[s.Dir]
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case how := <-exited:
			return "", fmt.Errorf("it ended at once: %s", how)
		case <-limit:
			_ = process.Kill()
			return "", errors.New("it did not answer in time")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// install says what to start a host from. Windows locks a running program's
// file, which would keep an update from replacing the app: there it is a copy in
// a folder of its own, and copies no host runs any more are removed. Elsewhere
// the app's own file serves, as a running program keeps the one it started from;
// only the emulators' process may start after an update, and has its files kept.
func (s Store) install(build string) (executable, library string, err error) {
	source, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	librarySource, err := terminal.LibraryPath()
	if err != nil {
		return "", "", err
	}
	bin := filepath.Join(s.Dir, "bin")
	folder := filepath.Join(bin, build)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", "", err
	}
	executable = filepath.Join(folder, screensProgram+filepath.Ext(source))
	library = filepath.Join(folder, filepath.Base(librarySource))
	switch runtime.GOOS {
	case "windows":
		if err := copyOnce(source, executable); err != nil {
			return "", "", err
		}
	case "darwin":
		// The app's own stays the host: macOS gives permissions by the file.
		if _, err := os.Stat(executable); err != nil && os.Link(source, executable) != nil {
			_ = copyOnce(source, executable)
		}
		executable = source
	default:
		// Linux starts a program again from its file even once that is gone.
		executable = source
	}
	if err := copyOnce(librarySource, library); err != nil {
		return "", "", err
	}
	installConsoles(filepath.Dir(source), folder)
	entries, _ := os.ReadDir(bin)
	for _, entry := range entries {
		if entry.Name() == build || s.hosted(entry.Name()) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(bin, entry.Name()))
	}
	return executable, library, nil
}

// hosted reports whether a version of the app still has a socket.
func (s Store) hosted(build string) bool {
	for _, name := range s.sockets() {
		if strings.HasPrefix(name, build+"-") {
			return true
		}
	}
	return false
}

// copyOnce copies a file unless it is there. It appears whole or not at all.
func copyOnce(from, to string) error {
	if _, err := os.Stat(to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), "copy-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Chmod(0o700)
	}
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return os.Rename(out.Name(), to)
}

// Run is the host's process, when args ask for one.
func Run(args []string) (code int, handled bool) {
	if len(args) == 3 && args[0] == startCommand && args[1] == Command {
		return passOn(args[1:]), true
	}
	if len(args) == 1 && args[0] == screensCommand {
		ignoreHangups()
		if err := runScreens(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "lazygitGo terminals:", err)
			return 1, true
		}
		return 0, true
	}
	if len(args) != 2 || args[0] != Command {
		return 0, false
	}
	ignoreHangups()
	HeedInterrupts()
	screenLibrary = os.Getenv(libraryEnvironment)
	// The shells are given their environment by the window; what else starts
	// here has no use for this.
	_ = os.Unsetenv(libraryEnvironment)
	rememberProgram()
	l, err := net.Listen("unix", args[1])
	if err == nil {
		err = serve(l, IdleWait, startPseudoTerminal)
		_ = os.Remove(args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lazygitGo terminals:", err)
		return 1, true
	}
	return 0, true
}
