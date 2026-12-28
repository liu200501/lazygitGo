//go:build windows

package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/app/conptyassets"
	"golang.org/x/sys/windows"
)

// localConPTY runs a local shell or agent command in a ConPTY connected to a
// mygo terminal as its Conn. It exists because the terminal plugin only calls
// the system's CreatePseudoConsole, which neither carries the colors programs
// ask for (OSC 10/11), so programs such as doubao CLI cannot paint their own
// messages, nor lets a shifted Enter arrive as a newline: the terminal's
// win32-input-mode encoder sends Enter with Shift as U+000D, which the
// console's own KEY_EVENT uses U+000A for.
type localConPTY struct {
	cp conptyAPI

	mu      sync.Mutex
	console uintptr
	in      *os.File
	out     *os.File
	process windows.Handle
	closed  bool

	exitCode atomic.Int32
	exited   chan struct{}
}

// conptyAPI is a ConPTY's functions: Windows' own in kernel32, or those of
// the conpty.dll shipped beside the executable, which runs the OpenConsole.exe
// beside it. The shipped one is newer and answers the OSC 10/11 color queries
// programs send, which the system one swallows.
type conptyAPI struct {
	create, resize, close *windows.LazyProc
}

var (
	conptyKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	conptySystem   = conptyAPI{
		create: conptyKernel32.NewProc("CreatePseudoConsole"),
		resize: conptyKernel32.NewProc("ResizePseudoConsole"),
		close:  conptyKernel32.NewProc("ClosePseudoConsole"),
	}
	conptyLocalAPI = sync.OnceValue(loadLocalConPTY)
)

// loadLocalConPTY uses the ConPTY shipped beside the executable when there is
// one, otherwise the copy packed inside it, and finally the system's own.
func loadLocalConPTY() conptyAPI {
	for _, dir := range localConPTYDirs() {
		if c, ok := bundledConPTY(dir); ok {
			return c
		}
	}
	if c, ok := unpackedConPTY(); ok {
		return c
	}
	return conptySystem
}

// unpackedConPTY writes the embedded ConPTY host under the user's cache and
// loads it from there; it reports false when that is not possible, leaving
// the system's ConPTY as the fallback.
func unpackedConPTY() (conptyAPI, bool) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "lazygitGo", "conpty-"+conptyassets.Version)
	if c, ok := bundledConPTY(dir); ok {
		return c, true
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return conptyAPI{}, false
	}
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"conpty.dll", conptyassets.ConPTYDLL},
		{"OpenConsole.exe", conptyassets.OpenConsoleEXE},
		{"ConPTY-LICENSE.txt", conptyassets.License},
	} {
		path := filepath.Join(dir, f.name)
		if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, f.data) {
			continue
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			return conptyAPI{}, false
		}
	}
	return bundledConPTY(dir)
}

// localConPTYDirs are where the bundled ConPTY may be installed: beside the
// executable, as the build puts resources/windows-amd64, and under it for a
// development tree run from the repository root.
func localConPTYDirs() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	dir := filepath.Dir(exe)
	return []string{dir, filepath.Join(dir, "resources", "windows-amd64")}
}

func bundledConPTY(dir string) (conptyAPI, bool) {
	if _, err := os.Stat(filepath.Join(dir, "OpenConsole.exe")); err != nil {
		return conptyAPI{}, false
	}
	dllPath := filepath.Join(dir, "conpty.dll")
	if _, err := os.Stat(dllPath); err != nil {
		return conptyAPI{}, false
	}
	dll := windows.NewLazyDLL(dllPath)
	c := conptyAPI{
		create: dll.NewProc("CreatePseudoConsole"),
		resize: dll.NewProc("ResizePseudoConsole"),
		close:  dll.NewProc("ClosePseudoConsole"),
	}
	for _, p := range []*windows.LazyProc{c.create, c.resize, c.close} {
		if p.Find() != nil {
			return conptyAPI{}, false
		}
	}
	return c, true
}

