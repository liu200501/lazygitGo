package app

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func remoteEditorTestApp(t *testing.T, files map[string]string) (*harness, *remoteTestClient) {
	t.Helper()
	h := menuTestApp(t)
	client := newRemoteTestClient()
	for name, content := range files {
		client.infos["/srv/repo/"+name] = remoteTestRegular("/srv/repo/"+name, content, 1)
		client.contents["/srv/repo/"+name] = []byte(content)
	}
	client.infos["/srv/repo/src"] = remoteTestFileInfo{name: "src", mode: os.ModeDir | 0o755}
	h.app.session = nil
	h.app.plainRemote = &plainRemoteFolder{client: client, root: "/srv/repo"}
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	h.app.snapshot.Root = "/srv/repo"
	h.app.pathUserData = t.TempDir()
	h.app.workspaceTab = sectionCode
	h.app.code.filesLoaded = true
	h.app.settings.AutoSaveDelay = 0
	return h, client
}

func openRemoteTestDocument(t *testing.T, h *harness, name string) *codeDocument {
	t.Helper()
	h.app.openPinnedCodeFile(name, 0)
	document := waitForCodeDocument(t, h, name)
	if document.loadError != "" || !document.loaded {
		t.Fatalf("%s did not open: %q", name, document.loadError)
	}
	return document
}

func (c *remoteTestClient) content(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.contents[name])
}

func TestRemoteEditsAreRecoveredAfterACrash(t *testing.T) {
	h, client := remoteEditorTestApp(t, map[string]string{"note.txt": "base\n", "changed.txt": "base\n"})
	h.app.syncCodeRecovery()
	h.waitFor(t, "the recovery file", func() bool { return h.app.code.recoveryLoaded })
	key := h.app.localDataRoot()
	filename := codeRecoveryPath(h.app.pathUserData, key)
	if filename == codeRecoveryPath(h.app.pathUserData, "/srv/repo") {
		t.Fatal("a local folder of the same path has the same recovery file")
	}
	for _, name := range []string{"note.txt", "changed.txt"} {
		openRemoteTestDocument(t, h, name).state.Insert("unsaved ")
	}
	h.app.syncCodeRecovery()
	// The write itself posts no update.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		h.updates.flushPending()
		if recovery, err := readCodeRecovery(filename, key); err == nil && len(recovery.Entries) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the unsaved text of the remote files was not kept")
		}
	}

	// The next launch; one of the files was changed on the host meanwhile.
	data := h.app.pathUserData
	client.contents["/srv/repo/changed.txt"] = []byte("theirs\n")
	client.infos["/srv/repo/changed.txt"] = remoteTestRegular("/srv/repo/changed.txt", "theirs\n", 2)
	next, nextClient := remoteEditorTestApp(t, nil)
	nextClient.infos, nextClient.contents = client.infos, client.contents
	next.app.pathUserData = data
	next.app.syncCodeRecovery()
	next.waitFor(t, "the files to open again", func() bool {
		note, changed := next.app.code.documents["note.txt"], next.app.code.documents["changed.txt"]
		return note != nil && note.loaded && changed != nil && changed.loaded
	})
	if got := next.app.code.documents["note.txt"].state.Buffer.String(); got != "unsaved base\n" {
		t.Fatalf("recovered text = %q", got)
	}
	if got := next.app.code.documents["changed.txt"].state.Buffer.String(); got != "theirs\n" {
		t.Fatalf("recovery replaced the host's newer text: %q", got)
	}
	if got := client.content("/srv/repo/note.txt"); got != "base\n" {
		t.Fatalf("recovery wrote the file: %q", got)
	}
}

func TestRemoteFilesAreSavedByThemselvesWithTheirHistory(t *testing.T) {
	h, client := remoteEditorTestApp(t, map[string]string{"note.txt": "base\n"})
	h.app.settings.AutoSaveDelay = 2
	var timers []func()
	original := scheduleCodeAutoSave
	scheduleCodeAutoSave = func(_ time.Duration, run func()) { timers = append(timers, run) }
	t.Cleanup(func() { scheduleCodeAutoSave = original })
	document := openRemoteTestDocument(t, h, "note.txt")
	h.app.code.historyEnabled = true
	document.state.Insert("new ")
	h.app.syncCodeAutoSave()
	if len(timers) == 0 {
		t.Fatal("no save was scheduled")
	}
	timers[len(timers)-1]()
	h.waitFor(t, "the remote auto-save", func() bool { return !document.state.Buffer.Modified() })
	if got := client.content("/srv/repo/note.txt"); got != "new base\n" {
		t.Fatalf("saved %q", got)
	}
	if document.localStamp != stampLocalFile([]byte("new base\n")) {
		t.Fatal("the next recovery compares with the text before the save")
	}
	h.waitFor(t, "the version before the save", func() bool {
		names, _ := historyEntries(h.app.historyDir(document), "note.txt", time.Now())
		return len(names) == 1
	})

	// A save that fails keeps the text and is not tried again by itself.
	client.writeFile = func(string, []byte, os.FileMode) error { return errors.New("gone") }
	document.state.Insert("more ")
	h.app.syncCodeAutoSave()
	timers[len(timers)-1]()
	h.waitFor(t, "the failed save", func() bool { return document.saveError != "" })
	scheduled := len(timers)
	h.app.syncCodeAutoSave()
	if len(timers) != scheduled || !document.state.Buffer.Modified() {
		t.Fatal("a failed save is repeated, or lost the text")
	}
}

func TestRemoteEditorConfigIsHonored(t *testing.T) {
	h, client := remoteEditorTestApp(t, map[string]string{
		".editorconfig":     "root = true\n[*]\nindent_style = space\nindent_size = 8\ntrim_trailing_whitespace = true\n",
		"src/.editorconfig": "[*.txt]\nindent_size = 3\n",
		"src/note.txt":      "base\n",
		"src/other.txt":     "base\n",
	})
	document := openRemoteTestDocument(t, h, "src/note.txt")
	h.waitFor(t, "the settings", func() bool { return h.app.documentEditorConfig(document).indentSize == 3 })
	h.refresh()
	if document.state.TabSize != 3 || document.state.Indent != editor.IndentSpaces {
		t.Fatalf("indentation = %v of %d", document.state.Indent, document.state.TabSize)
	}
	document.state.Insert("text  \n")
	h.app.saveCodeDocumentByUser(document)
	h.waitFor(t, "the save", func() bool { return !document.state.Buffer.Modified() })
	if got := client.content("/srv/repo/src/note.txt"); !strings.HasPrefix(got, "text\n") {
		t.Fatalf("saved %q", got)
	}
	// Saving a settings file reads them again.
	config := openRemoteTestDocument(t, h, "src/.editorconfig")
	config.state.Buffer.Edit(editor.Edit{Start: 0, End: config.state.Buffer.Len(), Text: "[*.txt]\nindent_size = 5\n"})
	h.app.saveCodeDocumentByUser(config)
	h.waitFor(t, "the new settings", func() bool { return h.app.documentEditorConfig(document).indentSize == 5 })
}
