package app

import (
	"encoding/json"
	"errors"

	"github.com/egoist/mygo/ui/editor"
)

// languageServerJump is a question about the symbol at the caret whose answer
// is places in the code.
type languageServerJump struct {
	method string
	title  string // of the list, when there are several places
	none   string
}

var (
	languageImplementationJump = languageServerJump{
		method: "textDocument/implementation", title: "Implementations", none: "No implementations found",
	}
	languageTypeDefinitionJump = languageServerJump{
		method: "textDocument/typeDefinition", title: "Type Definitions", none: "No type definition found",
	}
)

var (
	errLanguageServerNotRunning  = errors.New("language server is not running")
	errLanguageServerUnsupported = errors.New("the language server of this file does not support this")
)

// languageServerConnectionSupports reports whether a server takes method. A
// connection that cannot tell is asked and may refuse.
func languageServerConnectionSupports(connection languageServerConnection, method string) bool {
	support, ok := connection.(languageServerDocumentFeatureSupport)
	return !ok || support.SupportsLanguageFeature(method)
}

// documentLanguageServerFor is the first running server of document that takes
// method. A linter is often one of them and answers few questions.
func (a *app) documentLanguageServerFor(document *codeDocument, method string) (server documentLanguageServer, running, supported bool) {
	servers := a.documentLanguageServers(document)
	for _, candidate := range servers {
		if languageServerConnectionSupports(candidate.connection, method) {
			return candidate, true, true
		}
	}
	return documentLanguageServer{}, len(servers) > 0, false
}

// languageServerForCaret is the server to ask method about the caret of
// document, or none after telling the user why.
func (a *app) languageServerForCaret(document *codeDocument, method string) (documentLanguageServer, languageServerTextPosition, bool) {
	offset, ok := codeLanguageOffset(document)
	if !ok || a.code.documents[document.path] != document {
		return documentLanguageServer{}, languageServerTextPosition{}, false
	}
	server, running, supported := a.documentLanguageServerFor(document, method)
	if !supported {
		title := "No language server is running for this file"
		if running {
			title = "The language server of this file does not support this"
		}
		a.notify("info", title, "")
		return documentLanguageServer{}, languageServerTextPosition{}, false
	}
	server.sync()
	return server, languageServerTextPosition{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Position:     languageServerPositionAt(document.state.Buffer.String(), offset),
	}, true
}

// requestLanguageServerJump goes to the one place jump finds, or lists them.
func (a *app) requestLanguageServerJump(document *codeDocument, jump languageServerJump) {
	server, params, ok := a.languageServerForCaret(document, jump.method)
	if !ok {
		return
	}
	source := a.currentCodeNavigationLocation()
	version := document.state.Buffer.Version()
	document.definitionSeq++
	sequence := document.definitionSeq
	server.connection.Request(jump.method, params, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			// The user has typed, gone elsewhere or asked something else.
			if !server.valid() || document.definitionSeq != sequence || a.activeCodeDocument() != document ||
				document.state == nil || document.state.Buffer == nil || document.state.Buffer.Version() != version ||
				a.code.languageDialog != codeLanguageDialogNone {
				return false
			}
			if err != nil {
				a.notify("error", "The language server could not answer", safeError(err))
				return true
			}
			locations := languageServerLocations(raw)
			switch len(locations) {
			case 0:
				a.notify("info", jump.none, "")
			case 1:
				if !a.openLanguageServerDefinition(source, locations[0]) {
					a.notify("info", "Definition is not a local file", "")
				}
			default:
				a.closeCodeLanguageDialog()
				a.code.languageDialog = codeLanguageDialogReferences
				a.code.languageDocument = document
				a.code.languageReferencesTitle = jump.title
				a.code.languageReferences = locations
			}
			return true
		})
	})
}

// languageServerLocations reads one place or a list of them, as plain
// locations or links, leaving out the repeated ones.
func languageServerLocations(raw json.RawMessage) []languageServerLocation {
	if !languageServerJSONPresent(raw) {
		return nil
	}
	var locations []languageServerLocation
	if json.Unmarshal(raw, &locations) != nil {
		locations = make([]languageServerLocation, 1)
		if json.Unmarshal(raw, &locations[0]) != nil {
			return nil
		}
	}
	seen := make(map[languageServerLocation]bool, len(locations))
	kept := locations[:0]
	for _, location := range locations {
		if location.TargetURI != "" {
			place := location.TargetSelectionRange
			if place == (languageServerRange{}) {
				place = location.TargetRange
			}
			location = languageServerLocation{URI: location.TargetURI, Range: place}
		}
		if location.URI == "" || seen[location] {
			continue
		}
		seen[location] = true
		kept = append(kept, location)
	}
	return kept
}

// editorNavigationAction is an action of the editor that the Settings page can
// give other keys.
type editorNavigationAction struct {
	id  string
	run func()
}

func (a *app) editorNavigationActions() []editorNavigationAction {
	here := func(run func(*codeDocument)) func() {
		return func() {
			if document := a.activeCodeDocument(); document != nil && document.state != nil {
				run(document)
			}
		}
	}
	return []editorNavigationAction{
		{editorShortcutWorkspaceSymbolsID, a.openWorkspaceSymbols},
		{editorShortcutReferencesID, here(a.requestLanguageReferences)},
		{editorShortcutImplementationID, here(func(d *codeDocument) { a.requestLanguageServerJump(d, languageImplementationJump) })},
		{editorShortcutTypeDefinitionID, here(func(d *codeDocument) { a.requestLanguageServerJump(d, languageTypeDefinitionJump) })},
		{editorShortcutCallHierarchyID, here(a.openLanguageCalls)},
		{editorShortcutPeekDefinitionID, here(a.requestLanguagePeekDefinition)},
		{editorShortcutFormatID, here(a.formatCodeDocument)},
		{editorShortcutCompareSavedID, here(a.compareWithSaved)},
	}
}

// editorShortcutHint is the first key of an action, for its menu item.
func (a *app) editorShortcutHint(id string) (editor.Binding, bool) {
	if a.settings.DisableShortcuts {
		return editor.Binding{}, false
	}
	bindings := resolveEditorShortcutOverrides(a.settings.EditorKeyBindings).byID[id]
	// A menu shows one key, not two pressed in turn.
	if len(bindings) == 0 || bindings[0].ThenKey != 0 {
		return editor.Binding{}, false
	}
	return bindings[0], true
}
