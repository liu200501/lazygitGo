package app

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// languageServerAbilities is what a server said, as it started, about the
// requests that follow a completion or a code action.
type languageServerAbilities struct {
	commands          map[string]bool // those workspace/executeCommand takes
	codeActions       bool
	codeActionKinds   []string // empty when the server did not list them
	resolveCodeAction bool
	resolveCompletion bool
}

// languageServerAbilitiesReporter is the part of a connection that knows them.
type languageServerAbilitiesReporter interface {
	Abilities() languageServerAbilities
}

// languageServerPatientRequester is a connection whose requests may be given
// longer than the usual time, as a command that runs a build tool needs.
type languageServerPatientRequester interface {
	RequestWithin(timeout time.Duration, method string, params any, result func(json.RawMessage, error))
}

func languageServerAbilitiesOf(connection languageServerConnection) languageServerAbilities {
	if reporter, ok := connection.(languageServerAbilitiesReporter); ok {
		return reporter.Abilities()
	}
	return languageServerAbilities{codeActions: true}
}

func requestLanguageServerWithin(connection languageServerConnection, timeout time.Duration, method string, params any,
	result func(json.RawMessage, error)) {
	if patient, ok := connection.(languageServerPatientRequester); ok {
		patient.RequestWithin(timeout, method, params, result)
		return
	}
	connection.Request(method, params, result)
}

func (s *stdioLanguageServer) Abilities() languageServerAbilities { return s.abilities }

func languageServerAbilitiesFrom(initialized json.RawMessage) languageServerAbilities {
	var value struct {
		Capabilities struct {
			Command struct {
				Commands []string `json:"commands"`
			} `json:"executeCommandProvider"`
			CodeAction json.RawMessage `json:"codeActionProvider"`
			Completion struct {
				Resolve bool `json:"resolveProvider"`
			} `json:"completionProvider"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(initialized, &value) != nil {
		return languageServerAbilities{}
	}
	abilities := languageServerAbilities{
		commands:          make(map[string]bool, len(value.Capabilities.Command.Commands)),
		codeActions:       languageServerFormattingProviderSupported(value.Capabilities.CodeAction),
		resolveCompletion: value.Capabilities.Completion.Resolve,
	}
	for _, command := range value.Capabilities.Command.Commands {
		abilities.commands[command] = true
	}
	// The provider is true, or options that say more.
	var options struct {
		Kinds   []string `json:"codeActionKinds"`
		Resolve bool     `json:"resolveProvider"`
	}
	if json.Unmarshal(value.Capabilities.CodeAction, &options) == nil {
		abilities.codeActionKinds, abilities.resolveCodeAction = options.Kinds, options.Resolve
	}
	return abilities
}

// languageServerCodeActionKindWithin reports whether kind is wanted or one of
// its own kinds: source.organizeImports.ts is a source.organizeImports.
func languageServerCodeActionKindWithin(kind, wanted string) bool {
	return kind == wanted || strings.HasPrefix(kind, wanted+".")
}

// offersCodeAction reports whether the server listed the kind of action, and
// maybe whether it might have it without having listed any.
func (b languageServerAbilities) offersCodeAction(wanted string) (listed, maybe bool) {
	if !b.codeActions {
		return false, false
	}
	return slices.ContainsFunc(b.codeActionKinds, func(kind string) bool {
		return languageServerCodeActionKindWithin(kind, wanted)
	}), len(b.codeActionKinds) == 0
}

// documentLanguageServer is one running server of a document.
type documentLanguageServer struct {
	id         string
	connection languageServerConnection
	sync       func()
	valid      func() bool
}

// documentLanguageServers are the running servers that read document.
func (a *app) documentLanguageServers(document *codeDocument) []documentLanguageServer {
	if document == nil {
		return nil
	}
	if codeDocumentIsGo(document) {
		connection := a.lsp.goServer
		if connection == nil {
			return nil
		}
		return []documentLanguageServer{{
			id: goLanguageServerID, connection: connection,
			sync:  func() { a.syncGoLanguageServerDocument(document.path, document) },
			valid: func() bool { return a.lsp.goServer == connection },
		}}
	}
	var servers []documentLanguageServer
	for _, server := range a.additionalLanguageServersForDocument(document) {
		connection := server.connection
		servers = append(servers, documentLanguageServer{
			id: server.profile.ID, connection: connection,
			sync: func() { a.syncManagedLanguageServerDocument(server, document.path, document) },
			valid: func() bool {
				return a.lsp.additional[server.profile.ID] == server && server.connection == connection
			},
		})
	}
	return servers
}

// languageServerConnections are the connections of every running server.
func (a *app) languageServerConnections() []languageServerConnection {
	var connections []languageServerConnection
	if a.lsp.goServer != nil {
		connections = append(connections, a.lsp.goServer)
	}
	for _, server := range a.lsp.additional {
		if server != nil && server.connection != nil {
			connections = append(connections, server.connection)
		}
	}
	return connections
}

// syncLanguageServerConnection sends connection the text of every file it has
// open, so that what it does next is about the text as it is.
func (a *app) syncLanguageServerConnection(connection languageServerConnection) {
	if a.lsp.goServer == connection {
		for path := range a.lsp.goDocs {
			a.syncGoLanguageServerDocument(path, a.code.documents[path])
		}
		return
	}
	for _, server := range a.lsp.additional {
		if server == nil || server.connection != connection {
			continue
		}
		for path := range server.documents {
			a.syncManagedLanguageServerDocument(server, path, a.code.documents[path])
		}
	}
}
