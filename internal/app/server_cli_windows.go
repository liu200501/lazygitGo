package app

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// commandOutput is where a command writes. The app is a window program, which
// has no console: what is not sent to a file or another program goes to that of
// the shell it was typed in.
func commandOutput(stdout, stderr io.Writer) (io.Writer, io.Writer, func()) {
	usable := func(w io.Writer) bool {
		file, ok := w.(*os.File)
		if !ok {
			return true
		}
		kind, err := windows.GetFileType(windows.Handle(file.Fd()))
		return err == nil && kind != windows.FILE_TYPE_UNKNOWN
	}
	out, errs := usable(stdout), usable(stderr)
	if out && errs {
		return stdout, stderr, func() {}
	}
	const parent = ^uintptr(0)
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(parent)
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return stdout, stderr, func() {}
	}
	if !out {
		stdout = console
	}
	if !errs {
		stderr = console
	}
	return stdout, stderr, func() { _ = console.Close() }
}
