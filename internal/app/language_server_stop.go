package app

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// runningLanguageServerNames lists the servers that are up or starting.
func (a *app) runningLanguageServerNames() (ids, names []string) {
	for _, status := range a.codeLanguageServerStatuses() {
		if status.running || status.starting || status.analyzing {
			ids = append(ids, status.id)
			names = append(names, status.name)
		}
	}
	return ids, names
}

// stopLanguageServerByUser stops one server and keeps it stopped: the sync that
// follows every document change would otherwise start it again at once.
func (a *app) stopLanguageServerByUser(id string) {
	if a.lsp.stopped == nil {
		a.lsp.stopped = make(map[string]bool)
	}
	a.lsp.stopped[id] = true
	if id == goLanguageServerID {
		a.lsp.stopGo()
	} else if server := a.lsp.additional[id]; server != nil {
		stopManagedLanguageServerConnection(server)
	}
	a.clearLanguageServerDiagnostics(id)
}

// clearLanguageServerDiagnostics drops what a stopped server last reported, so
// its errors do not stay in the editor, Error Lens and Problems with nothing
// left to update them.
func (a *app) clearLanguageServerDiagnostics(id string) {
	changed := false
	for _, document := range a.code.documents {
		if document == nil || document.state == nil || document.state.Buffer == nil {
			continue
		}
		if _, ok := document.languageDiagnostics[id]; !ok {
			continue
		}
		delete(document.languageDiagnostics, id)
		delete(document.languageDiagnosticDetails, id)
		changed = true
		merged := mergeLanguageServerDiagnostics(document.languageDiagnostics)
		version := document.state.Buffer.Version()
		document.eachView(func(view *editor.State) { view.SetDiagnostics(version, merged) })
		a.syncErrorLens(document)
	}
	if changed {
		a.code.problemsRev++
		redraw()
	}
}

func (a *app) startLanguageServerByUser(id string) {
	delete(a.lsp.stopped, id)
	a.syncGoLanguageServer()
}

// confirmStopLanguageServers asks before stopping every running server.
func (a *app) confirmStopLanguageServers() {
	ids, names := a.runningLanguageServerNames()
	if len(ids) == 0 {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Stop language servers",
		message:      trf("Stop %s?", strings.Join(names, ", ")),
		detail:       tr("Code intelligence (hover, go to definition, completion, diagnostics) stops until you start them again from the Language servers icon in the Code toolbar. Your files are not changed."),
		confirmLabel: "Stop",
		run: func() {
			for _, id := range ids {
				a.stopLanguageServerByUser(id)
			}
		},
	})
}
