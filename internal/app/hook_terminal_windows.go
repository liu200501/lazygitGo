package app

import (
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// hookConsole is the console window's keyboard and screen, which are two files.
type hookConsole struct{ in, out *os.File }

func (c hookConsole) Read(p []byte) (int, error)  { return c.in.Read(p) }
func (c hookConsole) Write(p []byte) (int, error) { return c.out.Write(p) }

// openTerminal opens the console Git was started from. A console nobody can see,
// as an editor or a background task gives Git, is no terminal: a question asked
// there would wait for ever.
func openTerminal() (io.ReadWriter, func()) {
	none := func() {}
	kernel, user := windows.NewLazySystemDLL("kernel32.dll"), windows.NewLazySystemDLL("user32.dll")
	window := kernel.NewProc("GetConsoleWindow")
	handle, _, _ := window.Call()
	if handle == 0 {
		// The app is a window program and has no console of its own: take that of
		// the shell which runs the hook file.
		const parent = ^uintptr(0)
		if ok, _, _ := kernel.NewProc("AttachConsole").Call(parent); ok == 0 {
			return nil, none
		}
		if handle, _, _ = window.Call(); handle == 0 {
			return nil, none
		}
	}
	if visible, _, _ := user.NewProc("IsWindowVisible").Call(handle); visible == 0 {
		// Windows Terminal and editors' terminals draw the console themselves and
		// give it a window of this class, which is never shown.
		var class [64]uint16
		n, _, _ := user.NewProc("GetClassNameW").Call(handle, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		if windows.UTF16ToString(class[:n]) != "PseudoConsoleWindow" {
			return nil, none
		}
	}
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, none
	}
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		_ = in.Close()
		return nil, none
	}
	// Whatever the shell left behind, a line is typed, seen and ended by Enter.
	restore := none
	var mode uint32
	if input := windows.Handle(in.Fd()); windows.GetConsoleMode(input, &mode) == nil {
		_ = windows.SetConsoleMode(input, mode|windows.ENABLE_LINE_INPUT|windows.ENABLE_ECHO_INPUT|windows.ENABLE_PROCESSED_INPUT)
		restore = func() { _ = windows.SetConsoleMode(input, mode) }
	}
	return hookConsole{in, out}, func() {
		restore()
		_ = in.Close()
		_ = out.Close()
	}
}
