package app

import "testing"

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
