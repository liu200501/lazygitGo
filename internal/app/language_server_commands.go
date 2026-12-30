package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// A command may run a tool of the language, as go mod tidy, for a while.
	languageServerCommandTimeout = time.Minute
	languageServerResolveTimeout = 15 * time.Second
	// languageServerCommandGrace is how long after a command ended the server
	// may still ask for its edits: some answer the command first.
	languageServerCommandGrace = 2 * time.Second
)

var (
	errLanguageServerCommandUnknown = errors.New("the language server does not run this command")
	errLanguageServerEditUnasked    = errors.New("no command asked for this edit")
	errLanguageServerEditStale      = errors.New("the text changed while the command was running")
)

// languageServerCommandRun is a command a server is running, whose edits it
// asks the app to make (workspace/applyEdit).
type languageServerCommandRun struct {
	connection languageServerConnection
	title      string
	// versions are those of the open files as the command started. An edit
	// of a file that changed since is refused: it is for the older text.
	versions map[string]uint64
	ended    time.Time
}

// languageServerCommandOf reads the command of a code action: its name and the
// parameters to run it with. ok is false when it has none.
func languageServerCommandOf(raw json.RawMessage) (name string, params json.RawMessage, ok bool) {
	var command struct {
		Command   string          `json:"command"`
		Arguments json.RawMessage `json:"arguments,omitempty"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &command) != nil || command.Command == "" {
		return "", nil, false
	}
	if string(command.Arguments) == "null" {
		command.Arguments = nil
	}
	params, err := json.Marshal(command)
	return command.Command, params, err == nil
}

func (a *app) codeDocumentVersions() map[string]uint64 {
	versions := make(map[string]uint64, len(a.code.documents))
	for path, document := range a.code.documents {
		if document != nil && document.state != nil && document.state.Buffer != nil {
			versions[path] = document.state.Buffer.Version()
		}
	}
	return versions
}

// runLanguageServerCommand has the server run a command. done gets what went
// wrong, on the UI thread, once the server says the command ended.
func (a *app) runLanguageServerCommand(connection languageServerConnection, raw json.RawMessage, title string, done func(error)) {
	name, params, ok := languageServerCommandOf(raw)
	if !ok || !languageServerAbilitiesOf(connection).commands[name] {
		done(errLanguageServerCommandUnknown)
		return
	}
	a.syncLanguageServerConnection(connection)
	run := &languageServerCommandRun{connection: connection, title: title, versions: a.codeDocumentVersions()}
	a.code.languageCommands = append(slices.DeleteFunc(a.code.languageCommands, (*languageServerCommandRun).over), run)
	requestLanguageServerWithin(connection, languageServerCommandTimeout, "workspace/executeCommand", params, func(_ json.RawMessage, err error) {
		a.updateChanged(func() bool {
			run.ended = time.Now()
			done(err)
			return true
		})
	})
}

func (r *languageServerCommandRun) over() bool {
	return !r.ended.IsZero() && time.Since(r.ended) > languageServerCommandGrace
}

// languageServerCommandOn is the command last run on a server, while the server
// may still ask for something on its behalf.
func (a *app) languageServerCommandOn(connection languageServerConnection) *languageServerCommandRun {
	for _, run := range slices.Backward(a.code.languageCommands) {
		if connection != nil && run.connection == connection && !run.over() {
			return run
		}
	}
	return nil
}

// showLanguageServerCommandDocument opens what a command the user ran shows: a
// page in the browser, as gopls's documentation, or a file.
func (a *app) showLanguageServerCommandDocument(connection func() languageServerConnection, raw json.RawMessage, reply func(shown bool)) {
	a.updateChanged(func() bool {
		var params struct {
			URI       string              `json:"uri"`
			Selection languageServerRange `json:"selection"`
		}
		run := a.languageServerCommandOn(connection())
		// One that runs on saving opens nothing.
		if run == nil || run.title == "" || json.Unmarshal(raw, &params) != nil {
			reply(false)
			return false
		}
		if strings.HasPrefix(params.URI, "http://") || strings.HasPrefix(params.URI, "https://") {
			shown := ui.SafeToOpen(params.URI) && a.openExternalURL != nil
			if shown {
				a.openExternalURL(params.URI)
			}
			reply(shown)
			return false
		}
		shown := a.openLanguageServerDefinition(a.currentCodeNavigationLocation(), languageServerLocation{URI: params.URI, Range: params.Selection})
		reply(shown)
		return shown
	})
}

// applyLanguageServerCommandEdit makes the edit a server asks for, when a
// command the user ran is behind it, and tells it whether that was done.
func (a *app) applyLanguageServerCommandEdit(connection func() languageServerConnection, raw json.RawMessage, reply func(applied bool, reason string)) {
	a.updateChanged(func() bool {
		refuse := func(err error) bool {
			reply(false, err.Error())
			return false
		}
		var params struct {
			Edit json.RawMessage `json:"edit"`
		}
		if err := json.Unmarshal(raw, &params); err != nil {
			return refuse(err)
		}
		run := a.languageServerCommandOn(connection())
		if run == nil {
			return refuse(errLanguageServerEditUnasked)
		}
		edit, err := parseLanguageServerWorkspaceEdit(params.Edit)
		if err != nil {
			return refuse(err)
		}
		versions := a.codeDocumentVersions()
		for _, change := range edit.Documents {
			if path, ok := languageServerRepositoryPath(a.snapshot.Root, change.URI); ok && versions[path] != run.versions[path] {
				return refuse(errLanguageServerEditStale)
			}
		}
		a.applyLanguageServerWorkspaceEdit(params.Edit, run.title, func(ok bool) {
			if !ok {
				reply(false, "the edit could not be applied")
				return
			}
			// A command may ask for several edits, one after the other.
			now := a.codeDocumentVersions()
			for _, change := range edit.Documents {
				if path, ok := languageServerRepositoryPath(a.snapshot.Root, change.URI); ok {
					run.versions[path] = now[path]
				}
			}
			a.syncLanguageServerConnection(run.connection)
			reply(true, "")
		})
		return true
	})
}

func (a *app) goLanguageServerConnection(sequence uint64) func() languageServerConnection {
	return func() languageServerConnection {
		if sequence != a.lsp.goSeq {
			return nil
		}
		return a.lsp.goServer
	}
}

func (a *app) managedLanguageServerConnection(server *managedLanguageServer, sequence uint64) func() languageServerConnection {
	return func() languageServerConnection {
		if a.lsp.additional[server.profile.ID] != server || server.sequence != sequence {
			return nil
		}
		return server.connection
	}
}

// parseLanguageServerCodeActions reads a codeAction reply, whose entries are
// code actions or, from servers that know no better, bare commands.
func parseLanguageServerCodeActions(raw json.RawMessage) ([]languageServerCodeAction, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	actions := make([]languageServerCodeAction, 0, len(values))
	for _, value := range values {
		var action languageServerCodeAction
		if err := json.Unmarshal(value, &action); err != nil {
			return nil, err
		}
		var name string
		if json.Unmarshal(action.Command, &name) == nil && name != "" {
			// The entry is the command.
			action.Command = value
		} else {
			action.raw = value
		}
		actions = append(actions, action)
	}
	return actions, nil
}

func languageServerJSONPresent(raw json.RawMessage) bool {
	return len(raw) != 0 && string(raw) != "null"
}

// resolveLanguageCodeAction completes an action whose edit the server left out
// (codeAction/resolve). done runs on the UI thread.
func (a *app) resolveLanguageCodeAction(server documentLanguageServer, action languageServerCodeAction, done func(languageServerCodeAction, error)) {
	if languageServerJSONPresent(action.Edit) || len(action.raw) == 0 || server.connection == nil ||
		!languageServerAbilitiesOf(server.connection).resolveCodeAction ||
		languageServerJSONPresent(action.Command) && !languageServerJSONPresent(action.Data) {
		done(action, nil)
		return
	}
	requestLanguageServerWithin(server.connection, languageServerResolveTimeout, "codeAction/resolve", action.raw, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			if err == nil && languageServerJSONPresent(raw) {
				var resolved languageServerCodeAction
				if err = json.Unmarshal(raw, &resolved); err == nil {
					action.Edit = resolved.Edit
					if languageServerJSONPresent(resolved.Command) {
						action.Command = resolved.Command
					}
				}
			}
			done(action, err)
			return true
		})
	})
}

// languageCodeActionRunnable reports whether the app can carry out all of
// action: half of one could leave the code broken.
func languageCodeActionRunnable(action languageServerCodeAction) bool {
	if !languageServerJSONPresent(action.Command) {
		return true
	}
	name, _, ok := languageServerCommandOf(action.Command)
	return ok && action.server.connection != nil && languageServerAbilitiesOf(action.server.connection).commands[name]
}

// applyLanguageCodeAction carries out the action chosen in the dialog: its
// edit first and then its command, as the protocol has it.
func (a *app) applyLanguageCodeAction(action languageServerCodeAction) {
	if action.Disabled != nil {
		return
	}
	refuse := func() { a.code.languageError = tr("This code action is a command the editor cannot run yet") }
	if !languageCodeActionRunnable(action) {
		refuse()
		return
	}
	document := a.code.languageDocument
	version := uint64(0)
	sequence := uint64(0)
	if document != nil && document.state != nil && document.state.Buffer != nil {
		version = document.state.Buffer.Version()
		// Another choice, or closing the dialog, retires this one.
		document.languageActionSeq++
		sequence = document.languageActionSeq
	}
	a.code.languageError = ""
	a.resolveLanguageCodeAction(action.server, action, func(action languageServerCodeAction, err error) {
		if document != nil && (document.languageActionSeq != sequence || document.state == nil || document.state.Buffer == nil ||
			document.state.Buffer.Version() != version) {
			return
		}
		if err != nil {
			a.code.languageError = safeError(err)
			return
		}
		hasEdit, hasCommand := languageServerJSONPresent(action.Edit), languageServerJSONPresent(action.Command)
		if !hasEdit && !hasCommand || !languageCodeActionRunnable(action) {
			refuse()
			return
		}
		a.closeCodeLanguageDialog()
		run := func() {
			a.runLanguageServerCommand(action.server.connection, action.Command, action.Title, func(err error) {
				if err != nil {
					a.notify("error", tr("The language server could not run this action"), safeError(err))
				}
			})
		}
		if !hasEdit {
			run()
			return
		}
		a.applyLanguageServerWorkspaceEdit(action.Edit, action.Title, func(ok bool) {
			if ok && hasCommand {
				run()
			}
		})
	})
}

// requestLanguageServerCodeActions asks one server for the actions of a range,
// all of them or those of one kind. The reply is dropped when the text changed
// meanwhile, and done gets current false.
func (a *app) requestLanguageServerCodeActions(document *codeDocument, server documentLanguageServer, start, end int, only string,
	done func(actions []languageServerCodeAction, err error, current bool)) {
	server.sync()
	text, version := document.state.Buffer.String(), document.state.Buffer.Version()
	params := languageServerCodeActionParams{
		TextDocument: languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))},
		Range:        languageServerRange{Start: languageServerPositionAt(text, start), End: languageServerPositionAt(text, end)},
	}
	if only != "" {
		params.Context.Only = []string{only}
		params.Context.Diagnostics = []json.RawMessage{}
	} else {
		params.Context.Diagnostics = languageServerCodeActionDiagnostics(document, server.id, text, start, end)
	}
	server.connection.Request("textDocument/codeAction", params, func(raw json.RawMessage, err error) {
		a.updateChanged(func() bool {
			current := server.valid() && a.code.documents[document.path] == document && document.state != nil &&
				document.state.Buffer != nil && document.state.Buffer.Version() == version
			var actions []languageServerCodeAction
			if err == nil {
				if actions, err = parseLanguageServerCodeActions(raw); err != nil {
					err = errors.New(tr("Language server returned invalid code actions"))
				}
			}
			for i := range actions {
				actions[i].server = server
			}
			done(actions, err, current)
			return true
		})
	})
}

// languageServerDiagnosticJSON is a diagnostic as its server sent it, whose
// code and data say what can fix it, at the range the text has it now.
func languageServerDiagnosticJSON(raw json.RawMessage, where languageServerRange) (json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, false
	}
	encoded, err := json.Marshal(where)
	if err != nil {
		return nil, false
	}
	fields["range"] = encoded
	result, err := json.Marshal(fields)
	return result, err == nil
}

// sentLanguageServerDiagnostics are the diagnostics of one server that shown
// stands for: the editor joins those of several over one range.
func sentLanguageServerDiagnostics(document *codeDocument, serverID string, message string, start int) []json.RawMessage {
	own, sent := document.languageDiagnostics[serverID], document.languageDiagnosticsSent[serverID]
	if len(own) != len(sent) {
		return nil
	}
	best := -1
	var found []json.RawMessage
	for i, diagnostic := range own {
		if !strings.Contains(message, strings.TrimSpace(diagnostic.Message)) {
			continue
		}
		distance := max(diagnostic.Start-start, start-diagnostic.Start)
		if best < 0 || distance < best {
			best, found = distance, nil
		}
		if distance == best {
			found = append(found, sent[i])
		}
	}
	return found
}
