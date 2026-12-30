package termhost

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported says whether shells can be kept here.
const Supported = true

func refused(err error) bool { return errors.Is(err, windows.WSAECONNREFUSED) }

// socketsUnusable reports a folder Windows shows a program in place of the real
// one, where a socket can be made and not reached. An app that was started from
// a packaged one, such as its terminal, has its AppData shown that way.
func socketsUnusable(err error) bool { return errors.Is(err, windows.WSAEINVAL) }

// defaultShell is the shell the terminal plugin picks.
func defaultShell() ([]string, error) {
	for _, name := range []string{"pwsh.exe", "powershell.exe", os.Getenv("COMSPEC"), "cmd.exe"} {
		if name == "" {
			continue
		}
		if path, err := exec.LookPath(name); err == nil {
			return []string{path}, nil
		}
	}
	return nil, errors.New("no shell found")
}

// startDetached starts the host by a process that ends at once. Windows keeps no
// tree of processes but by the parent each one names: what ends this process
// with all below it, as mygo dev does for each new build, then finds no way to
// the host.
func startDetached(command *exec.Cmd) (*os.Process, error) {
	between := exec.Command(command.Path, append([]string{startCommand}, command.Args[1:]...)...)
	between.Dir, between.Env, between.Stderr = command.Dir, command.Env, command.Stderr
	between.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	in, err := between.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := between.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := between.Start(); err != nil {
		return nil, err
	}
	late := time.AfterFunc(startWait, func() { _ = between.Process.Kill() })
	defer late.Stop()
	var pid int
	var process *os.Process
	if _, err = fmt.Fscan(out, &pid); err == nil {
		process, err = os.FindProcess(pid)
	}
	// It has waited for this, so that the ID was still the host's.
	_ = in.Close()
	if ended := between.Wait(); err != nil {
		return nil, fmt.Errorf("it was not started: %w", errors.Join(err, ended))
	}
	return process, nil
}

// passOn is the process between: it starts the host, says which one it is, and
// ends when it was heard.
func passOn(args []string) int {
	executable, err := os.Executable()
	if err == nil {
		command := exec.Command(executable, args...)
		command.Stderr = os.Stderr
		if command, err = startApart(command); err == nil {
			fmt.Println(command.Process.Pid)
			_, _ = io.Copy(io.Discard, os.Stdin)
			return 0
		}
	}
	fmt.Fprintln(os.Stderr, "lazygitGo terminals:", err)
	return 1
}

// startApart starts the host off this process's console, and out of a job
// that would end it with this process where the job lets it go.
func startApart(command *exec.Cmd) (*exec.Cmd, error) {
	const flags = windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB}
	err := command.Start()
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return command, err
	}
	again := exec.Command(command.Path, command.Args[1:]...)
	again.Dir, again.Env, again.Stderr = command.Dir, command.Env, command.Stderr
	again.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
	return again, again.Start()
}

// hideWindow keeps the program from a console window of its own.
func hideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
}

// ignoreHangups has nothing to do: the host has no console.
func ignoreHangups() {}

// OutliveHangup has nothing to do: the host ends the shells by itself.
func OutliveHangup() {}

// HeedInterrupts has the programs this process starts stop at Ctrl+C. One that
// was started in a process group of its own ignores it, and so does all that it
// starts in turn, the shells among them.
func HeedInterrupts() {
	_, _, _ = setConsoleCtrlHandler.Call(0, 0)
}

var setConsoleCtrlHandler = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler")

// markPrompts has no shell here to ask for marks.
func markPrompts(_ string, environment []string) ([]string, func(), bool) {
	return environment, nil, false
}

// conPTY is a program in a Windows pseudo-console.
type conPTY struct {
	in, out *os.File
	process windows.Handle
	pid     uint32
	exited  chan struct{}
	code    uint32
	reads   *drain

	mu      sync.Mutex
	api     *consoleAPI
	console windows.Handle
	// family is what the shell had started when its console was closed.
	family map[uint32]bool
}

func coordinates(s size) windows.Coord {
	side := func(n int) int16 { return int16(max(1, min(n, 0x7FFF))) }
	return windows.Coord{X: side(s.cols), Y: side(s.rows)}
}

