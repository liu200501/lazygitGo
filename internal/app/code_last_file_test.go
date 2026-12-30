package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Editor page remembers its file per folder, and brings it back, selected
// in the explorer, when the page is entered again.
func TestCodePageReopensTheLastFile(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"main.go":       "package main\n",
		"src/deep/a.go": "package deep\n",
	})
	h.app.pathUserData = t.TempDir()
	h.app.recentRepositories = []recentRepository{{Path: root, LastOpened: 1}}

	openRealCodeDocument(t, h, "src/deep/a.go")
	if got := h.app.recentRepositories[0].LastFile; got != "src/deep/a.go" {
		t.Fatalf("remembered %q", got)
	}

	// Entering the folder anew: nothing open, the file is found again.
	h.app.resetCode()
	h.app.code.filesLoaded = false
	h.app.code.files = nil
	h.refresh()
	h.waitFor(t, "the last file to open", func() bool { return h.app.code.active == "src/deep/a.go" })
	h.refresh()
	h.waitFor(t, "the explorer to select it", func() bool {
		return h.app.selectedCodePath() == "src/deep/a.go"
	})

	// A file that is gone is skipped quietly.
	h.app.recentRepositories[0].LastFile = "missing.go"
	h.app.resetCode()
	h.app.code.filesLoaded = false
	h.app.code.files = nil
	h.refresh()
	h.waitFor(t, "the files to load", func() bool { return h.app.code.filesLoaded })
	if h.app.code.active != "" {
		t.Fatalf("opened %q", h.app.code.active)
	}
}

// Whatever happened to the remembered file or its folders, the page opens
// nothing and carries on.
func TestCodePageLastFileEdgeCases(t *testing.T) {
	for name, last := range map[string]string{
		"deleted file":   "gone.go",
		"deleted folder": "old/dir/x.go",
		"now a folder":   "src",
		"outside folder": "../secret.txt",
		"absolute path":  "/etc/passwd",
		"empty":          "",
		"garbage":        "\x00??\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := menuTestApp(t)
			root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n", "src/a.go": "package src\n"})
			h.app.pathUserData = t.TempDir()
			h.app.recentRepositories = []recentRepository{{Path: root, LastOpened: 1, LastFile: last}}
			h.app.resetCode()
			h.app.code.filesLoaded = false
			h.app.code.files = nil
			h.refresh()
			h.waitFor(t, "the files to load", func() bool { return h.app.code.filesLoaded })
			h.refresh()
			if h.app.code.active != "" || len(h.app.code.tabs) != 0 {
				t.Fatalf("opened %q", h.app.code.active)
			}
		})
	}
	t.Run("folder removed", func(t *testing.T) {
		h := menuTestApp(t)
		root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
		h.app.pathUserData = t.TempDir()
		h.app.recentRepositories = []recentRepository{{Path: root, LastOpened: 1, LastFile: "main.go"}}
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		h.app.resetCode()
		h.app.code.filesLoaded = false
		h.app.code.files = nil
		h.refresh()
		h.refresh()
	})
}

// With the root folded the explorer is blank, and the blank area still offers
// the workspace menu.
func TestCodeExplorerBlankAreaMenuWhenRootFolded(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	h.app.code.rootCollapsed = true
	h.refresh()
	h.rightClick(t, "Workspace folder")
	h.requireMenuLabels(t, "New File", "New Folder")
}

// Let go on the blank area below the tree, an entry moves to the root.
func TestCodeExplorerDropOnBlankAreaMovesToRoot(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"source/note.txt": "note\n", "a.txt": "a\n"})
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	source, ok := h.tester.Find("Open source/note.txt")
	if !ok {
		t.Fatal("the source row is missing")
	}
	last, ok := h.tester.Find("Open a.txt")
	if !ok {
		t.Fatal("the last row is missing")
	}
	blank := ui.Point{X: last.X + last.W/2, Y: last.Y + last.H + 80}
	h.tester.Press(ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2}, 0)
	h.tester.MoveTo(blank)
	h.refresh()
	h.tester.Release(blank)
	h.refresh()
	h.app.acceptConfirm()
	waitForCodeFileOperation(t, h)
	assertCodeFileMissing(t, root, "source/note.txt")
	assertCodeFileContent(t, root, "note.txt", "note\n")
}

func TestClosingEveryTabForgetsTheLastFile(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	h.app.pathUserData = t.TempDir()
	h.app.recentRepositories = []recentRepository{{Path: root, LastOpened: 1}}
	openRealCodeDocument(t, h, "a.go")
	openRealCodeDocument(t, h, "b.go")
	if entry := h.app.recentEntryForOpenFolder(); entry == nil || entry.LastFile != "b.go" {
		t.Fatalf("the open file was not remembered: %+v", entry)
	}
	h.app.removeCodeDocument("a.go")
	if entry := h.app.recentEntryForOpenFolder(); entry == nil || entry.LastFile == "" {
		t.Fatalf("closing one of two tabs must keep the memory: %+v", entry)
	}
	h.app.removeCodeDocument("b.go")
	if entry := h.app.recentEntryForOpenFolder(); entry == nil || entry.LastFile != "" {
		t.Fatalf("closing the last tab must forget the file: %+v", entry)
	}
}
