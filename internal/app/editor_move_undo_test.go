package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCodeFolderDragAsksFirstAndTheNotificationUndoesIt(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"source/note.txt":      "note\n",
		"destination/keep.txt": "keep\n",
	})
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()

	drag := func() {
		t.Helper()
		source, ok := h.tester.Find("Collapse directory source")
		target, found := h.tester.Find("Collapse directory destination")
		if !ok || !found {
			t.Fatal("the folder rows are missing")
		}
		from := ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2}
		to := ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2}
		h.tester.Press(from, 0)
		h.tester.MoveTo(to)
		h.refresh()
		h.tester.Release(to)
		h.refresh()
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(root, name))
		return err == nil
	}
	drag()
	if h.app.confirm == nil || !exists("source/note.txt") {
		t.Fatalf("a folder drag must ask before moving: %+v", h.app.confirm)
	}
	h.app.confirm = nil
	h.refresh()
	if !exists("source/note.txt") {
		t.Fatal("a cancelled move still happened")
	}

	drag()
	h.app.acceptConfirm()
	waitForCodeFileOperation(t, h)
	if !exists("destination/source/note.txt") || exists("source") {
		t.Fatal("the confirmed folder did not move")
	}
	h.refresh()
	if !h.tester.HasText("From: source\nTo: destination/source") {
		t.Fatal("the notification does not say from where to where")
	}
	if err := h.tester.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	waitForCodeFileOperation(t, h)
	assertCodeFileContent(t, root, "source/note.txt", "note\n")
	if exists("destination/source") {
		t.Fatal("Undo left the moved folder behind")
	}
}

func TestCodeFileDragAsksAndNeverShowsTheFileAsAFolder(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"temp.md": "x\n", "ci/keep.yml": "keep\n"})
	h.app.moveDraggedCodeItem("temp.md", "ci")
	if h.app.confirm == nil || h.app.code.fileOperationBusy {
		t.Fatalf("a file drag must ask before moving: %+v", h.app.confirm)
	}
	h.app.confirm = nil
	h.app.completeCodeFileOperation(codeFileMove, "temp.md", "ci/temp.md", false)
	if h.app.code.extraDirectories["ci/temp.md"] {
		t.Fatal("the moved file was listed as a folder")
	}
}