func startPseudoTerminal(l launch) (pseudoTerminal, error) {
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		windows.CloseHandle(inRead)
		windows.CloseHandle(inWrite)
		return nil, err
	}
	p := &conPTY{exited: make(chan struct{}), reads: newDrain()}
	var err error
	p.api, p.console, err = startConsole(coordinates(l.size), inRead, outWrite)
	// The console has its own copies of its ends.
	windows.CloseHandle(inRead)
	windows.CloseHandle(outWrite)
	if err != nil {
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		return nil, fmt.Errorf("create a console: %w", err)
	}
	p.in, p.out = os.NewFile(uintptr(inWrite), "console-in"), os.NewFile(uintptr(outRead), "console-out")
	if err := p.spawn(l); err != nil {
		p.closeConsole()
		return nil, fmt.Errorf("start %s: %w", l.command[0], err)
	}
	go p.wait()
	return p, nil
}

func (p *conPTY) spawn(l launch) error {
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attributes.Delete()
	// The attribute's value is the handle itself, not where it is.
	console := *(*unsafe.Pointer)(unsafe.Pointer(&p.console))
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, console, unsafe.Sizeof(p.console)); err != nil {
		return err
	}
	startup := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	// Without handles that are not valid, the program would write to this
	// process's own output where that is a file.
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput, startup.StdOutput, startup.StdErr = windows.InvalidHandle, windows.InvalidHandle, windows.InvalidHandle
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(l.command))
	if err != nil {
		return err
	}
	var dir *uint16
	if strings.EqualFold(filepath.Base(l.command[0]), "wsl.exe") {
		// It is told the folder, which is one of its own and not of Windows.
		l.dir, _ = os.UserHomeDir()
	}
	if l.dir != "" {
		if dir, err = windows.UTF16PtrFromString(l.dir); err != nil {
			return err
		}
	}
	block := environmentBlock(l.env)
	var process windows.ProcessInformation
	err = windows.CreateProcess(nil, line, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, &block[0], dir, &startup.StartupInfo, &process)
	if err != nil {
		return err
	}
	windows.CloseHandle(process.Thread)
	p.process, p.pid = process.Process, process.ProcessId
	return nil
}

// environmentBlock is the environment as CreateProcess takes it: strings that
// end in NUL, then another.
func environmentBlock(environment []string) []uint16 {
	var block []uint16
	for _, entry := range environment {
		block = append(append(block, utf16.Encode([]rune(entry))...), 0)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	return append(block, 0)
}

func (p *conPTY) wait() {
	_, _ = windows.WaitForSingleObject(p.process, windows.INFINITE)
	_ = windows.GetExitCodeProcess(p.process, &p.code)
	p.mu.Lock()
	parents := p.family
	p.mu.Unlock()
	if parents == nil {
		parents = map[uint32]bool{p.pid: true}
	}
	endUnstarted(parents)
	close(p.exited)
	// What the program wrote last is still to be read.
	p.reads.rest()
	p.closeConsole()
}

// closeConsole ends whatever has the console. Read goes on until the end of the
// output, which comes with the end of the console's process: newer versions of
// Windows do not wait for it, and there may be output left to read then.
func (p *conPTY) closeConsole() {
	p.mu.Lock()
	console := p.console
	p.console = 0
	if console == 0 {
		p.mu.Unlock()
		return
	}
	if p.pid != 0 {
		p.family = family(p.pid)
	}
	p.mu.Unlock()
	behind := consoleProcess(console)
	go endConsole(behind)
	p.in.Close()
	go func() {
		p.api.Close(console)
		select {
		case <-p.reads.over:
		case <-time.After(restStuck):
		}
		p.out.Close()
	}()
}

func (p *conPTY) Read(b []byte) (int, error)  { return p.reads.read(p.out.Read, b) }
func (p *conPTY) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p *conPTY) Resize(s size) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.console == 0 {
		return os.ErrClosed
	}
	return p.api.Resize(p.console, coordinates(s))
}

// Clear has the console clear its own copy of the screen, as the terminal
// plugin does for its shells: without it the console goes on drawing where the
// prompt was.
func (p *conPTY) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.console != 0 {
		p.api.Clear(p.console)
	}
}

func (p *conPTY) PID() int { return int(p.pid) }

func (p *conPTY) Busy() bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID == p.pid && entry.ProcessID != p.pid {
			return true
		}
	}
	return false
}

// Stop closes the console, and ends the shell if it goes on without one.
func (p *conPTY) Stop() {
	p.closeConsole()
	go func() {
		select {
		case <-p.exited:
		case <-time.After(2 * time.Second):
			_ = windows.TerminateProcess(p.process, 1)
		}
	}()
}

func (p *conPTY) ExitCode() int {
	select {
	case <-p.exited:
	case <-time.After(5 * time.Second):
		return -1
	}
	return int(int32(p.code))
}
