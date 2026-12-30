package termhost

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The consoles are those of Microsoft's own package
// (Microsoft.Windows.Console.ConPTY 1.24.260710001, from the Windows Terminal),
// which is newer than what most versions of Windows have. Windows' own serve
// where the files are not there, are not those, or do not work.

// consoleFolder is the folder of the files, next to the app and its copies.
const consoleFolder = "conpty"

// consoleVariable set to "system" has Windows' own consoles used.
const consoleVariable = "LAZYGITGO_CONPTY"

var consoleFiles = map[string]map[string]string{
	"amd64": {
		"conpty.dll":      "39fba2713e2495117b1591ae8c32a3b904bea7aa66069cf7815e2844c76d75d8",
		"OpenConsole.exe": "b7fd936c2668b87b9ecf7b3366dc6568afc1c6f981874cba3e955a1c35cf8160",
	},
	"arm64": {
		"conpty.dll":      "db3d173640b172bafd42d5b541b638a9aeec1c7d0e40dd636bf02822a32c912c",
		"OpenConsole.exe": "ed7622fd0d3bedc9ab9f122f5e58edf0def9e7999224f52dd395ba9f54edbe09",
	},
}

// consoleAPI makes pseudo-consoles. What one made only it may change and close.
type consoleAPI struct {
	create, resize, close, clear uintptr // 0 for Windows' own
}

var systemConsoles = &consoleAPI{}

// consoles are the package's, or Windows' own.
var consoles = sync.OnceValue(func() *consoleAPI {
	if os.Getenv(consoleVariable) == "system" {
		return systemConsoles
	}
	executable, err := os.Executable()
	if err != nil {
		return systemConsoles
	}
	folder := filepath.Join(filepath.Dir(executable), consoleFolder)
	if _, err := os.Stat(folder); err != nil {
		return systemConsoles
	}
	api, err := loadConsoles(folder)
	if err != nil {
		log.Printf("lazygitGo terminals: Windows' own console is used: %v", err)
		return systemConsoles
	}
	return api
})

func loadConsoles(folder string) (*consoleAPI, error) {
	files := consoleFiles[runtime.GOARCH]
	if len(files) == 0 {
		return nil, fmt.Errorf("no console for %s", runtime.GOARCH)
	}
	for name, want := range files {
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
			return nil, fmt.Errorf("%s is not the file it should be", name)
		}
	}
	library, err := windows.LoadLibraryEx(filepath.Join(folder, "conpty.dll"), 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, err
	}
	api := &consoleAPI{}
	for name, to := range map[string]*uintptr{"ConptyCreatePseudoConsole": &api.create, "ConptyResizePseudoConsole": &api.resize,
		"ConptyClosePseudoConsole": &api.close, "ConptyClearPseudoConsole": &api.clear} {
		if *to, err = windows.GetProcAddress(library, name); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return api, nil
}

func packed(at windows.Coord) uintptr { return uintptr(*(*uint32)(unsafe.Pointer(&at))) }

func failed(result uintptr) error {
	if int32(result) < 0 {
		return windows.Errno(uint32(result))
	}
	return nil
}

func (api *consoleAPI) Create(at windows.Coord, in, out windows.Handle, console *windows.Handle) error {
	if api.create == 0 {
		return windows.CreatePseudoConsole(at, in, out, 0, console)
	}
	result, _, _ := syscall.SyscallN(api.create, packed(at), uintptr(in), uintptr(out), 0, uintptr(unsafe.Pointer(console)))
	return failed(result)
}

func (api *consoleAPI) Resize(console windows.Handle, to windows.Coord) error {
	if api.resize == 0 {
		return windows.ResizePseudoConsole(console, to)
	}
	result, _, _ := syscall.SyscallN(api.resize, uintptr(console), packed(to))
	return failed(result)
}

func (api *consoleAPI) Close(console windows.Handle) {
	if api.close == 0 {
		windows.ClosePseudoConsole(console)
		return
	}
	_, _, _ = syscall.SyscallN(api.close, uintptr(console))
}

// Clear has the console clear its own copy of the screen, all but the line of
// the cursor.
func (api *consoleAPI) Clear(console windows.Handle) {
	if api.clear != 0 {
		_, _, _ = syscall.SyscallN(api.clear, uintptr(console), 1)
		return
	}
	// Consoles before Windows 11 24H2 do not know the signal.
	if windows.RtlGetVersion().BuildNumber < 26100 {
		return
	}
	// The handle points at the console's own, first the pipe of its signals.
	signals := **(**windows.Handle)(unsafe.Pointer(&console))
	var n uint32
	_ = windows.WriteFile(signals, []byte{2, 0}, &n, nil)
}

// startConsole makes a console, of Windows' own kind where the other fails.
func startConsole(at windows.Coord, in, out windows.Handle) (api *consoleAPI, console windows.Handle, err error) {
	api = consoles()
	if err = api.Create(at, in, out, &console); err != nil && api != systemConsoles {
		log.Printf("lazygitGo terminals: Windows' own console is used: %v", err)
		api = systemConsoles
		err = api.Create(at, in, out, &console)
	}
	return api, console, err
}

// installConsoles copies the files for the host, whose own folder it looks in.
// Without them it uses Windows' own.
func installConsoles(from, to string) {
	source, folder := filepath.Join(from, consoleFolder), filepath.Join(to, consoleFolder)
	if _, err := os.Stat(source); err != nil || os.MkdirAll(folder, 0o700) != nil {
		return
	}
	for name := range consoleFiles[runtime.GOARCH] {
		if err := copyOnce(filepath.Join(source, name), filepath.Join(folder, name)); err != nil {
			log.Printf("the terminals' console: %v", err)
		}
	}
}