var (
	conptyProcessInitializeProcThreadAttributeList = conptyKernel32.NewProc("InitializeProcThreadAttributeList")
	conptyProcessUpdateProcThreadAttribute         = conptyKernel32.NewProc("UpdateProcThreadAttribute")
	conptyProcessDeleteProcThreadAttributeList     = conptyKernel32.NewProc("DeleteProcThreadAttributeList")
)

const conptyProcThreadAttributePseudoConsole = 0x00020016

type conptyStartupInfoEx struct {
	windows.StartupInfo
	attributes uintptr
}

// ExitStatus returns the program's exit code, valid once its output ended.
func (p *localConPTY) ExitStatus() int { return int(p.exitCode.Load()) }

// startLocalTerminalConn is startLocalConPTY for the terminal's Options.Conn.
func startLocalTerminalConn(command []string, dir string, env []string) (io.ReadWriteCloser, error) {
	conn, err := startLocalConPTY(command, dir, env)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

// startLocalConPTY starts command, or the user's shell when it is empty, in a
// ConPTY the mygo terminal talks to through the returned Conn.
func startLocalConPTY(command []string, dir string, extraEnv []string) (*localConPTY, error) {
	path, args, err := localShellCommand(command)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	env := localTerminalEnvironment(extraEnv)
	cp := conptyLocalAPI()
	if err := cp.create.Find(); err != nil {
		return nil, errors.New("pty: ConPTY needs Windows 10 1809 or later")
	}
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, fmt.Errorf("pty: %w", err)
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, fmt.Errorf("pty: %w", err)
	}
	var console uintptr
	// The same initial size the terminal screen takes before a view lays it
	// out; the view resizes both once it is on screen.
	r, _, _ := cp.create.Call(conptyCoord(80, 24), uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&console)))
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	if r != 0 {
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, fmt.Errorf("pty: CreatePseudoConsole: %w", syscall.Errno(r&0xFFFF))
	}
	p := &localConPTY{
		cp:      cp,
		console: console,
		in:      os.NewFile(uintptr(inW), "conpty-in"),
		out:     os.NewFile(uintptr(outR), "conpty-out"),
		exited:  make(chan struct{}),
	}
	if err := p.spawn(path, args, dir, env); err != nil {
		_ = p.in.Close()
		_ = p.out.Close()
		go p.cp.close.Call(console)
		return nil, err
	}
	go p.wait()
	return p, nil
}

func (p *localConPTY) spawn(path string, args []string, dir string, env []string) error {
	var size uintptr
	conptyProcessInitializeProcThreadAttributeList.Call(0, 1, 0, uintptr(unsafe.Pointer(&size)))
	list := make([]byte, size)
	if r, _, err := conptyProcessInitializeProcThreadAttributeList.Call(uintptr(unsafe.Pointer(&list[0])), 1, 0, uintptr(unsafe.Pointer(&size))); r == 0 {
		return fmt.Errorf("pty: InitializeProcThreadAttributeList: %w", err)
	}
	defer conptyProcessDeleteProcThreadAttributeList.Call(uintptr(unsafe.Pointer(&list[0])))
	if r, _, err := conptyProcessUpdateProcThreadAttribute.Call(uintptr(unsafe.Pointer(&list[0])), 0, conptyProcThreadAttributePseudoConsole, p.console, unsafe.Sizeof(p.console), 0, 0); r == 0 {
		return fmt.Errorf("pty: UpdateProcThreadAttribute: %w", err)
	}
	si := conptyStartupInfoEx{attributes: uintptr(unsafe.Pointer(&list[0]))}
	si.Cb = uint32(unsafe.Sizeof(si))
	// The console's own standard handles: without invalid ones, a child of a
	// process whose output is redirected would write there instead.
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = windows.InvalidHandle, windows.InvalidHandle, windows.InvalidHandle

	cmdline, err := windows.UTF16PtrFromString(localCommandLine(path, args))
	if err != nil {
		return err
	}
	var workDir *uint16
	if dir != "" {
		if workDir, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	block := localEnvironmentBlock(env)
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false, flags, &block[0], workDir, &si.StartupInfo, &pi); err != nil {
		return fmt.Errorf("pty: starting %s: %w", path, err)
	}
	windows.CloseHandle(pi.Thread)
	p.mu.Lock()
	p.process = pi.Process
	p.mu.Unlock()
	return nil
}

