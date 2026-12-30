package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A repository something else is writing to refreshes over and over; an open
// context menu must outlast that.
func TestContextMenuOutlastsBackgroundRefresh(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	h.rightClick(t, "Open main.go")
	if !h.app.menuShowing {
		t.Fatal("the open menu was not noticed")
	}
	if err := os.WriteFile(filepath.Join(root, "added.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.requestCodeFiles()
	h.refresh()
	if h.app.code.filesLoading || !h.app.codeFilesDeferred {
		t.Fatal("the file list was read under an open menu")
	}
	if !h.tester.HasText("Rename") {
		t.Fatal("the menu closed")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.menuShowing || h.app.codeFilesDeferred {
		t.Fatal("closing the menu did not run the refresh that waited")
	}
}
