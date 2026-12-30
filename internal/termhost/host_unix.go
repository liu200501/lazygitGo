//go:build !windows

package termhost

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// Supported says whether shells can be kept here.
const Supported = runtime.GOOS == "linux" || runtime.GOOS == "darwin"

func refused(err error) bool { return errors.Is(err, unix.ECONNREFUSED) }

// defaultShell is the user's login shell.
func defaultShell() ([]string, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		}
	}
	path, err := exec.LookPath(shell)
	if err != nil {
		return nil, err
	}
	return []string{path}, nil
}

// startDetached starts the host in a session of its own, which the end of this
// process, or of the terminal it was started from, does not reach.
func startDetached(command *exec.Cmd) (*os.Process, error) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err := command.Start()
	return command.Process, err
}

// passOn has nothing to do: only Windows needs a process between.
func passOn([]string) int { return 1 }

// socketsUnusable has no such folder here.
func socketsUnusable(error) bool { return false }

// installConsoles has nothing to do: only Windows has consoles.
func installConsoles(string, string) {}

// hideWindow has nothing to do here.
func hideWindow(*exec.Cmd) {}

// HeedInterrupts has nothing to do: a shell in a terminal sets Ctrl+C up itself.
func HeedInterrupts() {}

// ignoreHangups has the host outlive a hangup sent to it all the same. The
// signals are caught and not ignored, which the shells would inherit.
func ignoreHangups() {
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, unix.SIGHUP, unix.SIGINT)
	go func() {
		for range caught {
		}
	}()
}

// OutliveHangup has a command go on when the terminal it runs in ends.
func OutliveHangup() { ignoreHangups() }

// unixPTY is a program in a pseudo-terminal. It reads and writes the
// descriptor itself: the os package cannot wait on one everywhere, and a read
// it blocks in would keep the terminal open after Close.
type unixPTY struct {
	command *exec.Cmd
	exited  chan struct{}
	code    int
	reads   *drain

	// use is held shared by what uses the descriptors. Closing wakeWrite ends
	// their waits, for close to have it alone.
	use                 sync.RWMutex
	master              int
	wakeRead, wakeWrite int
	stop                sync.Once
	closed              bool
}

func startPseudoTerminal(l launch) (pseudoTerminal, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	defer master.Close()
	defer slave.Close()
	if err := pty.Setsize(master, windowSize(l.size)); err != nil {
		return nil, err
	}
	name := l.command[0]
	if l.login {
		name = "-" + filepath.Base(name)
	}
	command := &exec.Cmd{Path: l.command[0], Args: append([]string{name}, l.command[1:]...), Dir: l.dir, Env: l.env,
		Stdin: slave, Stdout: slave, Stderr: slave,
		// Its own session, whose terminal is descriptor 0.
		SysProcAttr: &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}}
	p := &unixPTY{command: command, exited: make(chan struct{}), reads: newDrain()}
	var wake [2]int
	syscall.ForkLock.RLock()
	p.master, err = unix.FcntlInt(master.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err == nil {
		if err = unix.Pipe(wake[:]); err != nil {
			unix.Close(p.master)
		} else {
			unix.CloseOnExec(wake[0])
			unix.CloseOnExec(wake[1])
		}
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	p.wakeRead, p.wakeWrite = wake[0], wake[1]
	if err = unix.SetNonblock(p.master, true); err == nil {
		err = command.Start()
	}
	if err != nil {
		p.close()
		return nil, err
	}
	go p.wait()
	return p, nil
}

func windowSize(s size) *pty.Winsize {
	side := func(n int) uint16 { return uint16(max(0, min(n, 0xFFFF))) }
	return &pty.Winsize{Cols: side(s.cols), Rows: side(s.rows), X: side(s.cols * s.cellW), Y: side(s.rows * s.cellH)}
}

func (p *unixPTY) wait() {
	err := p.command.Wait()
	p.code = p.command.ProcessState.ExitCode()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			p.code = 128 + int(status.Signal())
		}
	}
	close(p.exited)
	// What the program wrote last is still to be read. Then hang up what it
	// left behind with the terminal, as terminals do.
	p.reads.rest()
	p.close()
}

