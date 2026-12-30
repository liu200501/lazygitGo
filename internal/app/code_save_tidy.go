package app

import (
	"encoding/json"
	"slices"
)

const organizeImportsKind = "source.organizeImports"

// saveCodeDocumentByUser is the save of the shortcut and the button. The file
// is written first, so nothing the formatter or the language server does, or
// fails to do in time, keeps it from being saved; what they change is written
// after it. Auto-save, and a save on closing a file, leave the text as it is.
func (a *app) saveCodeDocumentByUser(document *codeDocument) {
	changed := codeDocumentModified(document)
	if changed && a.location.IsRemote() && !isScratchCodePath(document.path) {
		a.saveRemoteCodeDocument(document, func(saved bool) {
			if saved {
				a.tidySavedCodeDocument(document)
			}
		})
		return
	}
	a.saveCodeDocument(document)
	if changed && !codeDocumentModified(document) {
		a.tidySavedCodeDocument(document)
	}
}

func (a *app) tidySavedCodeDocument(document *codeDocument) {
	organize, format := a.settings.EditorOrganizeImportsOnSave, a.codeFormatsOnSave(document)
	if !organize && !format || document.readOnly || isScratchCodePath(document.path) ||
		a.code.documents[document.path] != document || document.state == nil || document.state.Buffer == nil {
		return
	}
	save := func() {
		if codeDocumentModified(document) {
			a.saveCodeDocument(document)
		}
	}
	next := save
	if format {
		next = func() {
			request, ok := a.prepareCodeFormatting(document, false)
			if !ok {
				save()
				return
			}
			request.onSave = save
			a.formatCodeRange(request)
		}
	}
	if !organize {
		next()
		return
	}
	a.organizeCodeImports(document, next)
}

// organizeCodeImports has the language server sort the imports of a file and
// drop those not used, then runs next. Typing meanwhile ends it: the text is
// the user's again, and next does not run. It says nothing when it fails, as
// it does for a file that does not parse yet.
func (a *app) organizeCodeImports(document *codeDocument, next func()) {
	var server documentLanguageServer
	for _, candidate := range a.documentLanguageServers(document) {
		listed, maybe := languageServerAbilitiesOf(candidate.connection).offersCodeAction(organizeImportsKind)
		if listed {
			server = candidate
			break
		}
		if maybe && server.connection == nil {
			server = candidate
		}
	}
	if server.connection == nil {
		next()
		return
	}
	version := document.state.Buffer.Version()
	untouched := func() bool {
		return a.code.documents[document.path] == document && document.state != nil && document.state.Buffer != nil &&
			document.state.Buffer.Version() == version
	}
	a.requestLanguageServerCodeActions(document, server, 0, document.state.Buffer.Len(), organizeImportsKind,
		func(actions []languageServerCodeAction, err error, current bool) {
			if !current {
				return
			}
			at := slices.IndexFunc(actions, func(action languageServerCodeAction) bool {
				return action.Disabled == nil && languageServerCodeActionKindWithin(action.Kind, organizeImportsKind)
			})
			if err != nil || at < 0 {
				next()
				return
			}
			a.resolveLanguageCodeAction(server, actions[at], func(action languageServerCodeAction, err error) {
				if !untouched() {
					return
				}
				if err != nil || !languageCodeActionRunnable(action) || !a.editCodeDocumentOnSave(document, action.Edit) ||
					!languageServerJSONPresent(action.Command) {
					next()
					return
				}
				a.runLanguageServerCommand(server.connection, action.Command, "", func(error) {
					if a.code.documents[document.path] == document {
						next()
					}
				})
			})
		})
}

// editCodeDocumentOnSave makes the edits of a workspace edit when they are all
// of document, and reports whether it did. Saving one file changes no other.
func (a *app) editCodeDocumentOnSave(document *codeDocument, raw json.RawMessage) bool {
	edit, err := parseLanguageServerWorkspaceEdit(raw)
	if err != nil || len(edit.Documents) > 1 {
		return false
	}
	if len(edit.Documents) == 0 {
		return true
	}
	change := edit.Documents[0]
	path, ok := languageServerRepositoryPath(a.snapshot.Root, change.URI)
	if !ok || path != document.path || document.readOnly || document.state.ReadOnly {
		return false
	}
	edits, err := planLanguageServerTextEdits(document.state.Buffer.String(), change.Edits)
	if err != nil {
		return false
	}
	if len(edits) > 0 {
		document.state.Buffer.Edit(edits...)
		a.keepCodeTab(document.path)
	}
	return true
}
