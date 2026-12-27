package termhost

import (
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

// The console files that ship are those the code knows, and they work.
func TestShippedConsoles(t *testing.T) {
	for arch, files := range consoleFiles {
		if len(files) != 2 {
			t.Errorf("%s has %d files", arch, len(files))
		}
	}
	folder, err := filepath.Abs(filepath.Join("..", "..", "resources", "windows-"+runtime.GOARCH, consoleFolder))
	if err != nil {
		t.Fatal(err)
	}
	api, err := loadConsoles(folder)
	if err != nil {
		t.Fatal(err)
	}
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		t.Fatal(err)
	}
	var console windows.Handle
	if err := api.Create(windows.Coord{X: 80, Y: 24}, inRead, outWrite, &console); err != nil {
		t.Fatal(err)
	}
	if err := api.Resize(console, windows.Coord{X: 100, Y: 30}); err != nil {
		t.Error(err)
	}
	if process := consoleProcess(console); process == 0 {
		t.Error("the process behind the console is not found")
	} else {
		windows.CloseHandle(process)
	}
	api.Clear(console)
	api.Close(console)
	for _, handle := range []windows.Handle{inRead, inWrite, outRead, outWrite} {
		windows.CloseHandle(handle)
	}
	if _, err := loadConsoles(t.TempDir()); err == nil {
		t.Error("a folder without the files is taken")
	}
}