// close hangs up what has the terminal.
func (p *unixPTY) close() {
	p.stop.Do(func() {
		unix.Close(p.wakeWrite)
		p.use.Lock()
		defer p.use.Unlock()
		p.closed = true
		unix.Close(p.master)
		unix.Close(p.wakeRead)
	})
}

// ready waits for the terminal to take or have something. It is false once the
// terminal closes; use is held.
func (p *unixPTY) ready(write bool) bool {
	woken, err := waitReady(p.master, p.wakeRead, write)
	return err == nil && !woken
}

func waits(err error) bool { return errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) }

func (p *unixPTY) Read(b []byte) (int, error) { return p.reads.read(p.read, b) }

func (p *unixPTY) read(b []byte) (int, error) {
	p.use.RLock()
	defer p.use.RUnlock()
	for !p.closed {
		n, err := unix.Read(p.master, b)
		if n > 0 {
			return n, nil
		}
		if err == nil || !waits(err) {
			break // the last program with the terminal has closed it
		}
		if !p.ready(false) {
			break
		}
	}
	return 0, io.EOF
}

func (p *unixPTY) Write(b []byte) (int, error) {
	p.use.RLock()
	defer p.use.RUnlock()
	sent := 0
	for sent < len(b) {
		if p.closed {
			return sent, os.ErrClosed
		}
		n, err := unix.Write(p.master, b[sent:])
		if n > 0 {
			sent += n
		}
		if err == nil {
			continue
		}
		if !waits(err) {
			return sent, err
		}
		if !p.ready(true) {
			return sent, os.ErrClosed
		}
	}
	return sent, nil
}

func (p *unixPTY) Resize(s size) error {
	p.use.RLock()
	defer p.use.RUnlock()
	if p.closed {
		return os.ErrClosed
	}
	to := windowSize(s)
	return unix.IoctlSetWinsize(p.master, unix.TIOCSWINSZ, &unix.Winsize{Row: to.Rows, Col: to.Cols, Xpixel: to.X, Ypixel: to.Y})
}

// Clear has nothing to do: a terminal here has no screen of its own.
func (p *unixPTY) Clear() {}

func (p *unixPTY) PID() int { return p.command.Process.Pid }

func (p *unixPTY) Busy() bool {
	group := p.foreground()
	return group != 0 && group != p.PID()
}

// foreground is the process group in the terminal's foreground, 0 when that
// cannot be told.
func (p *unixPTY) foreground() int {
	p.use.RLock()
	defer p.use.RUnlock()
	if p.closed {
		return 0
	}
	group, err := unix.IoctlGetInt(p.master, unix.TIOCGPGRP)
	if err != nil {
		return 0
	}
	return group
}

// stopWait is how long programs have to end once they were hung up.
const stopWait = 2 * time.Second

// Stop hangs up the terminal, and kills what goes on in it all the same: a shell
// that ignores the hangup, and its jobs, which have process groups of their own.
// What was taken off the terminal is left alone (terminalJobs).
func (p *unixPTY) Stop() {
	stopping.Add(1)
	go func() {
		defer stopping.Add(-1)
		var jobs []int
		select {
		case <-p.exited:
			// The shell ended by itself, and left behind what it meant to.
		default:
			jobs = terminalJobs(p.PID(), p.foreground())
		}
		p.close()
		over := time.After(stopWait)
		select {
		case <-p.exited:
		case <-over:
			_ = unix.Kill(-p.PID(), unix.SIGKILL)
			killJobs(p.PID(), jobs)
			return
		}
		for jobsLeft(jobs) {
			select {
			case <-over:
				killJobs(p.PID(), jobs)
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
}

func (p *unixPTY) ExitCode() int {
	select {
	case <-p.exited:
		return p.code
	case <-time.After(5 * time.Second):
		return -1
	}
}