// wait waits for the program to exit, then closes the console: its output
// ends there, unlike a Unix terminal's, which ends as the last process
// holding it goes.
func (p *localConPTY) wait() {
	p.mu.Lock()
	proc := p.process
	p.mu.Unlock()
	if proc == 0 {
		close(p.exited)
		return
	}
	windows.WaitForSingleObject(proc, windows.INFINITE)
	var code uint32
	_ = windows.GetExitCodeProcess(proc, &code)
	p.exitCode.Store(int32(code))
	p.mu.Lock()
	if p.process == proc {
		p.process = 0
	}
	windows.CloseHandle(proc)
	p.mu.Unlock()
	p.shutdown()
	close(p.exited)
}

// Read reads the program's output; io.EOF once the console is closed and
// wrote what it had.
func (p *localConPTY) Read(b []byte) (int, error) {
	p.mu.Lock()
	out := p.out
	closed := p.closed
	p.mu.Unlock()
	if closed || out == nil {
		return 0, io.EOF
	}
	n, err := out.Read(b)
	if err != nil && n == 0 && (errors.Is(err, os.ErrClosed) || errors.Is(err, windows.ERROR_BROKEN_PIPE)) {
		err = io.EOF
	}
	return n, err
}

// Write types b into the terminal, with Shift+Enter sent as a raw line feed
// so ConPTY hands the program a U+000A newline rather than Enter's U+000D.
func (p *localConPTY) Write(b []byte) (int, error) {
	p.mu.Lock()
	in := p.in
	closed := p.closed
	p.mu.Unlock()
	if closed || in == nil {
		return 0, io.ErrClosedPipe
	}
	if _, err := in.Write(rewriteShiftEnter(b)); err != nil {
		if errors.Is(err, os.ErrClosed) || errors.Is(err, windows.ERROR_BROKEN_PIPE) {
			return 0, io.ErrClosedPipe
		}
		return 0, err
	}
	return len(b), nil
}

// rewriteShiftEnter replaces the win32-input-mode records mygo's terminal
// sends for Shift+Enter, whose character is U+000D, with a raw line feed.
// Rewriting the record to U+000A is not enough: ConPTY turns Enter records
// back into U+000D for programs reading its VT input stream, while a raw
// U+000A byte reaches both record readers and VT readers as a newline. The
// key's release record is dropped because the line feed carries its own.
func rewriteShiftEnter(b []byte) []byte {
	if !bytes.Contains(b, []byte("\x1b[13;0;13;")) {
		return b
	}
	b = bytes.ReplaceAll(b, []byte("\x1b[13;0;13;1;16;1_"), []byte("\n"))
	return bytes.ReplaceAll(b, []byte("\x1b[13;0;13;0;16;1_"), nil)
}

// Resize resizes the console; ConPTY has no size in pixels.
func (p *localConPTY) Resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.console == 0 {
		return nil
	}
	if r, _, _ := p.cp.resize.Call(p.console, conptyCoord(cols, rows)); r != 0 {
		return fmt.Errorf("pty: ResizePseudoConsole: %w", syscall.Errno(r&0xFFFF))
	}
	return nil
}

// Close closes the console, which ends the processes attached to it.
func (p *localConPTY) Close() error {
	p.shutdown()
	return nil
}

