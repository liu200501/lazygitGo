package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// renamingLanguageServer answers workspace/willRenameFiles like a server that
// rewrites an import in another file.
type renamingLanguageServer struct {
	*fakeLanguageServerConnection
	mu      sync.Mutex
	will    []languageServerRenamedFile
	did     []languageServerRenamedFile
	edit    func(files []languageServerRenamedFile) json.RawMessage
	failure error
}

func (s *renamingLanguageServer) WillRenameFiles(files []languageServerRenamedFile, directory bool, result func(json.RawMessage, error)) {
	s.mu.Lock()
	s.will = append(s.will, files...)
	s.mu.Unlock()
	if s.failure != nil {
		go result(nil, s.failure)
		return
	}
	go result(s.edit(files), nil)
}

func (s *renamingLanguageServer) DidRenameFiles(files []languageServerRenamedFile, directory bool) {
	s.mu.Lock()
	s.did = append(s.did, files...)
	s.mu.Unlock()
}

func TestRenamingAFileLetsTheLanguageServerUpdateItsReferences(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"src/old.ts":   "export const x = 1\n",
		"src/main.ts":  "import { x } from './old'\n",
		"src/other.ts": "export const y = 2\n",
	})
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()

	// A server runs only while a document of its language is open.
	openRealCodeDocument(t, h, "src/other.ts")
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	profile, _ := languageServerProfileByID("typescript")
	server := &renamingLanguageServer{fakeLanguageServerConnection: newFakeLanguageServerConnection()}
	server.edit = func(files []languageServerRenamedFile) json.RawMessage {
		uri := languageServerFileURI(filepath.Join(root, "src", "main.ts"))
		edit := map[string]any{"changes": map[string]any{uri: []map[string]any{{
			"range":   map[string]any{"start": map[string]int{"line": 0, "character": 21}, "end": map[string]int{"line": 0, "character": 24}},
			"newText": "new",
		}}}}
		raw, _ := json.Marshal(edit)
		return raw
	}
	h.app.lsp.additional = map[string]*managedLanguageServer{"typescript": {profile: profile, connection: server}}

	h.app.beginCodeFileOperation(codeFileRename, "src/old.ts", "src/new.ts")
	waitForCodeFileOperation(t, h)

	assertCodeFileMissing(t, root, "src/old.ts")
	assertCodeFileContent(t, root, "src/new.ts", "export const x = 1\n")
	assertCodeFileContent(t, root, "src/main.ts", "import { x } from './new'\n")
	assertCodeFileContent(t, root, "src/other.ts", "export const y = 2\n")
	server.mu.Lock()
	defer server.mu.Unlock()
	wantOld := languageServerFileURI(filepath.Join(root, "src", "old.ts"))
	wantNew := languageServerFileURI(filepath.Join(root, "src", "new.ts"))
	if len(server.will) != 1 || server.will[0].OldURI != wantOld || server.will[0].NewURI != wantNew {
		t.Fatalf("willRenameFiles got %+v, want %s -> %s", server.will, wantOld, wantNew)
	}
	if len(server.did) != 1 || server.did[0] != server.will[0] {
		t.Fatalf("didRenameFiles got %+v, want %+v", server.did, server.will)
	}
}

func TestRenamingAFileStillWorksWhenTheLanguageServerFails(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"src/old.ts": "export {}\n", "src/main.ts": "x\n"})
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	openRealCodeDocument(t, h, "src/main.ts")
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	profile, _ := languageServerProfileByID("typescript")
	server := &renamingLanguageServer{fakeLanguageServerConnection: newFakeLanguageServerConnection(), failure: errors.New("project still loading")}
	h.app.lsp.additional = map[string]*managedLanguageServer{"typescript": {profile: profile, connection: server}}

	h.app.beginCodeFileOperation(codeFileRename, "src/old.ts", "src/new.ts")
	waitForCodeFileOperation(t, h)

	assertCodeFileMissing(t, root, "src/old.ts")
	assertCodeFileContent(t, root, "src/new.ts", "export {}\n")
	assertCodeFileContent(t, root, "src/main.ts", "x\n")
	if _, err := os.Stat(filepath.Join(root, "src", "new.ts")); err != nil {
		t.Fatal(err)
	}
}

func TestLanguageServerFileOperationFilters(t *testing.T) {
	initialized := json.RawMessage(`{"capabilities":{"workspace":{"fileOperations":{
		"willRename":{"filters":[
			{"scheme":"file","pattern":{"glob":"**/*.{ts,tsx}","matches":"file"}},
			{"scheme":"file","pattern":{"glob":"**/*","matches":"folder"}}]},
		"didRename":{"filters":[{"scheme":"file","pattern":{"glob":"**/*.TS","options":{"ignoreCase":true}}}]}}}}}`)
	operations := languageServerFileOperationsFrom(initialized)
	if !operations.willRename || !operations.didRename {
		t.Fatalf("operations = %+v", operations)
	}
	for _, test := range []struct {
		path      string
		directory bool
		want      bool
	}{
		{"/repo/src/a.ts", false, true},
		{"/repo/src/a.tsx", false, true},
		{"/repo/src/a.md", false, false},
		{"/repo/a.ts", false, true},
		{"/repo/src", true, true},
		{"/repo/src/a.ts", true, true},
	} {
		if got := languageServerFileOperationWants(operations.willFilters, test.path, test.directory); got != test.want {
			t.Errorf("willRename %q directory=%v = %v, want %v", test.path, test.directory, got, test.want)
		}
	}
	if !languageServerFileOperationWants(operations.didFilters, "/repo/src/a.ts", false) {
		t.Error("an ignore-case filter should match a.ts for **/*.TS")
	}
	if languageServerFileOperationsFrom(json.RawMessage(`{"capabilities":{}}`)).willRename {
		t.Error("a server without fileOperations must not be asked")
	}
	if !languageServerFileOperationWants(nil, "/anything", false) {
		t.Error("a registration without filters wants every rename")
	}
}
