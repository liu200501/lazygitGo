package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

// A tab hidden for long ends its language servers, and its Editor starts them
// again with the text as it is then, saved or not.
func TestHiddenTabStopsItsLanguageServersLater(t *testing.T) {
	var stops []func()
	cancelled := 0
	old := scheduleLanguageServerStop
	scheduleLanguageServerStop = func(run func()) func() {
		stops = append(stops, run)
		return func() { cancelled++ }
	}
	t.Cleanup(func() { scheduleLanguageServerStop = old })
	h, first, document := openGoDocumentWithLanguageServer(t, map[string]string{"main.go": "package main\n"}, nil)
	a := h.app
	fire := func(i int) {
		t.Helper()
		stops[i]()
		// Not a frame: drawing the Editor would start the server again.
		h.updates.flushPending()
	}

	// A short look at another tab leaves them running.
	a.releaseHidden()
	a.showCodeFiles()
	if cancelled != 1 {
		t.Fatalf("coming back called off %d stops", cancelled)
	}
	fire(0)
	if a.lsp.goServer != first || first.isClosed() {
		t.Fatal("a tab shown again lost its language server")
	}

	a.setLanguageServerDiagnosticsForTest(document)
	document.state.Insert("// unsaved\n")
	// A hidden tab is not drawn, so its Editor is taken off the screen.
	a.setWorkspaceTab(sectionTags)
	h.refresh()
	a.releaseHidden()
	if a.lsp.goServer != first {
		t.Fatal("hiding the tab stopped its server at once")
	}
	fire(1)
	if a.lsp.goServer != nil || a.lsp.goStarting || len(a.lsp.watches) != 0 {
		t.Fatal("the server of the hidden tab still runs")
	}
	for !first.isClosed() {
		h.updates.awaitUpdate(1e6)
	}
	if len(document.languageDiagnostics) != 0 {
		t.Fatal("problems of the stopped server are still shown")
	}
	// Nothing done for the hidden tab starts it.
	a.syncGoLanguageServer()
	if a.lsp.goStarting || a.lsp.goServer != nil {
		t.Fatal("a hidden tab started its server again")
	}

	second := newFakeLanguageServerConnection()
	stubLanguageServerConnection(t, func(languageServerLaunch) (languageServerConnection, error) { return second, nil })
	a.showCodeFiles()
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	h.waitFor(t, "the server again", func() bool { return a.lsp.goServer == second && len(second.snapshot()) > 0 })
	if open := second.snapshot()[0]; open.kind != "open" || open.text != "// unsaved\npackage main\n" {
		t.Fatalf("the new server was told %+v", open)
	}
}

func (a *app) setLanguageServerDiagnosticsForTest(document *codeDocument) {
	document.languageDiagnostics = map[string][]editor.Diagnostic{goLanguageServerID: {{Message: "old"}}}
}

// A closed tab is not held by the timer.
func TestClosingARepositoryCallsOffTheLanguageServerStop(t *testing.T) {
	cancelled := 0
	old := scheduleLanguageServerStop
	scheduleLanguageServerStop = func(func()) func() { return func() { cancelled++ } }
	t.Cleanup(func() { scheduleLanguageServerStop = old })
	h := menuTestApp(t)
	h.app.releaseHidden()
	h.app.shutdown()
	if cancelled != 1 || h.app.lsp.cancelIdleStop != nil {
		t.Fatalf("called off %d times", cancelled)
	}
}
