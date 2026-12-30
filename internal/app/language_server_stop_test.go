package app

import (
	"encoding/json"
	"testing"
)

func TestUserStoppedLanguageServerStaysStoppedAcrossSync(t *testing.T) {
	a := &app{}
	a.lsp.stopped = map[string]bool{}
	a.stopLanguageServerByUser(goLanguageServerID)
	if !a.lsp.stopped[goLanguageServerID] || a.lsp.goServer != nil {
		t.Fatal("go server not stopped")
	}
	startLanguageServerStatusProbe := a.codeLanguageServerStatuses()
	found := false
	for _, s := range startLanguageServerStatusProbe {
		if s.id == goLanguageServerID && s.stopped {
			found = true
		}
	}
	if !found {
		t.Fatal("stopped server should be listed with a Start action")
	}
}

func TestStoppingALanguageServerClearsItsDiagnostics(t *testing.T) {
	h, _, document := openGoDocumentWithLanguageServer(t, map[string]string{
		"main.go": "package main\nvar bad = missing\n",
	}, nil)
	params, _ := json.Marshal(map[string]any{
		"uri": "file:///work/project/main.go", "version": document.state.Buffer.Version(),
		"diagnostics": []any{map[string]any{
			"range":    map[string]any{"start": map[string]int{"line": 1, "character": 4}, "end": map[string]int{"line": 1, "character": 7}},
			"severity": 1, "message": "undefined: bad", "source": "compiler",
		}},
	})
	h.app.handleGoLanguageServerNotification(h.app.lsp.goSeq, "textDocument/publishDiagnostics", params)
	h.updates.waitForUpdate(t)
	if len(document.state.Diagnostics()) != 1 {
		t.Fatalf("diagnostics = %#v, want one", document.state.Diagnostics())
	}
	h.app.stopLanguageServerByUser(goLanguageServerID)
	if got := document.state.Diagnostics(); len(got) != 0 {
		t.Fatalf("diagnostics after stop = %#v, want none", got)
	}
}
