package app

import (
	"os"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Hovering a row of a remote workspace's explorer adds nothing to it: no
// button appears, and no row moves. Downloads are in the row's menu.
func TestRemoteExplorerHoverKeepsRowsStill(t *testing.T) {
	a, _ := newRemoteTransferUITestApp(t)
	a.code.rows = []fileTreeRow{
		{source: -1, path: "linuxuser/.ssh", name: ".ssh", depth: 1},
		{source: 0, path: "linuxuser/.bashrc", name: ".bashrc", depth: 1},
	}
	tester := ui.NewTester(func() { ui.Column().Style(s.Width(280), s.Height(400)).Children(func() { a.codeFileExplorer() }) }, 300, 420)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	directory, ok := tester.Find("Collapse directory linuxuser/.ssh")
	if !ok {
		t.Fatalf("directory missing: %v", tester.Texts())
	}
	file, ok := tester.Find("Open linuxuser/.bashrc")
	if !ok {
		t.Fatalf("file missing: %v", tester.Texts())
	}
	for _, row := range []ui.Rect{directory, file} {
		tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
		redraw()
		tester.Frame()
		for _, name := range []string{"Download linuxuser/.ssh", "Download linuxuser/.bashrc"} {
			if _, shown := tester.Find(name); shown {
				t.Fatalf("hover added a %q button", name)
			}
		}
		afterDirectory, _ := tester.Find("Collapse directory linuxuser/.ssh")
		afterFile, _ := tester.Find("Open linuxuser/.bashrc")
		if afterDirectory != directory || afterFile != file {
			t.Fatalf("hover moved rows: directory %+v -> %+v, file %+v -> %+v", directory, afterDirectory, file, afterFile)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "remote-explorer-hover", tester)
	}
}