func (p *localConPTY) shutdown() {
	p.mu.Lock()
	already := p.closed
	p.closed = true
	console := p.console
	p.console = 0
	in := p.in
	p.in = nil
	out := p.out
	p.out = nil
	p.mu.Unlock()
	if already {
		return
	}
	if in != nil {
		_ = in.Close()
	}
	if console != 0 {
		// ClosePseudoConsole waits for its output to be read before Windows 11
		// 24H2: the terminal's reader goes on reading meanwhile, to the end.
		go func() {
			p.cp.close.Call(console)
			if out != nil {
				_ = out.Close()
			}
		}()
	} else if out != nil {
		_ = out.Close()
	}
}

// localShellCommand resolves the program mygo's terminal would start: the
// given command when there is one, otherwise the user's shell as a login
// shell, which is PowerShell on Windows.
func localShellCommand(cmd []string) (path string, args []string, err error) {
	if len(cmd) > 0 {
		path, err = exec.LookPath(cmd[0])
		if err != nil {
			return "", nil, err
		}
		return path, cmd, nil
	}
	for _, name := range []string{"pwsh.exe", "powershell.exe", os.Getenv("COMSPEC"), "cmd.exe"} {
		if path, err := exec.LookPath(name); name != "" && err == nil {
			return path, []string{name}, nil
		}
	}
	return "", nil, errors.New("terminal: no shell found")
}

// localGhosttyVersion is the Ghostty release the terminal's ghostty-vt
// library is built from, as Kero reports it to programs that ask.
const localGhosttyVersion = "1.3.2-dev"

// localTerminalEnvironment returns the environment mygo's terminal gives a
// program: this process's with the terminal's variables and the extra ones.
// Terminal-identifying variables inherited from whatever launched the app are
// dropped first, so a program does not take this terminal for that one.
func localTerminalEnvironment(extra []string) []string {
	env := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(k)
		switch {
		case upper == "TERM_PROGRAM", upper == "TERM_PROGRAM_VERSION", upper == "TERM_SESSION_ID",
			upper == "LC_TERMINAL", upper == "LC_TERMINAL_VERSION", upper == "CLAUDECODE",
			strings.HasPrefix(upper, "GHOSTTY_"), strings.HasPrefix(upper, "CLAUDE_CODE_"):
			continue
		}
		env = append(env, kv)
	}
	set := func(kv string) {
		k, _, _ := strings.Cut(kv, "=")
		for i, e := range env {
			ek, _, _ := strings.Cut(e, "=")
			if strings.EqualFold(ek, k) {
				env[i] = kv
				return
			}
		}
		env = append(env, kv)
	}
	set("TERM=xterm-256color")
	set("COLORTERM=truecolor")
	// The terminal is Ghostty's emulator, so agents that draw differently
	// for Ghostty, doubao CLI among them, give their own messages their
	// background block.
	set("TERM_PROGRAM=ghostty")
	set("TERM_PROGRAM_VERSION=" + localGhosttyVersion)
	for _, kv := range extra {
		set(kv)
	}
	return env
}

// conptyCoord packs a COORD, which ConPTY takes by value.
func conptyCoord(cols, rows int) uintptr {
	return uintptr(uint16(max(1, min(cols, 0x7FFF)))) | uintptr(uint16(max(1, min(rows, 0x7FFF))))<<16
}

// localCommandLine joins a program and its arguments as the C runtime splits
// them; args[0] is the program's name, which Windows takes from the path.
func localCommandLine(path string, args []string) string {
	parts := []string{windows.EscapeArg(path)}
	if len(args) > 1 {
		for _, a := range args[1:] {
			parts = append(parts, windows.EscapeArg(a))
		}
	}
	return strings.Join(parts, " ")
}

// localEnvironmentBlock encodes env as CreateProcess takes it: NUL-terminated
// UTF-16 strings, then another NUL.
func localEnvironmentBlock(env []string) []uint16 {
	var b []uint16
	for _, kv := range env {
		b = append(b, utf16.Encode([]rune(kv))...)
		b = append(b, 0)
	}
	if len(b) == 0 {
		b = append(b, 0)
	}
	return append(b, 0)
}
